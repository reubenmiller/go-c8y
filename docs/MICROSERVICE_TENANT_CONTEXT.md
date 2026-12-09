# Proposal: Multi-tenant request context and a framework-agnostic microservice package

Status: Implemented (branch `feat/microservice-tenant-context`)

## Motivation

The official Cumulocity **Java** microservice SDK has two capabilities that
were missing or only partially available in go-c8y:

1. **Per-request tenant context.** When the Cumulocity platform proxies a
   request to a microservice (`/service/{name}/...`), the request carries the
   caller's credentials. The Java SDK resolves these into a (thread-local)
   security context, and *all* downstream platform calls made while handling
   that request automatically execute on behalf of the caller's tenant. It
   also offers `MicroserviceSubscriptionsService.runForTenant(...)` /
   `runForEachTenant(...)` to execute arbitrary code within a tenant's
   context.

2. **Framework neutrality concerns (reversed).** The Java SDK forces Spring.
   go-c8y's `pkg/microservice` similarly forced consumers into specific
   frameworks: health endpoints were typed against `echo.Context`, so a user
   wanting chi, gorilla or plain `net/http` either pulled in echo anyway or
   reimplemented the handlers.

## Design

### 1. Context-scoped credentials in the core API layer

Go already has the right primitive for request-scoped state: `context.Context`
(the idiomatic equivalent of Java's thread-locals). The core `api` package now
supports carrying credentials in the context, honoured by every API call made
through a client:

```go
// Low-level: any credentials
ctx = api.WithAuth(ctx, authentication.AuthOptions{Tenant: "t123", Token: "..."})

// Convenience: a microservice service user
ctx = api.WithServiceUser(ctx, model.ServiceUser{Tenant: "t123", Username: "...", Password: "..."})

// Path-parameter only: override {tenantId} without changing credentials
ctx = api.WithTenant(ctx, "t123")

result := client.Devices.List(ctx, devices.ListOptions{})  // runs as t123
```

Implementation notes:

* `authentication.WithAuth` / `authentication.AuthFromContext` store and read
  the per-request `AuthOptions` (typed, unexported context key).
* A new client middleware (internal, registered in
  `NewClient`) applies context credentials with priority over both the
  client-level credentials and the token source. Token selection follows the
  client's own precedence: `Token` (Bearer) first, then `Username`/`Password`
  (Basic, in `{tenant}/{user}` form). The `Tenant` field also overrides the
  `{tenantId}` path parameter used by tenant-scoped endpoints (e.g.
  `/user/{tenantId}/groups`).
* The token-source middleware skips requests that carry context credentials,
  so a shared client never "upgrades" a service-user request to the bootstrap
  token.
* The previous implementation of this idea lived as a private context key
  inside `pkg/microservice` and only worked for clients built via
  `NewBootstrapClient`. It is now a first-class capability of every client,
  which also benefits non-microservice use cases (e.g. management tools
  iterating subtenants).

#### Optional: per-tenant token exchange

By default, context credentials are sent as Basic auth on every request (the
same behaviour as the Java SDK). The client can optionally exchange them for
OAI-Secure bearer tokens, cached per tenant/user:

```go
client, err := api.NewClient(api.ClientOptions{ContextTokenExchange: true})
// or at runtime:
client.SetContextTokenExchange(true)
```

Behaviour:

* The first request for a tenant/user pays one login round-trip
  (`POST /tenant/oauth/token?tenant_id=...`); the token is then cached and
  refreshed automatically before expiry. Concurrent first-time requests for
  the same tenant are serialised so the login endpoint is not stampeded.
* If the exchange fails (e.g. the tenant does not support OAI-Secure), the
  request transparently falls back to Basic auth and the exchange is not
  re-attempted for that tenant/user for a cooldown period (5 minutes).
* If a cached token is rejected with a 401, it is invalidated and the request
  is retried once with the original Basic credentials.
* Credential rotation is detected (e.g. a service user recreated after an
  unsubscribe/subscribe cycle): a changed password resets the cache entry.

### 2. Incoming-request tenant context (Java SDK parity)

`pkg/microservice` gains a standard `net/http` middleware that mirrors the
Java SDK's per-request security context:

```go
ms, err := microservice.New(microservice.Options{})
if err != nil {
    log.Fatal(err)
}
_ = ms.Bootstrap(context.Background())

mux := http.NewServeMux()
requireTenant := ms.TenantContext() // func(http.Handler) http.Handler

mux.Handle("GET /devices", requireTenant(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    // Executes as the *caller's* tenant — no tenant plumbing in handler code
    result := ms.Client.Devices.List(r.Context(), devices.ListOptions{})
    _ = result
})))
```

* `AuthFromRequest(r)` extracts the caller's credentials: Basic auth with the
  `{tenant}/{username}` convention, or a Bearer token whose JWT `ten` claim
  identifies the tenant.
* `TenantContext(opts...)` validates the request and binds the credentials to
  `r.Context()`. Two scopes, matching the Java SDK's user/tenant scope split:
  * default — forward the **caller's own credentials** downstream (user
    scope; calls are limited by the caller's permissions).
  * `UseServiceUser: true` — only use the caller's credentials to identify
    the tenant, then run downstream calls as the tenant's **service user**
    (tenant scope, the roles requested in the manifest).
* Unauthenticated requests get a 401 (customisable via `OnError`).
* `TenantFromContext(ctx)` / `TenantFromRequest(r)` expose the caller's tenant
  to handler code.
* Because the middleware is a plain `func(http.Handler) http.Handler`, it
  works with `net/http`, chi, gorilla, and via adapters with echo
  (`echo.WrapMiddleware`) or gin.

For non-HTTP work (schedulers, queue consumers):

```go
// Java: subscriptionsService.runForEachTenant(...)
ms.ForEachTenant(ctx, func(ctx context.Context, user model.ServiceUser) error {
    result := ms.Client.Devices.List(ctx, devices.ListOptions{})
    return result.Err
})

// Java: contextService.runWithinContext(credentials, ...)
ctx := ms.WithServiceUser(ctx, "t123")
```

`WithServiceUser(parent, tenant...)` derives from a parent context (so
cancellation and deadlines propagate), unlike the older `ServiceUserContext`
which always started from `context.Background()`. `ServiceUserContext` is kept
and now delegates to it.

### 2a. Validating callers

`AuthFromRequest` only parses the incoming credentials. It does not check
them. With `UseServiceUser: true` the caller's credentials are never sent to
the platform, so without a check anyone who can reach the container port could
act as any subscribed tenant's service user (for example with
`Authorization: Basic base64("t123/x:y")`).

