# Run a microservice locally

A microservice written with `pkg/microservice` needs no container to run. It
reads its settings from the environment, so you can start it on your machine,
with the fake server or with a real tenant, and call it with `curl`.

The program `examples/microservice/local-run` follows this recipe. Its test runs
it against the fake server in CI.

## Environment variables

`microservice.New` reads these variables, the ones the platform sets in a
container:

| Variable | Meaning |
|---|---|
| `C8Y_BASEURL` | The URL of the platform, for example `http://127.0.0.1:8081` |
| `C8Y_BOOTSTRAP_TENANT` | The tenant that owns the microservice application |
| `C8Y_BOOTSTRAP_USER` | The bootstrap user of the application |
| `C8Y_BOOTSTRAP_PASSWORD` | The password of the bootstrap user |

`microservice.Options.Host` replaces `C8Y_BASEURL` in code. A test sets the
variables with `t.Setenv`.

## Which user does what

- The **bootstrap user** belongs to the application. The microservice uses it
  for application level calls only: it reads the current application and the
  list of subscriptions. `Bootstrap` and `RefreshServiceUsers` use it.
- A **service user** exists for each tenant that subscribed to the application.
  The platform creates it. `ForEachTenant`, `ServiceUserContext`,
  `WithServiceUser` and `TenantContext` with `UseServiceUser` send their calls
  as this user. `Bootstrap` loads the service users, so a failure of the
  bootstrap credentials shows there.
- The **caller** is the user that sent the request to your service. The
  platform forwards the credentials of the caller, and `TenantContext` binds
  them to the request context. Locally, you send them yourself:
  `curl -u <tenant>/<user>:<password> ...`.

## With the fake server

```text
go run ./cmd/c8y-fakeserver -addr 127.0.0.1:8081
export C8Y_BASEURL=http://127.0.0.1:8081
export C8Y_BOOTSTRAP_TENANT=t12345
export C8Y_BOOTSTRAP_USER=servicebootstrap_local
export C8Y_BOOTSTRAP_PASSWORD=bootstrap-pass
go run ./examples/microservice/local-run
```

The fake server returns one subscribed tenant, `t12345`, with a service user, and
accepts the bootstrap credentials without a check.

## With a real tenant

Point `C8Y_BASEURL` at the tenant and set the bootstrap variables to the
bootstrap user of your application. A tenant administrator reads it from
`GET /application/applications/{id}/bootstrapUser`. The application must exist
as a microservice application and be subscribed by the tenants you test with.
The service sends real requests, so use a development tenant.
