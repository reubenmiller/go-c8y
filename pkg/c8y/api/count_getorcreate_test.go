package api_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartgroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCountRequests(t *testing.T) {
	client, stop := examplesetup.New()
	defer stop()
	ctx := api.WithDryRun(context.Background(), true)

	tests := []struct {
		name string
		res  op.Result[int64]
		want string
	}{
		{"events", client.Events.Count(ctx, events.CountOptions{Source: "12", Type: "c8y_Test"}),
			"/event/events?pageSize=1&source=12&type=c8y_Test&withTotalPages=true"},
		{"events ignore paging", client.Events.Count(ctx, events.CountOptions{Source: "12", PaginationOptions: pageOpts(50, 3)}),
			"/event/events?pageSize=1&source=12&withTotalPages=true"},
		{"measurements without revert", client.Measurements.Count(ctx, measurements.CountOptions{Source: "12"}),
			"/measurement/measurements?pageSize=1&source=12&withTotalPages=true"},
		{"operations", client.Operations.Count(ctx, operations.CountOptions{DeviceID: "12", Status: "PENDING"}),
			"/devicecontrol/operations?deviceId=12&pageSize=1&status=PENDING&withTotalPages=true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, tt.res.Err)
			assert.True(t, tt.res.DryRun)
			require.NotNil(t, tt.res.Request)
			assert.Equal(t, "GET", tt.res.Request.Method)
			assert.Equal(t, tt.want, tt.res.Request.URL.RequestURI())
		})
	}
}

func countClient(t *testing.T, body string) *api.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: srv.URL,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Retry:   &api.RetryOptions{Count: api.RetryNone},
		Auth: authentication.AuthOptions{
			Tenant: "t1", Username: "u", Password: "p",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	return client
}

func TestCountReadsTotalPages(t *testing.T) {
	client := countClient(t, `{"events":[{"id":"1"}],"statistics":{"currentPage":1,"pageSize":1,"totalPages":42}}`)
	res := client.Events.Count(context.Background(), events.CountOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, int64(42), res.Data)
}

func TestCountWithoutStatistics(t *testing.T) {
	client := countClient(t, `{"operations":[]}`)
	res := client.Operations.Count(context.Background(), operations.CountOptions{})
	require.Error(t, res.Err)
	assert.ErrorIs(t, res.Err, core.ErrNoTotal)
	assert.Zero(t, res.Data)
}

func TestCountOfNoItemsIsZero(t *testing.T) {
	client := countClient(t, `{"measurements":[],"statistics":{"currentPage":1,"pageSize":1,"totalPages":0}}`)
	res := client.Measurements.Count(context.Background(), measurements.CountOptions{})
	require.NoError(t, res.Err)
	assert.Zero(t, res.Data)
}

