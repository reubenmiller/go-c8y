package lookup_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// The upsert of agents and groups uses the scope of the kind for the lookup and
// its defaults for a new object only.
func TestUpsertOfAKind(t *testing.T) {
	const (
		agent = `{"id":"1","name":"x","c8y_IsDevice":{},"com_cumulocity_model_Agent":{"a":1}}`
		group = `{"id":"1","name":"x","type":"c8y_DeviceSubgroup","c8y_IsDeviceGroup":{}}`
		smart = `{"id":"1","name":"x","type":"c8y_DynamicGroup","c8y_IsDynamicGroup":{},"c8y_DeviceQueryString":"q"}`
	)
	for _, tt := range []struct {
		name    string
		kind    string
		ref     string
		body    string
		found   string // the object of the lookup, empty for none
		sent    string
		status  op.Status
		wantErr string
	}{
		{name: "new agent", kind: "agent", ref: "name:x", body: `{}`, sent: `POST {"c8y_IsDevice":{},"com_cumulocity_model_Agent":{},"name":"x"}`, status: op.StatusCreated},
		{name: "agent", kind: "agent", ref: "name:x", body: `{"type":"t"}`, found: agent, sent: `PUT {"type":"t"}`, status: op.StatusUpdated},
		{name: "same agent", kind: "agent", ref: "name:x", body: `{"name":"x"}`, found: agent, status: op.StatusSkipped},
		{name: "new agent by external id", kind: "agent", ref: "ext:t:y", body: `{"name":"x"}`, sent: `POST {"c8y_IsDevice":{},"com_cumulocity_model_Agent":{},"externalIds":[{"type":"t","externalId":"y"}],"name":"x"}`, status: op.StatusCreated},
		{name: "agent by external id", kind: "agent", ref: "ext:t:y", body: `{"name":"z"}`, found: agent, sent: `PUT {"name":"z"}`, status: op.StatusUpdated},
		{name: "external id of a group", kind: "agent", ref: "ext:t:y", body: `{"name":"z"}`, found: group, wantErr: "agent"},
		{name: "new group", kind: "group", ref: "name:x", body: `{}`, sent: `POST {"c8y_IsDeviceGroup":{},"name":"x","type":"c8y_DeviceGroup"}`, status: op.StatusCreated},
		{name: "new subgroup", kind: "group", ref: "name:x", body: `{"type":"c8y_DeviceSubgroup"}`, sent: `POST {"c8y_IsDeviceGroup":{},"name":"x","type":"c8y_DeviceSubgroup"}`, status: op.StatusCreated},
		{name: "subgroup keeps its type", kind: "group", ref: "name:x", body: `{"a":1}`, found: group, sent: `PUT {"a":1}`, status: op.StatusUpdated},
		{name: "new smart group", kind: "smart", ref: "name:x", body: `{"c8y_DeviceQueryString":"q"}`, sent: `POST {"c8y_DeviceQueryString":"q","c8y_IsDynamicGroup":{},"name":"x","type":"c8y_DynamicGroup"}`, status: op.StatusCreated},
		{name: "new smart group without a query", kind: "smart", ref: "name:x", body: `{}`, wantErr: "needs a query"},
		{name: "new smart group without a query, external id", kind: "smart", ref: "ext:t:y", body: `{}`, wantErr: "needs a query"},
		{name: "smart group without a query, external id", kind: "smart", ref: "ext:t:y", body: `{"name":"z"}`, found: smart, sent: `PUT {"name":"z"}`, status: op.StatusUpdated},
		{name: "wrong kind without a query", kind: "smart", ref: "ext:t:y", body: `{"name":"z"}`, found: agent, wantErr: "smart group"},
		{name: "smart group", kind: "smart", ref: "name:x", body: `{"c8y_DeviceQueryString":"q"}`, found: smart, status: op.StatusSkipped},
		{name: "unknown id", kind: "group", ref: "9", body: `{}`, wantErr: "404"},
		{name: "wildcard", kind: "group", ref: "name:x*", body: `{}`, wantErr: "wildcard"},
		{name: "empty", kind: "group", ref: "", body: `{}`, wantErr: "upsert"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var sent []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method != http.MethodGet {
					body, _ := io.ReadAll(r.Body)
					sent = append(sent, r.Method+" "+strings.TrimSpace(string(body)))
					if r.Method == http.MethodPost {
						w.WriteHeader(http.StatusCreated)
					}
					_, _ = w.Write([]byte(`{"id":"1"}`))
					return
				}
				switch {
				case r.URL.Path == "/inventory/managedObjects":
					_, _ = w.Write([]byte(`{"managedObjects":[` + tt.found + `]}`))
				case tt.found == "":
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"error":"not found"}`))
				case strings.HasPrefix(r.URL.Path, "/identity/"):
					_, _ = w.Write([]byte(`{"externalId":"y","type":"t","managedObject":{"id":"1"}}`))
				default:
					_, _ = w.Write([]byte(tt.found))
				}
			}))
			defer server.Close()
			client, err := api.NewClient(api.ClientOptions{BaseURL: server.URL})
			require.NoError(t, err)
			opt := managedobjects.UpsertOptions{Body: json.RawMessage(tt.body)}
			var res op.Result[jsonmodels.ManagedObject]
			switch tt.kind {
			case "agent":
				res = client.Agents.Upsert(t.Context(), tt.ref, opt)
			case "group":
				res = client.DeviceGroups.Upsert(t.Context(), tt.ref, opt)
			case "smart":
				res = client.SmartGroups.Upsert(t.Context(), tt.ref, opt)
			}
			if tt.wantErr != "" {
				require.ErrorContains(t, res.Err, tt.wantErr)
				assert.Empty(t, sent)
				return
			}
			require.NoError(t, res.Err)
			assert.Equal(t, tt.status, res.Status)
			assert.Equal(t, tt.status != op.StatusCreated, res.Meta["found"])
			if tt.sent == "" {
				assert.Empty(t, sent)
			} else {
				assert.Equal(t, []string{tt.sent}, sent)
			}
		})
	}
}
