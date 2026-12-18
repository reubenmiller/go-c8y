# microservice-tenant-lifecycle Specification

## Purpose
Defines how a microservice tracks subscribed tenants, runs work per tenant, reads per-tenant settings and Notification 2.0 messages, and handles isolation modes.
## Requirements
### Requirement: Subscription watching
`Microservice.WatchSubscriptions(ctx, opts WatchOptions)` SHALL poll the microservice's subscriptions every `opts.Interval` (default 30 seconds) until `ctx` is cancelled. After each poll it SHALL update the cached service users and call `OnTenantAdded` for new tenants, `OnTenantRemoved` for tenants no longer subscribed, and `OnCredentialsChanged` for tenants whose service-user credentials changed.

#### Scenario: Startup
- **WHEN** `WatchSubscriptions` starts and tenants `t1` and `t2` are subscribed
- **THEN** `OnTenantAdded` is called for `t1` and then `t2`

#### Scenario: Tenant unsubscribes
- **WHEN** `t2` is no longer in the subscriptions on the next poll
- **THEN** `OnTenantRemoved` is called for `t2` and `GetServiceUser("t2")` returns not found without a refresh

#### Scenario: Service user recreated
- **WHEN** `t1` is still subscribed but its service-user password changed
- **THEN** `OnCredentialsChanged` is called for `t1` and the cache holds the new password

#### Scenario: Callback error
- **WHEN** `OnTenantAdded` returns an error for `t1`
- **THEN** the error is passed to `OnError`, the cache is still updated, and watching continues

#### Scenario: Cancellation
- **WHEN** `ctx` is cancelled
- **THEN** `WatchSubscriptions` returns within one polling interval and makes no further requests

### Requirement: Concurrent per-tenant work
`ForEachTenant(ctx, fn, opts ...pipeline.Options)` SHALL run `fn` for each subscribed tenant with the tenant's service-user credentials in the context, using `pipeline.ForEach`. Without options it SHALL use one worker and stop at the first error.

#### Scenario: Default behavior
- **WHEN** `ForEachTenant(ctx, fn)` runs for 3 tenants and `fn` fails for the second
- **THEN** `fn` is not called for the third tenant and the error is returned

#### Scenario: Concurrent with error tolerance
- **WHEN** `ForEachTenant(ctx, fn, pipeline.Options{Workers: 3})` runs for 3 tenants and `fn` fails for one
- **THEN** `fn` is called for all 3 tenants

### Requirement: Per-tenant settings
`Microservice.Settings(ctx)` SHALL return the microservice settings as seen by the tenant in `ctx`, using that tenant's service user, cached per tenant for `SettingsTTL` (default 10 minutes). The cache entry SHALL be removed when the tenant is removed by `WatchSubscriptions`.

#### Scenario: Tenant override
- **WHEN** tenant `t1` overrides the editable setting `interval` to `30`, and the owner default is `60`
- **THEN** `Settings(ms.WithServiceUser(ctx, "t1"))` returns `interval = 30`

#### Scenario: Cached
- **WHEN** `Settings` is called twice for `t1` within the TTL
- **THEN** the fake server receives one settings request

### Requirement: Per-tenant Notification 2.0 subscription
`Microservice.SubscribeNotifications(ctx, tenant, opts NotificationOptions, handler)` SHALL create the Notification 2.0 token as the tenant's service user, and SHALL create the subscription of `opts.Subscription` when it is set, before the first connect and again after a rejection, treating a 409 as success. It SHALL deliver messages to `handler`, acknowledge each message after `handler` returns nil, log every stream error with the tenant, and reconnect after connection loss. When the subscription is rejected and `opts.Subscription` is nil, it SHALL return an error that wraps `notification2.ErrSubscriptionRejected`. It SHALL return nil only when `ctx` is cancelled, leaving no goroutines running. `opts.OnStateChange` SHALL get the connection state of the tenant.

#### Scenario: Messages delivered
- **WHEN** the fake notification server sends 3 messages for tenant `t1`
- **THEN** `handler` receives the 3 messages in order and the 3 messages are acknowledged

