package api_test

import (
	"context"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dryRunClient returns a client and a dry-run context: no request is sent.
func dryRunClient(t *testing.T) (*api.Client, context.Context) {
	t.Helper()
	client, _ := newRecordingClient(t, func(*http.Request) (int, string) { return http.StatusOK, `{}` })
	return client, api.WithDryRun(context.Background(), true)
}

// requestBody reads the body of the request of a dry run.
func requestBody(t *testing.T, req *http.Request) string {
	t.Helper()
	require.NotNil(t, req)
	if req.GetBody == nil {
		return ""
	}
	rc, err := req.GetBody()
	require.NoError(t, err)
	b, err := io.ReadAll(rc)
	require.NoError(t, err)
	return string(b)
}

// typedAs returns v; it compiles only when v has exactly the type T.
func typedAs[T any](v T) T { return v }

// The generated getters return the typed enums (compile test).
func TestTypedGetters(t *testing.T) {
	alarm := jsonmodels.NewAlarm([]byte(`{"severity":"MAJOR","status":"ACTIVE"}`))
	// these calls only compile when the getters return the typed enums
	assert.Equal(t, types.AlarmSeverityMajor, typedAs[types.AlarmSeverity](alarm.Severity()))
	assert.Equal(t, types.AlarmStatusActive, typedAs[types.AlarmStatus](alarm.Status()))

	operation := jsonmodels.NewOperation([]byte(`{"status":"FAILED"}`))
	opStatus := typedAs[types.OperationStatus](operation.Status())
	assert.True(t, opStatus == types.OperationStatusFailed)
	assert.Equal(t, "FAILED", string(opStatus))
}

func TestOperationsUpdateTypedFields(t *testing.T) {
	client, ctx := dryRunClient(t)

	res := client.Operations.Update(ctx, "5", operations.UpdateOptions{
		Status:        types.OperationStatusFailed,
		FailureReason: "timeout",
	})
	require.NoError(t, res.Err)
	assert.JSONEq(t, `{"failureReason":"timeout","status":"FAILED"}`, requestBody(t, res.Request))
	assert.Equal(t, http.MethodPut, res.Request.Method)

	// the typed fields go over Body, fragments after them
	res = client.Operations.Update(ctx, "5", operations.UpdateOptions{
		Body:      map[string]any{"status": "EXECUTING", "c8y_Other": 1},
		Status:    types.OperationStatusSuccessful,
		Fragments: []model.Fragment{model.Frag("c8y_Result", map[string]any{"ok": true})},
	})
	require.NoError(t, res.Err)
	assert.JSONEq(t, `{"status":"SUCCESSFUL","c8y_Other":1,"c8y_Result":{"ok":true}}`, requestBody(t, res.Request))
}

func TestOperationsUpdateBodyOnly(t *testing.T) {
	client, ctx := dryRunClient(t)
	res := client.Operations.Update(ctx, "5", operations.UpdateOptions{Body: map[string]any{"status": "EXECUTING"}})
	require.NoError(t, res.Err)
	assert.Equal(t, `{"status":"EXECUTING"}`, strings.TrimSpace(requestBody(t, res.Request)))
}

func TestAlarmsUpdateTypedFields(t *testing.T) {
	client, ctx := dryRunClient(t)

	res := client.Alarms.Update(ctx, "7", alarms.UpdateOptions{
		Status:   types.AlarmStatusCleared,
		Severity: types.AlarmSeverityMinor,
		Text:     "all good",
	})
	require.NoError(t, res.Err)
	assert.JSONEq(t, `{"severity":"MINOR","status":"CLEARED","text":"all good"}`, requestBody(t, res.Request))

	res = client.Alarms.Update(ctx, "7", alarms.UpdateOptions{Body: map[string]any{"status": "ACKNOWLEDGED"}})
	require.NoError(t, res.Err)
	assert.Equal(t, `{"status":"ACKNOWLEDGED"}`, strings.TrimSpace(requestBody(t, res.Request)))
}

func TestDevicesListNeverSendsAnEmptyQuery(t *testing.T) {
	client, ctx := dryRunClient(t)

	res := client.Devices.List(ctx, devices.ListOptions{})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "$filter=(has(c8y_IsDevice))", q.Get("q"))
	assert.Len(t, q["q"], 1)
}