`TenantContextOptions.Validation` controls the check:

| Mode | Behavior |
|---|---|
| `ValidateDefault` | `ValidateCached` when `UseServiceUser` is true, otherwise `ValidateNone` |
| `ValidateCached` | `GET /user/currentUser` with the caller's credentials, cached |
| `ValidateNone` | No extra call; trusts the platform proxy |

In user scope (the default) the downstream call already runs with the caller's
credentials, so the platform rejects bad ones without a separate check.

The cache keeps the platform load low:

- One `/user/currentUser` call per distinct credential per `ValidationTTL`
  (default 5 minutes), never past the bearer token's `exp`. Concurrent first
  requests share one call.
- Keys are SHA-256 hashes of the credential; raw credentials are not stored.
- Rejected credentials are cached for 10 seconds; platform outages (`5xx`,
  timeouts) are not cached and answer `503`.
- The cache holds at most 10,000 entries (LRU).
- `Validator` replaces the built-in check, for example with a cache shared
  between replicas.

A validated request carries `CallerInfo` (tenant, user name, effective roles),
available with `CallerFromContext`. `TenantFromContext` then returns the
verified tenant. `ms.RequireRoles("ROLE_X", ...)` answers `403` unless the
caller has all roles; it validates the caller itself when the surrounding
middleware uses `ValidateNone`.

### 2b. Tenant lifecycle

| Java SDK | go-c8y v2 |
|---|---|
| `MicroserviceSubscriptionAddedEvent` / `RemovedEvent` | `ms.WatchSubscriptions(ctx, WatchOptions{OnTenantAdded, OnTenantRemoved, OnCredentialsChanged})` |
| `runForEachTenant` | `ms.ForEachTenant(ctx, fn)`; pass `pipeline.Options{Workers: n}` to run tenants concurrently |
| `MicroserviceSettingsService.get` (10 min cache) | `ms.Settings(ctx)`, cached per tenant for `ms.SettingsTTL` (default 10 minutes) |
| Notification 2.0 per tenant | `ms.SubscribeNotifications(ctx, tenant, microservice.NotificationOptions{...}, handler)` |

`WatchSubscriptions` polls `/application/currentApplication/subscriptions`
(default every 30 seconds) until its context is cancelled. On the first poll it
reports every subscribed tenant as added. It keeps `ServiceUsers` current;
while it runs, `GetServiceUser` no longer refreshes on a cache miss, so an
unsubscribed tenant stays unknown. Callbacks run one at a time in tenant order:
start goroutines for long work. Each replica watches independently.

