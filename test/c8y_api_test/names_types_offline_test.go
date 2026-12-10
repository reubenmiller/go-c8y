package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/inventoryroles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/rolegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Part 8g of the change names-types-and-docs.

// The user, group and role packages have distinct names, so one file imports
// all of them without an alias (this file does), and the Client fields have the
// types of the moved packages.
func TestPackageNames_UsersRolesAndGroupsDoNotCollide(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)

	assert.IsType(t, (*users.Service)(nil), client.Users)
	assert.IsType(t, (*usergroups.Service)(nil), client.UserGroups)
	assert.IsType(t, (*roleusers.Service)(nil), client.UserRoles.Users)
	assert.IsType(t, (*rolegroups.Service)(nil), client.UserRoles.Groups)
	assert.IsType(t, (*groupusers.Service)(nil), client.UserGroups.Users)
	assert.IsType(t, (*inventoryroles.Service)(nil), client.UserRoles.Inventory)
}

func measurementItems(source string) []measurements.CreateOptions {
	at := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	var items []measurements.CreateOptions
	for i, v := range []float64{1.5, 2.5} {
		items = append(items, measurements.CreateOptions{
			Source: source,
			Type:   "c8y_Temperature",
			Time:   at.Add(time.Duration(i) * time.Second),
			Fragments: []model.Fragment{
				model.MeasurementValue("c8y_Temperature", "T", v, "C"),
			},
		})
	}
	return items
}

func TestCreateMany_ItemsSendTheBodyOfBody(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	id := fidelityDevice(t, client, "items-dev")

	dryCtx, requests := reportDryRun(t, true)
	res := client.Measurements.CreateMany(dryCtx, measurements.CreateManyOptions{Items: measurementItems(id)})
	require.NoError(t, res.Err)

	res = client.Measurements.CreateMany(dryCtx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []any{
		map[string]any{"source": map[string]any{"id": id}, "type": "c8y_Temperature", "time": "2024-01-02T03:04:05Z", "c8y_Temperature": map[string]any{"T": map[string]any{"value": 1.5, "unit": "C"}}},
		map[string]any{"source": map[string]any{"id": id}, "type": "c8y_Temperature", "time": "2024-01-02T03:04:06Z", "c8y_Temperature": map[string]any{"T": map[string]any{"value": 2.5, "unit": "C"}}},
	}}})
	require.NoError(t, res.Err)

	got := requests()
	require.Len(t, got, 2)
	assert.Equal(t, http.MethodPost, got[0].Method)
	assert.Equal(t, got[1].Body, got[0].Body, "Items and Body send the same body")
	assert.JSONEq(t, got[1].Body, got[0].Body)
	var sent struct {
		Measurements []json.RawMessage `json:"measurements"`
	}
	require.NoError(t, json.Unmarshal([]byte(got[0].Body), &sent))
	assert.Len(t, sent.Measurements, 2)
}

func TestCreateMany_ItemsResolveEachSourceOnce(t *testing.T) {
	testcore.SkipLive(t)
	client, fake := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	id := fidelityDevice(t, client, "items-resolve")

	res := client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Items: measurementItems("name:items-resolve")})
	require.NoError(t, res.Err)
	assert.EqualValues(t, 2, res.Data.Length())

	lookups := 0
	for _, r := range fake.Requests() {
		if r.Method == http.MethodGet && r.Path == "/inventory/managedObjects" {
			lookups++
		}
	}
	assert.Equal(t, 1, lookups, "the name is resolved once for both items")

	written, err := client.Measurements.List(ctx, measurements.ListOptions{Source: id}).Collect()
	require.NoError(t, err)
	assert.Len(t, written, 2)
}

func TestCreateMany_ItemsAndBodyFailBeforeTheRequest(t *testing.T) {
	testcore.SkipLive(t)
	client, fake := testcore.CreateTestClientWithFakeServer(t)
	before := len(fake.Requests())

	res := client.Measurements.CreateMany(context.Background(), measurements.CreateManyOptions{
		Items: measurementItems("1"),
		Body:  map[string]any{"measurements": []any{}},
	})
	require.Error(t, res.Err)
	assert.Contains(t, res.Err.Error(), "Items")
	assert.Contains(t, res.Err.Error(), "Body")
	assert.Equal(t, before, len(fake.Requests()), "no request is sent")
}

func TestCreateMany_ItemWithoutTypeIsABatchError(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	id := fidelityDevice(t, client, "items-notype")

	items := measurementItems(id)
	items[1].Type = ""
	res := client.Measurements.CreateMany(context.Background(), measurements.CreateManyOptions{Items: items})
	require.Error(t, res.Err)
	var batch *core.BatchError
	require.True(t, errors.As(res.Err, &batch), "got %T: %v", res.Err, res.Err)
	assert.Equal(t, 1, batch.Index)
	assert.Equal(t, core.BatchAppliedNone, batch.Applied)
}

func TestByName_TwoDevicesResolveToTheFirst(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	first := fidelityDevice(t, client, "dev01")
	_ = fidelityDevice(t, client, "dev01")

	// the default mode fails (round 9, 9d); the first match is asked for
	strict := client.ManagedObjects.Get(ctx, managedobjects.ByName("dev01"), managedobjects.GetOptions{})
	require.Error(t, strict.Err)
	assert.True(t, api.IsAmbiguous(strict.Err))

	got := client.ManagedObjects.Get(api.WithNameLookup(ctx, api.NameLookupFirstMatch), managedobjects.ByName("dev01"), managedobjects.GetOptions{})
	require.NoError(t, got.Err)
	assert.False(t, api.IsAmbiguous(got.Err))
	assert.Equal(t, first, got.Data.ID(), "the first match the platform lists")
}

// An item whose Body is raw JSON ([]byte or string) and which sets no typed
// field is sent as that JSON, not as an encoded byte slice or a JSON string.
func TestCreateMany_ItemWithOnlyARawBody(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	raw := `{"source":{"id":"1"},"type":"c8y_Temperature","time":"2024-01-02T03:04:05Z","c8y_Temperature":{"T":{"value":1.5,"unit":"C"}}}`

	dryCtx, requests := reportDryRun(t, true)
	for _, body := range []any{[]byte(raw), raw, json.RawMessage(raw)} {
		res := client.Measurements.CreateMany(dryCtx, measurements.CreateManyOptions{Items: []measurements.CreateOptions{{Body: body}}})
		require.NoError(t, res.Err, "%T", body)
	}

	got := requests()
	require.Len(t, got, 3)
	for i, r := range got {
		assert.JSONEq(t, `{"measurements":[`+raw+`]}`, r.Body, "request %d", i)
	}
}
