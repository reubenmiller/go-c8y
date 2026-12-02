package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tsLookupServer answers the device lookup by name with the id 42, and any
// other request with an empty object.
func tsLookupServer(t *testing.T) (*scriptServer, *Client) {
	t.Helper()
	ss := newScriptServer(t, func(r recorded, n int) (int, string) {
		if r.Method == http.MethodGet && r.Path == "/inventory/managedObjects" {
			return http.StatusOK, `{"managedObjects":[{"id":"42","name":"dev01"}],"statistics":{"currentPage":1,"pageSize":5}}`
		}
		return http.StatusOK, `{"id":"7"}`
	})
	return ss, newScriptClient(ss)
}

// lastBody is the body of the last request.
func (ss *scriptServer) lastBody(t *testing.T) string {
	t.Helper()
	ss.mu.Lock()
	defer ss.mu.Unlock()
	require.NotEmpty(t, ss.requests)
	return strings.TrimSpace(ss.requests[len(ss.requests)-1].Body)
}

// The typed fields of the create options of the time series services are
// applied over Body: Body is the base document, a typed field which is not
// empty sets its key, the fragments are deep-merged, and a reference in a typed
// field or in Body is resolved. A Body which no typed field changes gets no
// key (the alarm is not given the time of now).
func TestTimeSeriesBody_TypedFieldsOverBody(t *testing.T) {
	ctx := context.Background()
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	frag := []model.Fragment{model.Frag("c8y_X", map[string]any{"a": 1})}

	t.Run("alarms", func(t *testing.T) {
		ss, c := tsLookupServer(t)
		body := map[string]any{"type": "from-body", "text": "kept", "source": map[string]any{"id": "5"}}

		res := c.Alarms.Create(ctx, alarms.CreateOptions{Body: body})
		require.NoError(t, res.Err)
		assert.JSONEq(t, `{"type":"from-body","text":"kept","source":{"id":"5"}}`, ss.lastBody(t), "no time is added to a body")

		res = c.Alarms.Create(ctx, alarms.CreateOptions{
			Body: body, Source: "name:dev01", Type: "typed", Severity: types.AlarmSeverityMajor,
			Status: types.AlarmStatusActive, Time: ts, Fragments: frag,
		})
		require.NoError(t, res.Err)
		assert.JSONEq(t, `{"type":"typed","text":"kept","source":{"id":"42"},"severity":"MAJOR","status":"ACTIVE","time":"2024-01-02T03:04:05Z","c8y_X":{"a":1}}`, ss.lastBody(t))
		assert.Equal(t, "42", res.Meta["id"], "the resolved source")

		res = c.Alarms.Upsert(ctx, alarms.CreateOptions{Body: body, Text: "typed"})
		require.NoError(t, res.Err)
		assert.Equal(t, "/alarm/alarms/upsert", ss.requests[len(ss.requests)-1].Path)
		assert.JSONEq(t, `{"type":"from-body","text":"typed","source":{"id":"5"}}`, ss.lastBody(t))

		// the caller's body is not modified
		assert.Equal(t, map[string]any{"type": "from-body", "text": "kept", "source": map[string]any{"id": "5"}}, body)
	})

	t.Run("events", func(t *testing.T) {
		ss, c := tsLookupServer(t)
		body := map[string]any{"source": map[string]any{"id": "name:dev01"}, "type": "from-body", "text": "kept"}

		require.NoError(t, c.Events.Create(ctx, events.CreateOptions{Body: body}).Err)
		assert.JSONEq(t, `{"source":{"id":"42"},"type":"from-body","text":"kept"}`, ss.lastBody(t), "the reference in the body is resolved")

		require.NoError(t, c.Events.Create(ctx, events.CreateOptions{Body: body, Type: "typed", Time: ts, Fragments: frag}).Err)
		assert.JSONEq(t, `{"source":{"id":"42"},"type":"typed","text":"kept","time":"2024-01-02T03:04:05Z","c8y_X":{"a":1}}`, ss.lastBody(t))
	})

	t.Run("measurements", func(t *testing.T) {
		ss, c := tsLookupServer(t)
		body := []byte(`{"type":"from-body","source":{"id":"5"}}`)

		require.NoError(t, c.Measurements.Create(ctx, measurements.CreateOptions{Body: body}).Err)
		assert.Equal(t, string(body), ss.lastBody(t), "a body which nothing changes is sent as it is")

		require.NoError(t, c.Measurements.Create(ctx, measurements.CreateOptions{Body: body, Source: "name:dev01", Fragments: frag}).Err)
		assert.JSONEq(t, `{"type":"from-body","source":{"id":"42"},"c8y_X":{"a":1}}`, ss.lastBody(t))
	})

	t.Run("operations", func(t *testing.T) {
		ss, c := tsLookupServer(t)
		body := map[string]any{"deviceId": "5", "agentId": "name:dev01", "description": "from-body"}

		require.NoError(t, c.Operations.Create(ctx, operations.CreateOptions{Body: body}).Err)
		assert.JSONEq(t, `{"deviceId":"5","agentId":"42","description":"from-body"}`, ss.lastBody(t))

		require.NoError(t, c.Operations.Create(ctx, operations.CreateOptions{Body: body, DeviceID: "name:dev01", Description: "typed"}).Err)
		assert.JSONEq(t, `{"deviceId":"42","agentId":"42","description":"typed"}`, ss.lastBody(t), "the agent of the body is resolved too")
	})
}

// A device which cannot be found fails the create, before any create request.
func TestTimeSeriesBody_UnknownReference(t *testing.T) {
	ss := newScriptServer(t, func(r recorded, n int) (int, string) {
		return http.StatusOK, `{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":5}}`
	})
	c := newScriptClient(ss)
	ctx := context.Background()

	for name, res := range map[string]error{
		"typed source": c.Events.Create(ctx, events.CreateOptions{Body: map[string]any{"type": "t"}, Source: "name:nope"}).Err,
		"body source":  c.Events.Create(ctx, events.CreateOptions{Body: map[string]any{"source": map[string]any{"id": "name:nope"}}}).Err,
	} {
		assert.Error(t, res, name)
	}
	assert.Empty(t, ss.matching(http.MethodPost, "/event/events"), "nothing is created")
}
