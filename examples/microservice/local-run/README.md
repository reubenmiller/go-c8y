# local-run

A microservice that runs on your own machine, outside the platform. It reads the
same environment variables as a microservice container, so the same binary runs
against the fake server or against a real tenant. The test in `main_test.go`
runs it against the fake server in CI.

## With the fake server

```sh
# terminal 1: start the fake server; it prints C8Y_HOST=http://127.0.0.1:<port>
go run ./cmd/c8y-fakeserver -addr 127.0.0.1:8081

# terminal 2: run the service with the environment of a microservice container
export C8Y_BASEURL=http://127.0.0.1:8081
export C8Y_BOOTSTRAP_TENANT=t12345
export C8Y_BOOTSTRAP_USER=servicebootstrap_local
export C8Y_BOOTSTRAP_PASSWORD=bootstrap-pass
go run ./examples/microservice/local-run

# terminal 3: call it as a caller of the tenant
curl -u t12345/admin:admin-pass http://127.0.0.1:8080/devices
curl http://127.0.0.1:8080/health
```

The fake server accepts any bootstrap credentials.

## With a real tenant

Set `C8Y_BASEURL` to the tenant and the three `C8Y_BOOTSTRAP_*` variables to the
bootstrap user of your microservice application. A tenant administrator reads it
from `GET /application/applications/{id}/bootstrapUser`. The application must be
uploaded and subscribed by the tenant for the service users to exist.

Do not run this against a production tenant while you develop: `Bootstrap` and
the handlers send real requests.

See [docs/MICROSERVICE_LOCAL.md](../../../docs/MICROSERVICE_LOCAL.md) for the
difference between the bootstrap user, the service user and the caller.
