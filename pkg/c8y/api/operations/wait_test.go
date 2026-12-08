package operations_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// step is one answer of the scripted server: a status code and a body. The
// last step repeats.
type step struct {
	code int
	body string
}

func opBody(status, reason string) string {
	if reason == "" {
		return fmt.Sprintf(`{"id":"55","status":%q,"deviceId":"12"}`, status)
	}
	return fmt.Sprintf(`{"id":"55","status":%q,"deviceId":"12","failureReason":%q}`, status, reason)
}

// scriptedClient returns a client for a server which answers every request
// with the next step, and the list of the requests it saw.
func scriptedClient(t *testing.T, steps ...step) (*api.Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s := steps[min(len(seen), len(steps)-1)]
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.code)
		_, _ = io.WriteString(w, s.body)
	}))
	t.Cleanup(ts.Close)
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: ts.URL,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Retry:   &api.RetryOptions{Count: api.RetryNone},
		Auth: authentication.AuthOptions{
			Tenant: "t1", Username: "u", Password: "p",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	return client, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

var fast = operations.WaitOptions{Interval: time.Millisecond, MaxInterval: 5 * time.Millisecond}

func TestWaitSucceeds(t *testing.T) {
	client, seen := scriptedClient(t,
		step{200, opBody("PENDING", "")},
		step{200, opBody("EXECUTING", "")},
		step{200, opBody("SUCCESSFUL", "")},
	)
	res := client.Operations.Wait(context.Background(), "55", fast)
	require.NoError(t, res.Err)
	assert.Equal(t, types.OperationStatusSuccessful, res.Data.Status())
	assert.Equal(t, []string{
		"GET /devicecontrol/operations/55",
		"GET /devicecontrol/operations/55",
		"GET /devicecontrol/operations/55",
	}, seen())
}

func TestWaitFailedGivesErrFailed(t *testing.T) {
	client, _ := scriptedClient(t,
		step{200, opBody("EXECUTING", "")},
		step{200, opBody("FAILED", "disk full")},
	)
	res := client.Operations.Wait(context.Background(), "55", fast)
	require.ErrorIs(t, res.Err, operations.ErrFailed)
	var we *operations.WaitError
	require.ErrorAs(t, res.Err, &we)
	assert.Equal(t, "disk full", we.FailureReason)
	assert.Equal(t, types.OperationStatusFailed, we.Status)
	assert.Contains(t, we.Error(), "disk full")
	assert.Equal(t, "55", res.Data.ID())
}

func TestWaitForFailedStatusIsNotAnError(t *testing.T) {
	client, _ := scriptedClient(t, step{200, opBody("FAILED", "boom")})
	res := client.Operations.Wait(context.Background(), "55", operations.WaitOptions{
		Status:   []types.OperationStatus{types.OperationStatusFailed, types.OperationStatusSuccessful},
		Interval: time.Millisecond,
	})
	require.NoError(t, res.Err)
	assert.Equal(t, types.OperationStatusFailed, res.Data.Status())
}

func TestWaitStatusAlreadyPassed(t *testing.T) {
	client, seen := scriptedClient(t, step{200, opBody("SUCCESSFUL", "")})
	res := client.Operations.Wait(context.Background(), "55", operations.WaitOptions{
		Status:   []types.OperationStatus{types.OperationStatusExecuting},
		Interval: time.Millisecond,
	})
	var we *operations.WaitError
	require.ErrorAs(t, res.Err, &we)
	assert.Equal(t, types.OperationStatusSuccessful, we.Status)
	assert.NotErrorIs(t, res.Err, operations.ErrFailed)
	assert.Len(t, seen(), 1)
}

func TestWaitRepeatsTemporaryErrors(t *testing.T) {
	client, seen := scriptedClient(t,
		step{200, opBody("EXECUTING", "")},
		step{503, `{"error":"general/internal","message":"down"}`},
		step{200, opBody("SUCCESSFUL", "")},
	)
	res := client.Operations.Wait(context.Background(), "55", fast)
	require.NoError(t, res.Err)
	assert.Equal(t, types.OperationStatusSuccessful, res.Data.Status())
	assert.Len(t, seen(), 3)
}

func TestWaitDeletedOperationEndsTheWait(t *testing.T) {
	client, seen := scriptedClient(t,
		step{200, opBody("EXECUTING", "")},
		step{404, `{"error":"general/notFound","message":"gone"}`},
	)
	res := client.Operations.Wait(context.Background(), "55", fast)
	require.Error(t, res.Err)
	assert.True(t, core.IsNotFound(res.Err))
	assert.Len(t, seen(), 2)
}

func TestWaitContextEndsFirst(t *testing.T) {
	client, _ := scriptedClient(t, step{200, opBody("EXECUTING", "")})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	res := client.Operations.Wait(ctx, "55", fast)
	require.Error(t, res.Err)
	assert.True(t, errors.Is(res.Err, context.DeadlineExceeded), "got %v", res.Err)
	assert.Equal(t, types.OperationStatusExecuting, res.Data.Status())
}

func TestWaitDeferredExecution(t *testing.T) {
	client, seen := scriptedClient(t,
		step{200, opBody("EXECUTING", "")},
		step{200, opBody("SUCCESSFUL", "")},
	)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	prepared := client.Operations.Wait(api.WithDeferredExecution(ctx, true), "55", fast)
	require.NoError(t, prepared.Err)
	assert.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Equal(t, "/devicecontrol/operations/55", prepared.Request.URL.Path)
	assert.Empty(t, seen(), "a deferred wait sends nothing")

	res := prepared.Execute(ctx)
	require.NoError(t, res.Err)
	assert.Equal(t, types.OperationStatusSuccessful, res.Data.Status())
	assert.Len(t, seen(), 2)
}

func TestWaitDryRunSendsOneGet(t *testing.T) {
	client, seen := scriptedClient(t, step{200, opBody("PENDING", "")})
	res := client.Operations.Wait(api.WithDryRun(context.Background(), true), "55", fast)
	require.NoError(t, res.Err)
	assert.True(t, res.DryRun)
	require.NotNil(t, res.Request)
	assert.Equal(t, "GET", res.Request.Method)
	assert.Equal(t, "/devicecontrol/operations/55", res.Request.URL.Path)
	assert.Empty(t, seen(), "a dry run does not send")
}
