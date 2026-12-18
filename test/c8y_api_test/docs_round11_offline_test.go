package api_test

import (
	"context"
	"iter"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/microservice"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of this file run the examples that the docs of round 11 (PR 11b)
// state: the series name rule, the tenant of a single-tenant service, an
// Upsert with the same file, the last page of a list and the empty list of a
// missing id. They run offline only.

// Two fragments with a series of one name: GetValuesForSeriesByName takes the
// series name only, the first series of the answer wins, and the other one is
// read with GetSeries and GetValuesForSeries.
func TestDocs_SeriesNameRule(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := fidelityDevice(t, client, "two-fragments")
	storeMeasurement(t, srv, device, "c8y_Inlet", "T", 10, "C", at(11, 20))
	storeMeasurement(t, srv, device, "c8y_Outlet", "T", 20, "C", at(11, 20))

	res := client.Measurements.ListSeries(context.Background(), measurements.ListSeriesOptions{
		Source:   device,
		DateFrom: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		DateTo:   time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
		Series:   []string{"c8y_Inlet.T", "c8y_Outlet.T"},
	})
	require.NoError(t, res.Err)

	first := res.Data.GetValuesForSeriesByName("T")
	require.Len(t, first, 1)
	assert.Equal(t, 10.0, first[at(11, 20)].GetMax(), "the first series of the answer wins")

	assert.Empty(t, res.Data.GetValuesForSeriesByName("c8y_Outlet.T"), "the fragment.series form matches nothing")

	index := -1
	for i, s := range res.Data.GetSeries() {
		if s.Type == "c8y_Outlet" {
			index = i
		}
	}
	require.GreaterOrEqual(t, index, 0)
	outlet := res.Data.GetValuesForSeries(index)
	require.Len(t, outlet, 1)
	assert.Equal(t, 20.0, outlet[at(11, 20)].GetMax())
}

// A service with one tenant: with PER_TENANT isolation the tenant comes from
// C8Y_TENANT, and GetServiceUser("") returns the one service user after
// Bootstrap.
func TestDocs_SingleTenantServiceUser(t *testing.T) {
	testcore.SkipLive(t)
	_, srv := testcore.CreateTestClientWithFakeServer(t)
	t.Setenv("C8Y_BOOTSTRAP_TENANT", "management")
	t.Setenv("C8Y_BOOTSTRAP_USER", "admin")
	t.Setenv("C8Y_BOOTSTRAP_PASSWORD", "admin-pass")
	t.Setenv("C8Y_MICROSERVICE_ISOLATION", "PER_TENANT")
	t.Setenv("C8Y_TENANT", "t100")
	t.Setenv("C8Y_USER", "service_docs")
	t.Setenv("C8Y_PASSWORD", "secret")

	m, err := microservice.New(microservice.Options{Host: srv.URL()})
	require.NoError(t, err)
	require.NoError(t, m.Bootstrap(context.Background()))

	user, ok := m.GetServiceUser("")
	require.True(t, ok)
	assert.Equal(t, "t100", user.Tenant)
	assert.Equal(t, "service_docs", user.Username)
}

// An Upsert with the same File path twice uploads a new binary and updates the
// version each time, and one binary of the version is left.
func TestDocs_UpsertWithTheSameFile(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	fw := client.Repository.Firmware.Items.Create(ctx, firmwareitems.CreateOptions{Name: "docs-fw"})
	require.NoError(t, fw.Err)
	path := filepath.Join(t.TempDir(), "firmware.bin")
	require.NoError(t, os.WriteFile(path, []byte("same bytes"), 0o600))
	file := firmwareversions.UploadFileOptions{Name: "firmware.bin", ContentType: "application/octet-stream", FilePath: path}
	opt := firmwareversions.CreateVersionOptions{FirmwareID: fw.Data.ID(), Version: "1.0.0", File: file}
	ref := firmwareversions.ByVersion("1.0.0", fw.Data.ID())

	first := client.Repository.Firmware.Versions.Upsert(ctx, ref, opt)
	require.NoError(t, first.Err)
	assert.False(t, first.Meta["found"].(bool))
	second := client.Repository.Firmware.Versions.Upsert(ctx, ref, opt)
	require.NoError(t, second.Err)
	assert.True(t, second.Meta["found"].(bool))
	assert.NotEqual(t, first.Data.URL(), second.Data.URL(), "the file is uploaded as a new binary, not skipped")

	n := 0
	for _, err := range client.Binaries.ListAll(ctx, binaries.ListOptions{}).Items() {
		require.NoError(t, err)
		n++
	}
	assert.Equal(t, 1, n, "the old binary is deleted")
}

// The last page: with exactly 4 alarms and page size 2, page 2 has a next link,
// page 3 is empty, and ListAll yields 4 alarms.
func TestDocs_FullLastPage(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	device := fidelityDevice(t, client, "paged")
	for i := 0; i < 4; i++ {
		res := client.Alarms.Create(ctx, alarms.CreateOptions{Source: managedobjects.ByID(device), Type: "docs_Alarm" + string(rune('A'+i)), Text: "alarm", Severity: "MAJOR"})
		require.NoError(t, res.Err)
	}

	page := func(n int) int {
		res := client.Alarms.List(ctx, alarms.ListOptions{Source: device, PaginationOptions: pagination.PaginationOptions{PageSize: 2, CurrentPage: n}})
		require.NoError(t, res.Err)
		if n == 2 {
			assert.True(t, res.Meta.HasNextPage(), "the next link is also sent with the last page")
		}
		items := 0
		for _, err := range res.Items() {
			require.NoError(t, err)
			items++
		}
		return items
	}
	assert.Equal(t, 2, page(1))
	assert.Equal(t, 2, page(2))
	assert.Equal(t, 0, page(3))

	all := 0
	for _, err := range client.Alarms.ListAll(ctx, alarms.ListOptions{Source: device, PaginationOptions: pagination.PaginationOptions{PageSize: 2}}).Items() {
		require.NoError(t, err)
		all++
	}
	assert.Equal(t, 4, all)
}

// A source or device id which does not exist gives an empty list, not an error.
func TestDocs_MissingIDGivesAnEmptyList(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()

	al := client.Alarms.List(ctx, alarms.ListOptions{Source: "999999"})
	require.NoError(t, al.Err)
	assert.Zero(t, countItems(t, al.Items()))
	assert.Zero(t, countItems(t, client.Alarms.ListAll(ctx, alarms.ListOptions{Source: "999999"}).Items()))

	ops := client.Operations.List(ctx, operations.ListOptions{DeviceID: "999999"})
	require.NoError(t, ops.Err)
	assert.Zero(t, countItems(t, ops.Items()))
	assert.Zero(t, countItems(t, client.Operations.ListAll(ctx, operations.ListOptions{DeviceID: "999999"}).Items()))

	// a reference which matches nothing is an error of the lookup
	byName := client.Alarms.List(ctx, alarms.ListOptions{Source: "name:no-such-device"})
	assert.Error(t, byName.Err)

	children := client.ManagedObjects.ChildAssets.List(ctx, "999999", childassets.ListOptions{})
	t.Logf("child assets of a missing parent: err=%v status=%d", children.Err, children.HTTPStatus)
}

func countItems[T any](t *testing.T, seq iter.Seq2[T, error]) int {
	t.Helper()
	n := 0
	for _, err := range seq {
		require.NoError(t, err)
		n++
	}
	return n
}
