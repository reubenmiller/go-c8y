// Package microservice is the runtime of a Cumulocity microservice written in
// Go. It reads the bootstrap credentials which the platform gives a
// microservice container, keeps an API client for the microservice and one
// for each subscribed tenant, and serves the endpoints and the middleware
// which every microservice needs.
//
// # Start
//
// [New] reads the bootstrap variables (C8Y_BASEURL, C8Y_BOOTSTRAP_TENANT,
// C8Y_BOOTSTRAP_USER and C8Y_BOOTSTRAP_PASSWORD) and returns a [Microservice]
// without a request. [Microservice.Bootstrap] then loads the application and
// the service users of the subscribed tenants.
//
//	m, err := microservice.New(microservice.Options{})
//	if err != nil {
//		log.Fatal(err)
//	}
//	if err := m.Bootstrap(ctx); err != nil {
//		log.Fatal(err)
//	}
//
// # Serve requests
//
// [Microservice.RegisterHealthEndpoints] adds the health, environment and
// Prometheus endpoints. [Microservice.TenantContext] is an http middleware
// which reads the credentials of the caller, checks them with the platform and
// puts the tenant and a client in the request context, and
// [Microservice.RequireRoles] rejects a caller without the roles.
// [CallerFromContext], [TenantFromContext] and [AuthFromRequest] read the
// result.
//
// # Work for every tenant
//
// [Microservice.ForEachTenant] runs a function with the service user of each
// subscribed tenant, [Microservice.WatchSubscriptions] reacts when a tenant
// subscribes or unsubscribes, and [Microservice.ServiceUserContext] and
// [Microservice.WithServiceUser] build a context for one tenant. A
// [Microservice.Settings] call returns the settings of the application.
//
// The program examples/microservice/helloworld-native shows the pieces
// together.
//
// # Run it locally
//
// The microservice needs no container. Set C8Y_BASEURL and the three
// C8Y_BOOTSTRAP_* variables, and start the program on your machine. Point them
// at the fake server of the repository (go run ./cmd/c8y-fakeserver) or at a
// development tenant: the bootstrap user reads the application and its
// subscriptions, the service users of the subscribed tenants make the calls of
// ForEachTenant and WithServiceUser, and the caller whose credentials you send
// with curl -u makes the calls of a request behind TenantContext. The program
// examples/microservice/local-run and docs/MICROSERVICE_LOCAL.md give the
// steps; the test of the example runs the service against the fake server.
package microservice
