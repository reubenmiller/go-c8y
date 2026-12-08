## ADDED Requirements

### Requirement: The request template is on the request context
Package `api` SHALL export `RequestTemplate{Method, Path string}` and `RequestTemplateFromContext(ctx) (RequestTemplate, bool)`. Every request that the SDK sends through its request core SHALL carry the method and the path template that the service passed to the request builder (with path parameters not filled in) on the context of its `*http.Request`, so a `Middleware` reads it from `req.Context()`. The key SHALL be internal.

#### Scenario: Template in a middleware
- **WHEN** a middleware records `api.RequestTemplateFromContext(req.Context())` and the caller uses `client.Alarms.Get(ctx, "12", alarms.GetOptions{})` against a fake server
- **THEN** the middleware sees `RequestTemplate{Method: "GET", Path: "/alarm/alarms/{id}"}` and `true`

#### Scenario: Outside a request
- **WHEN** a caller uses `api.RequestTemplateFromContext(context.Background())`
- **THEN** it returns the zero value and `false`
