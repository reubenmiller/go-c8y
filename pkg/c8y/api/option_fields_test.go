package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testclient"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/bulkoperations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requestSeen is the method, path, query and body of the last request.
type requestSeen struct {
	method, path string
	query        url.Values
	body         string
}

func optionFieldsClient(t *testing.T) (*api.Client, func() requestSeen) {
	t.Helper()
	var last requestSeen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		last = requestSeen{method: r.Method, path: r.URL.Path, query: r.URL.Query(), body: string(raw)}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1","operations":[],"loginOptions":[],"statistics":{"currentPage":1,"pageSize":5}}`))
	}))
	t.Cleanup(srv.Close)
	return testclient.Must(api.ClientOptions{BaseURL: srv.URL}), func() requestSeen { return last }
}

// TestDeleteForceCascadeNilKeepsTheDefault checks the forceCascade parameter of
// the repository deletes: nil keeps the default of each service (false, and true
// for software items), and a value is sent as it is.
func TestDeleteForceCascadeNilKeepsTheDefault(t *testing.T) {
	client, last := optionFieldsClient(t)
	ctx := context.Background()
	yes, no := true, false

	deletes := map[string]func(force *bool) error{
		"configuration": func(force *bool) error {
			return client.Repository.Configuration.Delete(ctx, "1", configuration.DeleteOptions{ForceCascade: force}).Err
		},
		"firmware item": func(force *bool) error {
			return client.Repository.Firmware.Items.Delete(ctx, "1", firmwareitems.DeleteOptions{ForceCascade: force}).Err
		},
		"firmware version": func(force *bool) error {
			return client.Repository.Firmware.Versions.Delete(ctx, "1", firmwareversions.DeleteOptions{ForceCascade: force}).Err
		},
		"firmware patch": func(force *bool) error {
			return client.Repository.Firmware.Patches.Delete(ctx, "1", firmwarepatches.DeleteOptions{ForceCascade: force}).Err
		},
		"software item": func(force *bool) error {
			return client.Repository.Software.Items.Delete(ctx, "1", softwareitems.DeleteOptions{ForceCascade: force}).Err
		},
		"software version": func(force *bool) error {
			return client.Repository.Software.Versions.Delete(ctx, "1", softwareversions.DeleteOptions{ForceCascade: force}).Err
		},
	}
	zero := map[string]string{"software item": "true"}

	for name, del := range deletes {
		t.Run(name, func(t *testing.T) {
			want := "false"
			if v, ok := zero[name]; ok {
				want = v
			}
			require.NoError(t, del(nil))
			assert.Equal(t, http.MethodDelete, last().method)
			assert.Equal(t, []string{want}, last().query["forceCascade"], "a nil ForceCascade keeps the default")

			require.NoError(t, del(&yes))
			assert.Equal(t, []string{"true"}, last().query["forceCascade"])

			require.NoError(t, del(&no))
			assert.Equal(t, []string{"false"}, last().query["forceCascade"])
		})
	}
}

// TestTypedStatusFields checks that the status fields which have a typed enum
// send the same values as the string fields did.
func TestTypedStatusFields(t *testing.T) {
	client, last := optionFieldsClient(t)
	ctx := context.Background()

	require.NoError(t, client.BulkOperations.ListOperations(ctx, bulkoperations.ListOperationsOptions{
		BulkOperationID: "7",
		Status:          types.OperationStatusFailed,
	}).Err)
	assert.Equal(t, []string{"FAILED"}, last().query["status"])

	require.NoError(t, client.Devices.Registration.Update(ctx, "dev01", registration.UpdateOptions{
		Status: types.DeviceRequestStatusPendingAccepted,
	}).Err)
	assert.Equal(t, http.MethodPut, last().method)
	assert.JSONEq(t, `{"status":"ACCEPTED"}`, last().body)
}

// TestTenantOptionFieldIsSentAsTheQueryParameter checks the generated Tenant
// field of the login options, which is the tenantId query parameter.
func TestTenantOptionFieldIsSentAsTheQueryParameter(t *testing.T) {
	client, last := optionFieldsClient(t)
	require.NoError(t, client.LoginOptions.List(context.Background(), loginoptions.ListOptions{Tenant: "t100"}).Err)
	assert.Equal(t, []string{"t100"}, last().query["tenantId"])
	assert.NotContains(t, last().query, "tenant")
}
