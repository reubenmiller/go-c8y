package api

// The requests of the time series and file services (alarms, events,
// measurements, operations, binaries, event binaries, bulk operations and audit
// records) are the same before and after step 4b of the change
// one-crud-shape: the same method, path, query, content type, accept header and
// body bytes. A raw body is sent byte for byte, a reference in it is resolved,
// and the typed options build the same body as before.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/auditrecords"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/bulkoperations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

var tsBoundary = regexp.MustCompile(`boundary=[0-9a-f]+|--[0-9a-f]{20,}(--)?`)

// tsRequests runs one call against a fresh server and returns the requests it
// made as text: method, path and query, the content type and accept headers,
// and the body (a multipart boundary is replaced).
func tsRequests(t *testing.T, call func(c *Client) error) []string {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		n++
		first := n == 1
		line := r.Method + " " + r.URL.RequestURI() + " | ct=" + tsBoundary.ReplaceAllString(r.Header.Get("Content-Type"), "boundary=B") +
			" | accept=" + r.Header.Get("Accept") + " | " + tsBoundary.ReplaceAllString(string(b), "--B")
		lines = append(lines, line)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/inventory/managedObjects":
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"42","name":"dev01","type":"c8y_Device"}],"statistics":{"currentPage":1,"pageSize":5}}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/binaries") && strings.Contains(string(b), "data") && first:
			// the first upload of an upsert finds a binary already attached
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"general/internalError","message":"exists"}`))
		default:
			_, _ = w.Write([]byte(`{"id":"7"}`))
		}
	}))
	defer srv.Close()
	c := mustNewClient(ClientOptions{
		BaseURL:          srv.URL,
		SkipTenantLookup: true,
		Auth: authentication.AuthOptions{
			Tenant: "t100", Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	c.Resty().SetRetryWaitTime(0).SetRetryMaxWaitTime(0)
	_ = call(c)
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), lines...)
}

type tsCase struct {
	name string
	call func(c *Client) error
}

func tsCases() []tsCase {
	ctx := context.Background()
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	// key order, nesting and numbers which a re-encoding would change
	raw := json.RawMessage(`{"zeta":1,"source":{"id":"5"},"deviceId":"5","type":"t","c8y_X":{"b":[2,1],"a":1.50}}`)
	refBody := map[string]any{"source": map[string]any{"id": "name:dev01"}, "type": "t"}
	opBody := map[string]any{"deviceId": "name:dev01", "agentId": "name:dev01", "status": "EXECUTING"}
	bulkBody := map[string]any{"groupId": "name:dev01", "creationRamp": 1}
	auditBody := map[string]any{"type": "Inventory", "text": "details", "source": map[string]any{"id": "12345"}}
	return []tsCase{
		{"alarms.Get", func(c *Client) error { return c.Alarms.Get(ctx, "7", alarms.GetOptions{}).Err }},
		{"alarms.Update raw", func(c *Client) error { return c.Alarms.Update(ctx, "7", alarms.UpdateOptions{Body: raw}).Err }},
		{"alarms.Update map", func(c *Client) error {
			return c.Alarms.Update(ctx, "7", alarms.UpdateOptions{Body: map[string]any{"status": "CLEARED", "text": "t"}}).Err
		}},
		{"alarms.Create raw", func(c *Client) error { return c.Alarms.Create(ctx, alarms.CreateOptions{Body: raw}).Err }},
		{"alarms.Create map", func(c *Client) error { return c.Alarms.Create(ctx, alarms.CreateOptions{Body: refBody}).Err }},
		{"alarms.Create typed", func(c *Client) error {
			return c.Alarms.Create(ctx, alarms.CreateOptions{Source: "name:dev01", Type: "t", Text: "x", Severity: types.AlarmSeverityMajor, Status: types.AlarmStatusActive, Time: ts, Fragments: []model.Fragment{model.Frag("c8y_X", map[string]any{"a": 1})}}).Err
		}},
		{"alarms.Upsert raw", func(c *Client) error { return c.Alarms.Upsert(ctx, alarms.CreateOptions{Body: raw}).Err }},
		{"alarms.Upsert typed", func(c *Client) error {
			return c.Alarms.Upsert(ctx, alarms.CreateOptions{Source: "5", Type: "t", Time: ts}).Err
		}},
		{"events.Get", func(c *Client) error { return c.Events.Get(ctx, "7", events.GetOptions{}).Err }},
		{"events.Update raw", func(c *Client) error { return c.Events.Update(ctx, "7", events.UpdateOptions{Body: raw}).Err }},
		{"events.Delete", func(c *Client) error { return c.Events.Delete(ctx, "7", events.DeleteOptions{}).Err }},
		{"events.Create raw", func(c *Client) error { return c.Events.Create(ctx, events.CreateOptions{Body: raw}).Err }},
		{"events.Create map", func(c *Client) error { return c.Events.Create(ctx, events.CreateOptions{Body: refBody}).Err }},
		{"events.Create typed", func(c *Client) error {
			return c.Events.Create(ctx, events.CreateOptions{Source: "name:dev01", Type: "t", Text: "x", Time: ts, Fragments: []model.Fragment{model.Frag("c8y_X", map[string]any{"a": 1})}}).Err
		}},
		{"measurements.Get", func(c *Client) error { return c.Measurements.Get(ctx, "7", measurements.GetOptions{}).Err }},
		{"measurements.Delete", func(c *Client) error { return c.Measurements.Delete(ctx, "7", measurements.DeleteOptions{}).Err }},
		{"measurements.Create raw", func(c *Client) error { return c.Measurements.Create(ctx, measurements.CreateOptions{Body: raw}).Err }},
		{"measurements.Create map", func(c *Client) error {
			return c.Measurements.Create(ctx, measurements.CreateOptions{Body: refBody}).Err
		}},
		{"measurements.Create typed", func(c *Client) error {
			return c.Measurements.Create(ctx, measurements.CreateOptions{Source: "name:dev01", Type: "t", Time: ts, Fragments: []model.Fragment{model.Frag("c8y_T", map[string]any{"T": map[string]any{"value": 1.5}})}}).Err
		}},
		{"operations.Get", func(c *Client) error { return c.Operations.Get(ctx, "7", operations.GetOptions{}).Err }},
		{"operations.Update raw", func(c *Client) error { return c.Operations.Update(ctx, "7", operations.UpdateOptions{Body: raw}).Err }},
		{"operations.Update map", func(c *Client) error {
			return c.Operations.Update(ctx, "7", operations.UpdateOptions{Body: opBody}).Err
		}},
		{"operations.Create raw", func(c *Client) error { return c.Operations.Create(ctx, operations.CreateOptions{Body: raw}).Err }},
		{"operations.Create map", func(c *Client) error { return c.Operations.Create(ctx, operations.CreateOptions{Body: opBody}).Err }},
		{"operations.Create typed", func(c *Client) error {
			return c.Operations.Create(ctx, operations.CreateOptions{DeviceID: "name:dev01", Description: "d", Fragments: []model.Fragment{model.Frag("c8y_Restart", map[string]any{})}}).Err
		}},
		{"binaries.Download", func(c *Client) error { return c.Binaries.Download(ctx, "7", binaries.DownloadOptions{}).Err }},
		{"binaries.Delete", func(c *Client) error { return c.Binaries.Delete(ctx, "7", binaries.DeleteOptions{}).Err }},
		{"binaries.Create", func(c *Client) error {
			return c.Binaries.Create(ctx, binaries.CreateOptions{Reader: strings.NewReader("hello"), Name: "a.txt", ContentType: "text/plain", Properties: map[string]any{"k": "v"}}).Err
		}},
		{"binaries.Update", func(c *Client) error {
			return c.Binaries.Update(ctx, "7", binaries.UpdateOptions{Reader: strings.NewReader("replaced")}).Err
		}},
		{"eventbinaries.Download", func(c *Client) error {
			return c.Events.Binaries.Download(ctx, "7", eventbinaries.DownloadOptions{}).Err
		}},
		{"eventbinaries.Delete", func(c *Client) error { return c.Events.Binaries.Delete(ctx, "7", eventbinaries.DeleteOptions{}).Err }},
		{"eventbinaries.Create", func(c *Client) error {
			return c.Events.Binaries.Create(ctx, "7", eventbinaries.CreateOptions{Reader: strings.NewReader("hello"), Name: "a.txt", ContentType: "text/plain"}).Err
		}},
		{"eventbinaries.Update", func(c *Client) error {
			return c.Events.Binaries.Update(ctx, "7", eventbinaries.UpdateOptions{Reader: strings.NewReader("replaced")}).Err
		}},
		{"eventbinaries.Upsert existing", func(c *Client) error {
			return c.Events.Binaries.Upsert(ctx, "7", eventbinaries.CreateOptions{Reader: strings.NewReader("data"), Name: "a.txt"}).Err
		}},
		{"bulkoperations.Get", func(c *Client) error { return c.BulkOperations.Get(ctx, "7", bulkoperations.GetOptions{}).Err }},
		{"bulkoperations.Create", func(c *Client) error {
			return c.BulkOperations.Create(ctx, bulkoperations.CreateOptions{Body: bulkBody}).Err
		}},
		{"bulkoperations.Update", func(c *Client) error {
			return c.BulkOperations.Update(ctx, "7", bulkoperations.UpdateOptions{Body: map[string]any{"creationRamp": 15}}).Err
		}},
		{"bulkoperations.Delete", func(c *Client) error { return c.BulkOperations.Delete(ctx, "7", bulkoperations.DeleteOptions{}).Err }},
		{"auditrecords.Get", func(c *Client) error { return c.AuditRecords.Get(ctx, "7", auditrecords.GetOptions{}).Err }},
		{"auditrecords.Create", func(c *Client) error {
			return c.AuditRecords.Create(ctx, auditrecords.CreateOptions{Body: auditBody}).Err
		}},
	}
}

func TestCRUDShape_TimeSeriesRequestsUnchanged(t *testing.T) {
	for _, tc := range tsCases() {
		t.Run(tc.name, func(t *testing.T) {
			want, ok := tsBefore[tc.name]
			require.True(t, ok, "recorded before 4b")
			assert.Equal(t, want, tsRequests(t, tc.call))
		})
	}
}

// tsBefore is what each call sent before step 4b of the change one-crud-shape: the
// requests recorded from the API of origin/v2 at fd4f576c with the same calls
// (the receiving side of tsRequests is the same).
var tsBefore = map[string][]string{
	"alarms.Create map": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /alarm/alarms | ct=application/json | accept=application/json | {\"source\":{\"id\":\"42\"},\"type\":\"t\"}\n",
	},
	"alarms.Create raw": {
		"POST /alarm/alarms | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
	"alarms.Create typed": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /alarm/alarms | ct=application/json | accept=application/json | {\"c8y_X\":{\"a\":1},\"severity\":\"MAJOR\",\"source\":{\"id\":\"42\"},\"status\":\"ACTIVE\",\"text\":\"x\",\"time\":\"2024-01-02T03:04:05Z\",\"type\":\"t\"}",
	},
	"alarms.Get": {
		"GET /alarm/alarms/7 | ct= | accept=application/json | ",
	},
	"alarms.Update map": {
		"PUT /alarm/alarms/7 | ct=application/json | accept=application/json | {\"status\":\"CLEARED\",\"text\":\"t\"}\n",
	},
	"alarms.Update raw": {
		"PUT /alarm/alarms/7 | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
	"alarms.Upsert raw": {
		"POST /alarm/alarms/upsert | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
	"alarms.Upsert typed": {
		"POST /alarm/alarms/upsert | ct=application/json | accept=application/json | {\"source\":{\"id\":\"5\"},\"time\":\"2024-01-02T03:04:05Z\",\"type\":\"t\"}",
	},
	"auditrecords.Create": {
		"POST /audit/auditRecords | ct=application/json | accept=application/json | {\"source\":{\"id\":\"12345\"},\"text\":\"details\",\"type\":\"Inventory\"}\n",
	},
	"auditrecords.Get": {
		"GET /audit/auditRecords/7 | ct= | accept=application/json | ",
	},
	"binaries.Create": {
		"POST /inventory/binaries | ct=multipart/form-data; boundary=B | accept=application/json | --B\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.txt\"\r\nContent-Type: text/plain\r\n\r\nhello\r\n--B\r\nContent-Disposition: form-data; name=\"object\"\r\n\r\n{\"k\":\"v\",\"name\":\"a.txt\",\"type\":\"text/plain\"}\r\n--B\r\n",
	},
	"binaries.Delete": {
		"DELETE /inventory/binaries/7 | ct= | accept= | ",
	},
	"binaries.Download": {
		"GET /inventory/binaries/7 | ct= | accept= | ",
	},
	"binaries.Update": {
		"PUT /inventory/binaries/7 | ct=application/octet-stream | accept=application/json | replaced",
	},
	"bulkoperations.Create": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3Dhas%28c8y_IsDeviceGroup%29+and+%28name+eq+%27dev01%27%29+%24orderby%3Dname&withChildren=false | ct= | accept= | ",
		"POST /devicecontrol/bulkoperations | ct=application/json | accept=application/json | {\"creationRamp\":1,\"groupId\":\"42\"}\n",
	},
	"bulkoperations.Delete": {
		"DELETE /devicecontrol/bulkoperations/7 | ct= | accept= | ",
	},
	"bulkoperations.Get": {
		"GET /devicecontrol/bulkoperations/7 | ct= | accept=application/json | ",
	},
	"bulkoperations.Update": {
		"PUT /devicecontrol/bulkoperations/7 | ct=application/json | accept=application/json | {\"creationRamp\":15}\n",
	},
	"eventbinaries.Create": {
		"POST /event/events/7/binaries | ct=multipart/form-data; boundary=B | accept=application/json | --B\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.txt\"\r\nContent-Type: text/plain\r\n\r\nhello\r\n--B\r\nContent-Disposition: form-data; name=\"object\"\r\n\r\n{\"name\":\"a.txt\",\"type\":\"text/plain\"}\r\n--B\r\n",
	},
	"eventbinaries.Delete": {
		"DELETE /event/events/7/binaries | ct= | accept= | ",
	},
	"eventbinaries.Download": {
		"GET /event/events/7/binaries | ct= | accept= | ",
	},
	"eventbinaries.Update": {
		"PUT /event/events/7/binaries | ct=application/octet-stream | accept=application/json | replaced",
	},
	// The PUT after the 409 carries the content again (it was empty: the POST had consumed the reader).
	"eventbinaries.Upsert existing": {
		"POST /event/events/7/binaries | ct=multipart/form-data; boundary=B | accept=application/json | --B\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.txt\"\r\nContent-Type: text/plain\r\n\r\ndata\r\n--B\r\nContent-Disposition: form-data; name=\"object\"\r\n\r\n{\"name\":\"a.txt\",\"type\":\"text/plain; charset=utf-8\"}\r\n--B\r\n",
		"PUT /event/events/7/binaries | ct=application/octet-stream | accept=application/json | data",
	},
	"events.Create map": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /event/events | ct=application/json | accept=application/json | {\"source\":{\"id\":\"42\"},\"type\":\"t\"}\n",
	},
	"events.Create raw": {
		"POST /event/events | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
	"events.Create typed": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /event/events | ct=application/json | accept=application/json | {\"c8y_X\":{\"a\":1},\"source\":{\"id\":\"42\"},\"text\":\"x\",\"time\":\"2024-01-02T03:04:05Z\",\"type\":\"t\"}",
	},
	"events.Delete": {
		"DELETE /event/events/7 | ct= | accept= | ",
	},
	"events.Get": {
		"GET /event/events/7 | ct= | accept=application/json | ",
	},
	"events.Update raw": {
		"PUT /event/events/7 | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
	"measurements.Create map": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /measurement/measurements | ct=application/json | accept=application/json | {\"source\":{\"id\":\"42\"},\"type\":\"t\"}\n",
	},
	"measurements.Create raw": {
		"POST /measurement/measurements | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
	"measurements.Create typed": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /measurement/measurements | ct=application/json | accept=application/json | {\"c8y_T\":{\"T\":{\"value\":1.5}},\"source\":{\"id\":\"42\"},\"time\":\"2024-01-02T03:04:05Z\",\"type\":\"t\"}",
	},
	"measurements.Delete": {
		"DELETE /measurement/measurements/7 | ct= | accept= | ",
	},
	"measurements.Get": {
		"GET /measurement/measurements/7 | ct= | accept=application/json | ",
	},
	"operations.Create map": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /devicecontrol/operations | ct=application/json | accept=application/json | {\"agentId\":\"42\",\"deviceId\":\"42\",\"status\":\"EXECUTING\"}\n",
	},
	"operations.Create raw": {
		"POST /devicecontrol/operations | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
	"operations.Create typed": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /devicecontrol/operations | ct=application/json | accept=application/json | {\"c8y_Restart\":{},\"description\":\"d\",\"deviceId\":\"42\"}",
	},
	"operations.Get": {
		"GET /devicecontrol/operations/7 | ct= | accept=application/json | ",
	},
	"operations.Update map": {
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"GET /inventory/managedObjects?pageSize=1&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"PUT /devicecontrol/operations/7 | ct=application/json | accept=application/json | {\"agentId\":\"42\",\"deviceId\":\"42\",\"status\":\"EXECUTING\"}\n",
	},
	"operations.Update raw": {
		"PUT /devicecontrol/operations/7 | ct=application/json | accept=application/json | {\"zeta\":1,\"source\":{\"id\":\"5\"},\"deviceId\":\"5\",\"type\":\"t\",\"c8y_X\":{\"b\":[2,1],\"a\":1.50}}\n",
	},
}
