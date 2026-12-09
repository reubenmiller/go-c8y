## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Health checks
`Microservice.AddHealthCheck(name, check)` SHALL register a check that `HealthHandler` runs with the request context. `HealthHandler` SHALL answer 200 with `{"status":"UP"}` when every check returns nil, and 503 with `{"status":"DOWN","details":{name: error text}}` when one fails. The doc SHALL warn that the platform restarts a service whose liveness probe fails.

#### Scenario: No checks
- **WHEN** no check is registered and a test calls `GET /health`
- **THEN** the answer is 200 with `{"status":"UP"}`, as before

#### Scenario: A failing check
- **WHEN** a check named `notifications` returns `errors.New("subscription rejected")`
- **THEN** the answer is 503 with `{"status":"DOWN","details":{"notifications":"subscription rejected"}}`
