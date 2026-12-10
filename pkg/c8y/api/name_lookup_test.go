package api_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nameLookupClient(t *testing.T, srv *fakeserver.FakeServer, mode api.NameLookup) *api.Client {
	t.Helper()
	client, err := api.NewClient(api.ClientOptions{
		BaseURL:    srv.URL(),
		Auth:       authentication.Basic("t12345", "admin", "admin-pass"),
		Retry:      &api.RetryOptions{Count: api.RetryNone},
		NameLookup: mode,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// lookupPageSizes returns the pageSize of the inventory list requests the fake
// server captured.
func lookupPageSizes(srv *fakeserver.FakeServer) []string {
	var sizes []string
	for _, r := range srv.Requests() {
		if r.Method != "GET" || r.Path != "/inventory/managedObjects" {
			continue
		}
		q, _ := url.ParseQuery(r.RawQuery)
		sizes = append(sizes, q.Get("pageSize"))
	}
	return sizes
}

func createDup(t *testing.T, ctx context.Context, client *api.Client, name string, n int) []string {
	t.Helper()
	var ids []string
	for range n {
		r := client.Devices.Create(ctx, devices.CreateOptions{Name: name})
		require.NoError(t, r.Err)
		ids = append(ids, r.Data.ID())
	}
	return ids
}

func TestStrictNameLookup_Device(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupStrict)
	ctx := t.Context()
	ids := createDup(t, ctx, client, "dev01", 2)
	srv.ResetRequests()

	_, err := client.ManagedObjects.ResolveID(ctx, managedobjects.ByName("dev01"), nil)
	require.Error(t, err)
	assert.True(t, api.IsAmbiguous(err))
	assert.True(t, api.IsLookupError(err))
	var amb *core.AmbiguousError
	require.True(t, errors.As(err, &amb))
	assert.Equal(t, ids, amb.Matches)
	assert.Equal(t, []string{"2"}, lookupPageSizes(srv))

	// The other lookup paths.
	got := client.Devices.Get(ctx, "name:dev01", devices.GetOptions{})
	assert.True(t, api.IsAmbiguous(got.Err))
	_, err = client.ManagedObjects.ResolveID(ctx, managedobjects.ByQuery("name eq 'dev01'"), nil)
	assert.True(t, api.IsAmbiguous(err))
	list := client.Alarms.List(ctx, alarms.ListOptions{Source: "name:dev01"})
	assert.True(t, api.IsAmbiguous(list.Err))
}

func TestStrictNameLookup_OneMatch(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupStrict)
	ctx := t.Context()
	ids := createDup(t, ctx, client, "dev02", 1)
	srv.ResetRequests()

	id, err := client.ManagedObjects.ResolveID(ctx, managedobjects.ByName("dev02"), nil)
	require.NoError(t, err)
	assert.Equal(t, ids[0], id)
	assert.Equal(t, []string{"2"}, lookupPageSizes(srv), "one request")
}

func TestNameLookupFirstMatch(t *testing.T) {
	srv := fakeserver.New(t)
	strict := nameLookupClient(t, srv, api.NameLookupStrict)
	ctx := t.Context()
	ids := createDup(t, ctx, strict, "dev01", 2)

	t.Run("client option", func(t *testing.T) {
		client := nameLookupClient(t, srv, api.NameLookupFirstMatch)
		srv.ResetRequests()
		id, err := client.ManagedObjects.ResolveID(ctx, managedobjects.ByName("dev01"), nil)
		require.NoError(t, err)
		assert.Equal(t, ids[0], id)
		assert.Equal(t, []string{"1"}, lookupPageSizes(srv))

		got := client.Devices.Get(ctx, "name:dev01", devices.GetOptions{})
		require.NoError(t, got.Err)
		assert.Equal(t, ids[0], got.Data.ID())
	})

	t.Run("call option", func(t *testing.T) {
		srv.ResetRequests()
		id, err := strict.ManagedObjects.ResolveID(api.WithNameLookup(ctx, api.NameLookupFirstMatch), managedobjects.ByName("dev01"), nil)
		require.NoError(t, err)
		assert.Equal(t, ids[0], id)
		assert.Equal(t, []string{"1"}, lookupPageSizes(srv))
	})

	t.Run("call wins over client", func(t *testing.T) {
		client := nameLookupClient(t, srv, api.NameLookupFirstMatch)
		_, err := client.ManagedObjects.ResolveID(api.WithNameLookup(ctx, api.NameLookupStrict), managedobjects.ByName("dev01"), nil)
		assert.True(t, api.IsAmbiguous(err))
	})
}

func TestStrictNameLookup_GetOrCreate(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupStrict)
	ctx := t.Context()
	createDup(t, ctx, client, "dev01", 2)
	srv.ResetRequests()

	r := client.Devices.GetOrCreate(ctx, "name:dev01", devices.CreateOptions{Name: "dev01"})
	require.Error(t, r.Err)
	assert.True(t, api.IsAmbiguous(r.Err))
	_, found := r.Meta["found"]
	assert.False(t, found, "found is not set")
	for _, req := range srv.Requests() {
		assert.NotEqual(t, "POST", req.Method, "nothing is created")
	}

	r = client.Devices.GetOrCreate(api.WithNameLookup(ctx, api.NameLookupFirstMatch), "name:dev01", devices.CreateOptions{Name: "dev01"})
	require.NoError(t, r.Err)
	assert.Equal(t, true, r.Meta["found"])
}

