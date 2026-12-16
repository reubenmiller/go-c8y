# notification2-microservice

A microservice that reads Notification 2.0 messages for every tenant that subscribes to it, and writes a summary event for each one. It shows `WatchSubscriptions`, `SubscribeNotifications` and the `TypeFilter` of a subscription.

## What it does

- `WatchSubscriptions` reports the tenants that subscribe to the application and unsubscribe from it. For each tenant the service starts `SubscribeNotifications`, as the service user of that tenant, and stops it when the tenant unsubscribes.
- `SubscribeNotifications` creates the tenant subscription `CustomEvents` (APIs `events`) when it is missing, reads the token, connects, and reconnects with backoff. It acknowledges a message when the handler returns nil.
- The handler writes an event of the type `c8y_MyEventSummary` on the device of every new event of the type `c8y_MyEvent`.
- `/health` answers `UP`. The other health and metrics endpoints of `RegisterHealthEndpoints` are served too.

## The type filter

The subscription has `TypeFilter: "c8y_MyEvent"`. A service that writes items of the APIs it reads gets its own writes back. Without the filter this service would read each summary it wrote and write a summary of that, again and again. With the filter, the platform delivers only the events of the type that the service reads. `TypeFilter` is a type, or an `or` list of quoted types such as `'c8y_MyEvent' or 'c8y_Other'`.

The service creates the subscription only when it does not exist (a 409 is not an error). A subscription which an earlier version created without the filter keeps its old filter: delete it, and the service creates it again.

## Run it locally

The service reads its settings from the environment, as it does in the platform. The HTTP server listens on the port of the setting `server.port`, which is 80 unless you set `SERVER_PORT` (or `server.port` in application.properties). Use a port above 1024 on your machine. [docs/MICROSERVICE_LOCAL.md](../../../docs/MICROSERVICE_LOCAL.md) explains the variables and the users. With the fake server, from the root of the repository:

```text
go run ./cmd/c8y-fakeserver -addr 127.0.0.1:8081
export C8Y_BASEURL=http://127.0.0.1:8081
export C8Y_BOOTSTRAP_TENANT=t12345
export C8Y_BOOTSTRAP_USER=servicebootstrap_local
export C8Y_BOOTSTRAP_PASSWORD=bootstrap-pass
SERVER_PORT=8080 go run ./examples/microservice/notification2-microservice
```

Create an event of the type `c8y_MyEvent` for a device (for example with `c8y events create --device <id> --type c8y_MyEvent --text hello`, or with the SDK), and the service writes the summary event.

## Build

The script builds the image and writes `myevent-worker.zip`, which you upload to Cumulocity as a microservice. It needs Docker.

```sh
chmod +x build.sh
./build.sh
```

The manifest `cumulocity.json` is `MULTI_TENANT` and asks for the roles `ROLE_NOTIFICATION_2_ADMIN` (subscriptions and tokens) and `ROLE_EVENT_ADMIN` (the summary events).
