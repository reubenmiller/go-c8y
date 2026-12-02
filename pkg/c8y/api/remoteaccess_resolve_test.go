package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testclient"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/remoteaccess_configurations"
)

// TestRemoteAccessManagedObjectIDResolvesReferences checks that every
// ManagedObjectID of the remote access configurations accepts the resolver
// forms of the Source fields, and that a plain id is used without a lookup.
func TestRemoteAccessManagedObjectIDResolvesReferences(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/inventory/managedObjects"):
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"777","name":"dev01"}],"statistics":{"currentPage":1,"pageSize":5}}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/configurations"):
			_, _ = w.Write([]byte(`[{"id":"c1","name":"passthrough","protocol":"PASSTHROUGH","port":22}]`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write([]byte(`{"id":"c1","name":"passthrough","protocol":"PASSTHROUGH"}`))
		}
	}))
	defer srv.Close()
	client := testclient.Must(api.ClientOptions{BaseURL: srv.URL})
	svc := client.RemoteAccess.Configurations
	ctx := context.Background()

	calls := map[string]func(device string) error{
		"List": func(device string) error {
			return svc.List(ctx, remoteaccess_configurations.ListOptions{ManagedObjectID: device}).Err
		},
		"Get": func(device string) error {
			return svc.Get(ctx, remoteaccess_configurations.GetOptions{ManagedObjectID: device, ConfigurationID: "c1"}).Err
		},
		"Create": func(device string) error {
			return svc.Create(ctx, remoteaccess_configurations.CreateOptions{ManagedObjectID: device, Body: map[string]any{"name": "x"}}).Err
		},
		"Update": func(device string) error {
			return svc.Update(ctx, remoteaccess_configurations.UpdateOptions{ManagedObjectID: device, ConfigurationID: "c1", Body: map[string]any{"name": "x"}}).Err
		},
		"Delete": func(device string) error {
			return svc.Delete(ctx, remoteaccess_configurations.DeleteOptions{ManagedObjectID: device, ConfigurationID: "c1"}).Err
		},
		"Detect": func(device string) error {
			_, err := svc.Detect(ctx, remoteaccess_configurations.DetectOptions{ManagedObjectID: device})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			mu.Lock()
			requests = nil
			mu.Unlock()
			if err := call("name:dev01"); err != nil {
				t.Fatalf("name reference: %v", err)
			}
			mu.Lock()
			got := strings.Join(requests, "\n")
			mu.Unlock()
			if !strings.Contains(got, "GET /inventory/managedObjects") {
				t.Errorf("name reference did not look up the device, requests:\n%s", got)
			}
			if !strings.Contains(got, "/service/remoteaccess/devices/777/configurations") {
				t.Errorf("request does not use the resolved id 777, requests:\n%s", got)
			}

			mu.Lock()
			requests = nil
			mu.Unlock()
			if err := call("12345"); err != nil {
				t.Fatalf("id: %v", err)
			}
			mu.Lock()
			got = strings.Join(requests, "\n")
			mu.Unlock()
			if strings.Contains(got, "/inventory/") {
				t.Errorf("a plain id must not be looked up, requests:\n%s", got)
			}
			if !strings.Contains(got, "/service/remoteaccess/devices/12345/configurations") {
				t.Errorf("request does not use the id 12345, requests:\n%s", got)
			}
		})
	}
}
