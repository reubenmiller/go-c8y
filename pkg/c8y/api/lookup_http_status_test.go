package api_test

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A call which failed before it sent a request (a name which matches no device)
// has HTTPStatus 0, as the docs of Result.HTTPStatus and op.IgnoreStatusCodes
// say: IgnoreStatusCodes(404) does not clear it, IgnoreNotFound does.
func TestLookupFailureHasNoHTTPStatus(t *testing.T) {
	srv := fakeserver.New(t)
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: srv.URL(),
		Auth:    authentication.Basic("t12345", "admin", "admin-pass"),
		Retry:   &api.RetryOptions{Count: api.RetryNone},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	result := client.Alarms.List(t.Context(), alarms.ListOptions{Source: "name:no-such-device"})
	require.Error(t, result.Err)
	assert.True(t, api.IsNotFound(result.Err))
	assert.Zero(t, result.HTTPStatus, "no request was sent")

	assert.Error(t, op.IgnoreStatusCodes(result, 404).Err, "404 does not match a status of 0")
	assert.NoError(t, result.IgnoreNotFound().Err, "IgnoreNotFound clears a lookup failure")
}
