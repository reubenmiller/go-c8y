// Example of running a microservice on your own machine, outside the platform.
//
// The service reads the same environment variables as inside the platform
// (C8Y_BASEURL and the C8Y_BOOTSTRAP_* variables), so it runs unchanged
// against the fake server (cmd/c8y-fakeserver) or against a real tenant. See
// the README of this directory.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/microservice"
)

// newHandler creates the microservice from the environment, bootstraps it and
// returns the http handler of the service.
func newHandler(ctx context.Context) (http.Handler, error) {
	ms, err := microservice.New(microservice.Options{})
	if err != nil {
		return nil, err
	}
	if err := ms.Bootstrap(ctx); err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	ms.RegisterHealthEndpoints(mux)

	// The caller's credentials, forwarded by the platform (or sent by you with
	// curl -u), bind the tenant to the request context: the call below runs as
	// the caller.
	scoped := ms.TenantContext()
	mux.Handle("GET /devices", scoped(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		result := ms.Client.Devices.List(r.Context(), devices.ListOptions{
			PaginationOptions: pagination.NewPaginationOptions(10),
		})
		if result.Err != nil {
			http.Error(w, result.Err.Error(), http.StatusBadGateway)
			return
		}
		names := []string{}
		for item, err := range result.Items() {
			if err == nil {
				names = append(names, item.Name())
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tenant":  microservice.TenantFromContext(r.Context()),
			"devices": names,
		})
	})))
	return mux, nil
}

func main() {
	handler, err := newHandler(context.Background())
	if err != nil {
		log.Fatalf("Could not start the microservice: %v", err)
	}
	addr := os.Getenv("SERVER_PORT")
	if addr == "" {
		addr = "8080"
	}
	log.Printf("Listening on :%s", addr)
	log.Fatal(http.ListenAndServe(":"+addr, handler))
}
