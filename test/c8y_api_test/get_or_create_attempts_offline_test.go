package api_test

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A get-or-create reports the Attempts of its last request (spec: "A composite
// call reports the attempts of its last request").

// failOnce answers the first GET of a managed object read with 503, then passes
// the requests on.
type failOnce struct {
	next   http.RoundTripper
	prefix string
	failed atomic.Bool
}

func (f *failOnce) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet && strings.Contains(r.URL.Path, f.prefix) && f.failed.CompareAndSwap(false, true) {
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Status:     "503 Service Unavailable",
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       http.NoBody,
			Request:    r,
		}, nil
	}
	return f.next.RoundTrip(r)
}

func TestGetOrCreate_AttemptsOfTheCreate(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)

	res := client.Devices.GetOrCreate(context.Background(), "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "SN-1"})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.Equal(t, 1, res.Attempts)

	// found: the read of the object
	res = client.Devices.GetOrCreate(context.Background(), "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "SN-1"})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusOK, res.Status)
	assert.Equal(t, 1, res.Attempts)
}

func TestGetOrCreate_AttemptsOfTheReadAfterARetry(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	created := client.Devices.GetOrCreate(context.Background(), "ext:c8y_Serial:SN-2", devices.CreateOptions{Name: "SN-2"})
	require.NoError(t, created.Err)

	// a client whose transport answers the first read of the object with 503
	flaky, err := api.NewClientFromEnvironment(api.ClientOptions{
		Transport: &failOnce{next: http.DefaultTransport, prefix: "/inventory/managedObjects/" + created.Data.ID()},
		Retry:     &api.RetryOptions{Count: 2, WaitMin: 10 * time.Millisecond, WaitMax: 20 * time.Millisecond},
	})
	require.NoError(t, err)

	res := flaky.Devices.GetOrCreate(context.Background(), "ext:c8y_Serial:SN-2", devices.CreateOptions{Name: "SN-2"})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusOK, res.Status)
	assert.Equal(t, 2, res.Attempts, "the read was sent twice")
	assert.Equal(t, created.Data.ID(), res.Data.ID())
}

func TestGetOrCreate_DryRunCreateKeepsZeroAttempts(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)

	res := client.Devices.GetOrCreate(api.WithDryRun(context.Background(), true), "ext:c8y_Serial:SN-3", devices.CreateOptions{Name: "SN-3"})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusSkipped, res.Status)
	assert.True(t, res.DryRun)
	assert.Equal(t, 0, res.Attempts)
}

// The other get-or-create paths keep the attempts of their create and read.
func TestGetOrCreate_FamilyAndRepositoryKeepAttempts(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()

	group := client.DeviceGroups.GetOrCreate(ctx, devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})
	require.NoError(t, group.Err)
	assert.Equal(t, 1, group.Attempts, "created")
	group = client.DeviceGroups.GetOrCreate(ctx, devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})
	require.NoError(t, group.Err)
	assert.Equal(t, 1, group.Attempts, "found")

	device := client.Devices.GetOrCreate(ctx, "name:named-dev", devices.CreateOptions{Name: "named-dev"})
	require.NoError(t, device.Err)
	assert.Equal(t, 1, device.Attempts, "created by name")
	device = client.Devices.GetOrCreate(ctx, "name:named-dev", devices.CreateOptions{Name: "named-dev"})
	require.NoError(t, device.Err)
	assert.Equal(t, 1, device.Attempts, "found by name")

	body := map[string]any{"type": "c8y_Software", "name": "tedge", "softwareType": "apt"}
	item := client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByName("tedge", "apt"), softwareitems.CreateOptions{Body: body})
	require.NoError(t, item.Err)
	assert.Equal(t, 1, item.Attempts, "created")
	item = client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByName("tedge", "apt"), softwareitems.CreateOptions{Body: body})
	require.NoError(t, item.Err)
	assert.Equal(t, 1, item.Attempts, "found")
}