func TestGetOrCreateFamily(t *testing.T) {
	tests := []struct {
		name     string
		ref      func(string) string
		call     func(c *api.Client, ctx context.Context, ref, name string) (id string, found any, status op.Status, err error)
		fragment string
		typ      string
	}{
		{"agents", agents.ByName, func(c *api.Client, ctx context.Context, ref, name string) (string, any, op.Status, error) {
			r := c.Agents.GetOrCreate(ctx, ref, agents.CreateOptions{Name: name})
			return r.Data.ID(), r.Meta["found"], r.Status, r.Err
		}, "com_cumulocity_model_Agent", ""},
		{"devicegroups", devicegroups.ByName, func(c *api.Client, ctx context.Context, ref, name string) (string, any, op.Status, error) {
			r := c.DeviceGroups.GetOrCreate(ctx, ref, devicegroups.CreateOptions{Name: name})
			return r.Data.ID(), r.Meta["found"], r.Status, r.Err
		}, "c8y_IsDeviceGroup", "c8y_DeviceGroup"},
		{"deviceprofiles", deviceprofiles.ByName, func(c *api.Client, ctx context.Context, ref, name string) (string, any, op.Status, error) {
			r := c.DeviceProfiles.GetOrCreate(ctx, ref, deviceprofiles.CreateOptions{Name: name})
			return r.Data.ID(), r.Meta["found"], r.Status, r.Err
		}, "c8y_DeviceProfile", deviceprofiles.TypeProfile},
		{"smartgroups", smartgroups.ByName, func(c *api.Client, ctx context.Context, ref, name string) (string, any, op.Status, error) {
			r := c.SmartGroups.GetOrCreate(ctx, ref, smartgroups.CreateOptions{Name: name})
			return r.Data.ID(), r.Meta["found"], r.Status, r.Err
		}, "c8y_IsDynamicGroup", smartgroups.TypeDynamicGroup},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, stop := examplesetup.New()
			defer stop()
			ctx := context.Background()

			// A device with the same name must not be returned.
			device := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "Plant A", Fragments: nil, Body: map[string]any{"c8y_IsDevice": map[string]any{}}})
			require.NoError(t, device.Err)

			id, found, status, err := tt.call(client, ctx, tt.ref("Plant A"), "Plant A")
			require.NoError(t, err)
			assert.NotEqual(t, device.Data.ID(), id, "the device is not returned")
			assert.Equal(t, false, found)
			assert.Equal(t, op.StatusCreated, status)

			created := client.ManagedObjects.Get(ctx, id, managedobjects.GetOptions{})
			require.NoError(t, created.Err)
			assert.True(t, created.Data.Get(tt.fragment).Exists(), "fragment %s: %s", tt.fragment, created.Data.String())
			if tt.typ != "" {
				assert.Equal(t, tt.typ, created.Data.Type())
			}

			again, found, status, err := tt.call(client, ctx, tt.ref("Plant A"), "Plant A")
			require.NoError(t, err)
			assert.Equal(t, id, again)
			assert.Equal(t, true, found)
			assert.Equal(t, op.StatusOK, status)
		})
	}
}

func TestGetOrCreateExternalIDOnAgents(t *testing.T) {
	client, stop := examplesetup.New()
	defer stop()
	ctx := context.Background()
	ref := "ext:c8y_Serial:A1"

	first := client.Agents.GetOrCreate(ctx, ref, agents.CreateOptions{Name: "A1"})
	require.NoError(t, first.Err)
	assert.Equal(t, op.StatusCreated, first.Status)
	id := first.Data.ID()
	require.NotEmpty(t, id)

	created := client.ManagedObjects.Get(ctx, id, managedobjects.GetOptions{})
	require.NoError(t, created.Err)
	assert.True(t, created.Data.Get(agents.FragmentIsDevice).Exists(), created.Data.String())
	assert.True(t, created.Data.Get(agents.FragmentIsAgent).Exists(), created.Data.String())

	bound := client.Identity.Get(ctx, "c8y_Serial", "A1", identity.GetOptions{})
	require.NoError(t, bound.Err)
	assert.Equal(t, id, bound.Data.ManagedObjectID())

	second := client.Agents.GetOrCreate(ctx, ref, agents.CreateOptions{Name: "A1"})
	require.NoError(t, second.Err)
	assert.Equal(t, id, second.Data.ID())
	assert.Equal(t, true, second.Meta["found"])
}

func TestGetOrCreateExternalIDFailsBeforeARequestOnOtherFamilies(t *testing.T) {
	client, stop := examplesetup.New()
	defer stop()
	res := client.DeviceGroups.GetOrCreate(context.Background(), "ext:c8y_Serial:G1", devicegroups.CreateOptions{})
	require.Error(t, res.Err)
	assert.False(t, core.IsNotFound(res.Err))
	assert.Contains(t, res.Err.Error(), "unknown device group resolver scheme")
}

func pageOpts(size, page int) pagination.PaginationOptions {
	return pagination.PaginationOptions{PageSize: size, CurrentPage: page}
}