#### Scenario: Reconnect
- **WHEN** the WebSocket connection drops
- **THEN** the helper reconnects with a fresh token and continues delivering messages

#### Scenario: Clean shutdown
- **WHEN** `ctx` is cancelled
- **THEN** the call returns and a goroutine leak check (`goleak` or runtime goroutine count) shows no remaining helper goroutines

#### Scenario: Subscription created by the helper
- **WHEN** `opts.Subscription` names `alarmsOfTenant` in the `tenant` context with the API filter `alarms`, and an alarm is created after the helper connected
- **THEN** the fake server has one subscription `alarmsOfTenant` and `handler` gets the alarm; a second run of the helper does not fail on the existing subscription

#### Scenario: Subscription deleted without a Subscription option
- **WHEN** the subscription of a running helper with a nil `opts.Subscription` is deleted
- **THEN** the call returns an error for which `errors.Is(err, notification2api.ErrSubscriptionRejected)` is true, and `opts.OnStateChange` got `StateRejected`

#### Scenario: Subscription deleted with a Subscription option
- **WHEN** the same happens with `opts.Subscription` set
- **THEN** the helper creates the subscription again, reconnects and delivers the next alarm

### Requirement: Legacy realtime helper does not leak
`SubscribeToNotifications` SHALL stop its reader goroutine when the realtime channel closes, and SHALL be marked deprecated in favor of `SubscribeNotifications`.

#### Scenario: Channel closed
- **WHEN** the realtime client closes the subscription channel
- **THEN** the reader goroutine exits

### Requirement: Isolation modes and application key
When `C8Y_MICROSERVICE_ISOLATION` is `PER_TENANT`, `Bootstrap` SHALL use `C8Y_TENANT`, `C8Y_USER`, and `C8Y_PASSWORD` as the only service user and SHALL NOT call the subscriptions endpoint. When `APPLICATION_KEY` is set, every request SHALL carry `X-Cumulocity-Application-Key` with its value.

#### Scenario: PER_TENANT bootstrap
- **WHEN** the isolation is `PER_TENANT` and `C8Y_TENANT=t5`
- **THEN** `GetServiceUser("")` returns the user for `t5` and no subscriptions request is sent

#### Scenario: Application key header
- **WHEN** `APPLICATION_KEY=abc` is set
- **THEN** requests from the microservice client carry `X-Cumulocity-Application-Key: abc`

### Requirement: Notification 2.0 stream delivers messages
`Notification2.SubscribeStream` SHALL deliver the messages the client receives, and closing the stream SHALL stop the client's goroutines.

#### Scenario: Stream receives a message
- **WHEN** the fake notification server pushes one message after `SubscribeStream` connected
- **THEN** the stream yields that message

### Requirement: Health checks
`Microservice.AddHealthCheck(name, check)` SHALL register a check that `HealthHandler` runs with the request context. `HealthHandler` SHALL answer 200 with `{"status":"UP"}` when every check returns nil, and 503 with `{"status":"DOWN","details":{name: error text}}` when one fails. The doc SHALL warn that the platform restarts a service whose liveness probe fails.

#### Scenario: No checks
- **WHEN** no check is registered and a test calls `GET /health`
- **THEN** the answer is 200 with `{"status":"UP"}`, as before

#### Scenario: A failing check
- **WHEN** a check named `notifications` returns `errors.New("subscription rejected")`
- **THEN** the answer is 503 with `{"status":"DOWN","details":{"notifications":"subscription rejected"}}`

### Requirement: A missing application.properties is not a warning
`Microservice.InitConfiguration` SHALL log a missing application.properties file at Debug, with the paths it searched, and SHALL log a file that exists but cannot be read or parsed at Warn. The defaults (`server.port` 80 and the others) SHALL apply in both cases.

#### Scenario: No file
- **WHEN** a microservice calls `InitConfiguration` in a directory without application.properties, with a logger at Info
- **THEN** no record is written and `server.port` is `80`

#### Scenario: A broken file
- **WHEN** the directory has an application.properties that cannot be parsed
- **THEN** one Warn record names the file and the error