func TestDevicesListKeepsTheCallerQuery(t *testing.T) {
	client, ctx := dryRunClient(t)

	res := client.Devices.List(ctx, devices.ListOptions{Query: "$filter=(type eq 'x') $orderby=name"})
	require.NoError(t, res.Err)
	assert.Equal(t, "$filter=(type eq 'x') $orderby=name", res.Request.URL.Query().Get("q"))
}

// The platform ignores type and fragmentType when q is set (live test), so
// List folds them into q and does not send them as parameters.
func TestDevicesListFoldsTypeAndFragmentTypeIntoTheQuery(t *testing.T) {
	client, ctx := dryRunClient(t)

	res := client.Devices.List(ctx, devices.ListOptions{Type: "t1", FragmentType: "c8y_X", Text: "abc"})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "$filter=(type eq 't1') and has(c8y_X)", q.Get("q"))
	assert.Empty(t, q["type"])
	assert.Empty(t, q["fragmentType"])
	assert.Equal(t, "abc", q.Get("text"))

	res = client.Devices.List(ctx, devices.ListOptions{Type: "t1", Query: "$filter=(name eq 'a') $orderby=name"})
	require.NoError(t, res.Err)
	assert.Equal(t, "$filter=((name eq 'a')) and (type eq 't1') $orderby=name", res.Request.URL.Query().Get("q"))
}

// ListAll with no query: the first page asks for the devices, the following
// pages for the _id cursor (the device query implies the device criterion).
func TestDevicesListAllWithIDCursor(t *testing.T) {
	var queries []url.Values
	client, _ := newRecordingClient(t, func(r *http.Request) (int, string) {
		queries = append(queries, r.URL.Query())
		if len(queries) == 1 {
			return http.StatusOK, `{"managedObjects":[{"id":"1"},{"id":"2"}]}`
		}
		return http.StatusOK, `{"managedObjects":[]}`
	})

	items, err := client.Devices.ListAll(context.Background(), devices.ListOptions{
		PaginationOptions: pagination.PaginationOptions{PageSize: 2},
	}).Collect()
	require.NoError(t, err)
	assert.Len(t, items, 2)
	require.GreaterOrEqual(t, len(queries), 2)
	for _, q := range queries {
		assert.NotEmpty(t, q.Get("q"), "the device list never sends an empty q")
	}
	assert.Contains(t, queries[len(queries)-1].Get("q"), "_id gt '2'")
}

func TestRemoveFragmentIsSentAsNull(t *testing.T) {
	client, ctx := dryRunClient(t)

	res := client.ManagedObjects.Update(ctx, "5", managedobjects.UpdateOptions{
		Fragments: []model.Fragment{model.RemoveFragment("c8y_X")},
	})
	require.NoError(t, res.Err)
	assert.Equal(t, `{"c8y_X":null}`, strings.TrimSpace(requestBody(t, res.Request)))

	res = client.ManagedObjects.Update(ctx, "5", managedobjects.UpdateOptions{
		Body:      map[string]any{"c8y_X": map[string]any{"a": 1, "b": 2}},
		Fragments: []model.Fragment{model.Frag("c8y_X", map[string]any{"b": nil})},
	})
	require.NoError(t, res.Err)
	assert.JSONEq(t, `{"c8y_X":{"a":1,"b":null}}`, requestBody(t, res.Request))
}