func TestStrictNameLookup_Families(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupStrict)
	first := nameLookupClient(t, srv, api.NameLookupFirstMatch)
	ctx := t.Context()

	for range 2 {
		require.NoError(t, client.DeviceGroups.Create(ctx, devicesCreate("g")).Err)
		require.NoError(t, client.Agents.Create(ctx, devicesCreate("a")).Err)
		require.NoError(t, client.Repository.Software.Items.Create(ctx, softwareitems.CreateOptions{Body: map[string]any{"name": "s", "type": "c8y_Software"}}).Err)
	}

	assert.True(t, api.IsAmbiguous(client.DeviceGroups.Get(ctx, "name:g", devicesGetOptions()).Err))
	assert.True(t, api.IsAmbiguous(client.Agents.Get(ctx, "name:a", devicesGetOptions()).Err))
	assert.True(t, api.IsAmbiguous(client.Repository.Software.Items.Get(ctx, "name:s", softwareitems.GetOptions{}).Err))

	require.NoError(t, first.DeviceGroups.Get(ctx, "name:g", devicesGetOptions()).Err)
	require.NoError(t, first.Agents.Get(ctx, "name:a", devicesGetOptions()).Err)
	require.NoError(t, first.Repository.Software.Items.Get(ctx, "name:s", softwareitems.GetOptions{}).Err)
}

func TestStrictNameLookup_DryRun(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupStrict)
	ctx := t.Context()
	createDup(t, ctx, client, "dev01", 2)

	got := client.Devices.Get(api.WithDryRun(ctx, true), "name:dev01", devices.GetOptions{})
	assert.True(t, api.IsAmbiguous(got.Err), "a dry run reads references for real")
}

func devicesCreate(name string) devices.CreateOptions {
	return devices.CreateOptions{Name: name}
}

func devicesGetOptions() devices.GetOptions { return devices.GetOptions{} }

// TestStrictNameLookup_MockResponses checks that canned mock data, which lists
// the same two objects for any name, does not make a lookup ambiguous: with
// api.WithMockResponses a lookup takes the first canned item and asks for one.
func TestStrictNameLookup_MockResponses(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupStrict)
	ctx := api.WithMockResponses(t.Context(), true)

	id, err := client.ManagedObjects.ResolveID(ctx, managedobjects.ByName("dev01"), nil)
	require.NoError(t, err)
	assert.NotEmpty(t, id)

	got := client.DeviceGroups.Get(ctx, "name:g", devicesGetOptions())
	require.NoError(t, got.Err)
	assert.Empty(t, srv.Requests(), "mock responses send nothing")
}
