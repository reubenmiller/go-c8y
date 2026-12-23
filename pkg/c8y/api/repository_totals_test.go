package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The lists of the repository send every paging option, also the ones which ask
// for the totals.
func TestRepositoryListsSendTheTotals(t *testing.T) {
	var query url.Values
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"managedObjects":[],"statistics":{"totalElements":0,"totalPages":0}}`))
	}))
	defer ts.Close()
	client, err := api.NewClient(api.ClientOptions{BaseURL: ts.URL, Auth: authentication.Basic("t1", "u", "p")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	paging := pagination.PaginationOptions{PageSize: 3, CurrentPage: 2, WithTotalElements: true, WithTotalPages: true}

	for name, list := range map[string]func() error{
		"software": func() error {
			return client.Repository.Software.Items.List(ctx, softwareitems.ListOptions{PaginationOptions: paging}).Err
		},
		"software versions": func() error {
			return client.Repository.Software.Versions.List(ctx, softwareversions.ListOptions{SoftwareID: "1", PaginationOptions: paging}).Err
		},
		"firmware": func() error {
			return client.Repository.Firmware.Items.List(ctx, firmwareitems.ListOptions{PaginationOptions: paging}).Err
		},
		"firmware versions": func() error {
			return client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: "1", PaginationOptions: paging}).Err
		},
		"firmware patches": func() error {
			return client.Repository.Firmware.Patches.List(ctx, firmwarepatches.ListOptions{FirmwareID: "1", PaginationOptions: paging}).Err
		},
	} {
		t.Run(name, func(t *testing.T) {
			query = nil
			require.NoError(t, list())
			assert.Equal(t, "true", query.Get("withTotalElements"))
			assert.Equal(t, "true", query.Get("withTotalPages"))
			assert.Equal(t, "3", query.Get("pageSize"))
			assert.Equal(t, "2", query.Get("currentPage"))
		})
	}
}