// A connection failure has one retry answer: Retryable.
func TestConnectionRefusedIsRetryable(t *testing.T) {
	refused, err := api.NewClient(api.ClientOptions{
		BaseURL: "http://127.0.0.1:1",
		Retry:   &api.RetryOptions{Count: 1, WaitMin: time.Millisecond, WaitMax: time.Millisecond},
		Auth: authentication.AuthOptions{
			Tenant: "t100", Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	require.NoError(t, err)

	res := refused.Alarms.Get(context.Background(), "1", alarms.GetOptions{})
	require.Error(t, res.Err)
	assert.True(t, res.Retryable)
	assert.True(t, api.IsTemporary(res.Err))
}

func TestNoMatchKeepsItsMeta(t *testing.T) {
	r := op.NoMatch[jsonmodels.Microservice](map[string]any{"name": "x"})
	assert.Equal(t, op.StatusNoMatch, r.Status)
	assert.Equal(t, "x", r.Meta["name"])
}

// alarmPages serves pages of 2 alarms and fails the page failAt with a 400.
func alarmPages(t *testing.T, failAt int) *api.Client {
	t.Helper()
	client, _ := newRecordingClient(t, func(r *http.Request) (int, string) {
		page := 1
		if v := r.URL.Query().Get("currentPage"); v != "" {
			_, _ = fmt.Sscanf(v, "%d", &page)
		}
		if page == failAt {
			return http.StatusBadRequest, `{"error":"general/internal","message":"page failed"}`
		}
		return http.StatusOK, fmt.Sprintf(`{"next":"http://x/next","alarms":[{"id":"%d"},{"id":"%d"}]}`, page*10+1, page*10+2)
	})
	return client
}

func thirdPageOptions() alarms.ListOptions {
	return alarms.ListOptions{PaginationOptions: pagination.PaginationOptions{
		PageSize: 2, Strategy: pagination.StrategyOffset, ReadAhead: -1,
	}}
}

func TestIteratorSeqStopsAtTheFirstError(t *testing.T) {
	client := alarmPages(t, 3)
	it := client.Alarms.ListAll(context.Background(), thirdPageOptions())

	var ids []string
	for alarm := range it.Seq() {
		ids = append(ids, alarm.ID())
	}
	assert.Equal(t, []string{"11", "12", "21", "22"}, ids)
	require.Error(t, it.Err())
	assert.Contains(t, it.Err().Error(), "page failed")
}

func TestIteratorCollectReturnsThePartialWalk(t *testing.T) {
	client := alarmPages(t, 3)
	it := client.Alarms.ListAll(context.Background(), thirdPageOptions())

	items, err := it.Collect()
	require.Error(t, err)
	assert.Len(t, items, 4)
	assert.Equal(t, err, it.Err())
}

func TestIteratorCollectWithoutError(t *testing.T) {
	client := alarmPages(t, 99)
	opts := thirdPageOptions()
	opts.MaxItems = 5
	items, err := client.Alarms.ListAll(context.Background(), opts).Collect()
	require.NoError(t, err)
	assert.Len(t, items, 5)
}

func TestNewIteratorRecordsItsError(t *testing.T) {
	boom := fmt.Errorf("stream broke")
	var seq iter.Seq2[int, error] = func(yield func(int, error) bool) {
		if !yield(1, nil) {
			return
		}
		yield(0, boom)
	}

	it := pagination.NewIterator(seq)
	var got []int
	for v := range it.Seq() {
		got = append(got, v)
	}
	assert.Equal(t, []int{1}, got)
	assert.Equal(t, boom, it.Err())

	it = pagination.NewIterator(seq)
	items, err := it.Collect()
	assert.Equal(t, []int{1}, items)
	assert.Equal(t, boom, err)
	assert.Equal(t, boom, it.Err())

	it = pagination.NewIterator(seq)
	for _, err := range it.Items() {
		if err != nil {
			break
		}
	}
	assert.Equal(t, boom, it.Err())
}

// The Data of a list result is the page as a JSON array: Items() reads it.
func TestListResultIsAPage(t *testing.T) {
	client, _ := newRecordingClient(t, func(*http.Request) (int, string) {
		return http.StatusOK, `{"alarms":[{"id":"1"},{"id":"2"},{"id":"3"}]}`
	})
	res := client.Alarms.List(context.Background(), alarms.ListOptions{})
	require.NoError(t, res.Err)

	n := 0
	for _, err := range res.Items() {
		require.NoError(t, err)
		n++
	}
	assert.Equal(t, 3, n)
	assert.Empty(t, res.Data.ID(), "the Data of a list result is the page array, not an item")
	items, err := res.Collect()
	require.NoError(t, err)
	assert.Len(t, items, 3)
}