`SubscribeNotifications` creates the token as the tenant's service user and,
when `NotificationOptions.Subscription` is set, the subscription too: before the
first connect and again after the platform rejected it (a 409 is not an error).
It acknowledges each message after the handler returns `nil`, logs every stream
error with the tenant, reconnects with a fresh token after a connection loss,
and stops all of its goroutines when the context is cancelled. Start it in
`OnTenantAdded` with a per-tenant context and cancel that context in
`OnTenantRemoved` (see `examples/microservice/notification2-microservice`).

It returns `nil` only when the context ends. Without `Subscription`, a rejected
subscription (for example one that was deleted) ends the call with an error for
which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true; the
package `pkg/c8y/api/notification2` exports that error, so one import is enough.

### Report the connection on /health

`NotificationOptions.OnStateChange(tenant, state, err)` reports the state of the
connection of a tenant: `StateConnected`, `StateReconnecting` (with the cause),
`StateRejected` and `StateClosed`. `AddHealthCheck` makes `/health` answer 503
with the failing checks:

```go
var rejected atomic.Bool
ms.AddHealthCheck("notifications", func(context.Context) error {
	if rejected.Load() {
		return errors.New("notification subscription rejected")
	}
	return nil
})
opts := microservice.NotificationOptions{
	ClientOptions: clientOptions,
	OnStateChange: func(tenant string, state notification2.State, err error) {
		rejected.Store(state == notification2.StateRejected)
	},
}
```

`/health` then answers `503` with `{"status":"DOWN","details":{"notifications":"..."}}`
while a check fails, and `200` with `{"status":"UP"}` otherwise. Warning: the
platform restarts a microservice whose liveness probe fails. A check that
fails while the platform is down can restart a service that only had to wait,
so fail only on a state that a restart fixes, such as `StateRejected`, not on
`StateReconnecting`.

Isolation and headers:

- With `C8Y_MICROSERVICE_ISOLATION=PER_TENANT`, the service user comes from
  `C8Y_TENANT`, `C8Y_USER` and `C8Y_PASSWORD`; the subscriptions endpoint is
  not called.
- When `APPLICATION_KEY` is set, every request carries
  `X-Cumulocity-Application-Key`.
- A `401` on a service-user request triggers a background refresh of the
  service users (at most once every 10 seconds), for example after a service
  user was recreated.

### 3. Simplifying pkg/microservice

* **echo removed from the module.** The health/env/logfile endpoints are now
  plain `net/http` handlers (`HealthHandler`, `EnvironmentVariablesHandler`,
  `GetLogFileHandler`, `PrometheusHandler`), with
  `RegisterHealthEndpoints(mux *http.ServeMux)` as a one-liner for the common
  case. Echo users can still mount them via `echo.WrapHandler`.
* **Construction / bootstrap split.** `New(opts)` builds the instance without
  contacting the platform; `Bootstrap(ctx)` loads application metadata and
  service users and returns an error instead of only logging.
  `NewDefaultMicroservice` (log-and-continue) is removed; `New` returns an
  error when the host is missing or invalid.
* **cron removed from the module, along with built-in operation polling.**
  The `Scheduler` type, `StartOperationPolling` and the
  `agent.operations.pollRate` property are gone. The SDK no longer runs any
  background timers of its own — `CheckForNewConfiguration()` remains public,
  and users who want periodic operation handling call it from their own
  `time.Ticker` (or a realtime/Notification 2.0 subscription):

  ```go
  go func() {
      ticker := time.NewTicker(30 * time.Second)
      defer ticker.Stop()
      for range ticker.C {
          ms.CheckForNewConfiguration()
      }
  }()
  ```
* Remaining dependencies (`viper` for configuration, `prometheus` for
  metrics) are kept: they are libraries rather than frameworks, do not leak
  into user-facing handler signatures, and the platform's conventions
  (`application.properties`, `/prometheus`) rely on them. They are candidates
  for future extraction into opt-in subpackages.

## Migration notes

| Before | After |
|---|---|
| `ms.AddHealthEndpointHandlers(e)` (echo) | `ms.RegisterHealthEndpoints(mux)`, or per-handler `e.GET("/health", echo.WrapHandler(http.HandlerFunc(ms.HealthHandler)))` |
| `NewDefaultMicroservice(opts)` | removed — use `New(opts)` + `Bootstrap(ctx)` |
| `ms.ServiceUserContext(tenant)` | unchanged — prefer `ms.WithServiceUser(ctx, tenant)` |
| `ms.Scheduler.AddFunc(spec, fn)` + `Scheduler.Start()` | own `time.Ticker` (e.g. calling `ms.CheckForNewConfiguration()`) |
| manual loop over `ms.ServiceUsers` | `ms.ForEachTenant(ctx, fn)` |
| (not available) per-request tenant binding | `ms.TenantContext()` middleware |
