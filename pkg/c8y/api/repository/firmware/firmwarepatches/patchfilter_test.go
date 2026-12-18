package firmwarepatches

import (
	"context"
	"net/http"
	"testing"
)

// TestListQueryHoldsOnlyPatches pins the query of the patch service: it keeps
// has(c8y_Patch), so a firmware version is never returned as a patch.
func TestListQueryHoldsOnlyPatches(t *testing.T) {
	const tail = " $orderby=c8y_Firmware.version,creationTime"
	tests := []struct {
		name string
		opt  ListOptions
		want string
	}{
		{"all patches", ListOptions{FirmwareID: "12345"}, "$filter=(type eq 'c8y_FirmwareBinary') and bygroupid(12345) and has(c8y_Patch)" + tail},
		{"version", ListOptions{FirmwareID: "12345", Version: "1.0.1"}, "$filter=(type eq 'c8y_FirmwareBinary') and (c8y_Firmware.version eq '1.0.1') and bygroupid(12345) and has(c8y_Patch)" + tail},
		{"dependency", ListOptions{FirmwareID: "12345", DependencyVersion: "1.0.0"}, "$filter=(type eq 'c8y_FirmwareBinary') and bygroupid(12345) and has(c8y_Patch) and (c8y_Patch.dependency eq '1.0.0')" + tail},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL.Query().Get("query")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"managedObjects":[]}`))
			})
			defer closeFn()
			if res := svc.List(context.Background(), tc.opt); res.Err != nil {
				t.Fatalf("List: %v", res.Err)
			}
			if got != tc.want {
				t.Errorf("query = %q, want %q", got, tc.want)
			}
		})
	}
}
