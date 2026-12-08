package api

// The requests of the request methods of round 3, part b, of the change
// one-crud-shape (features, inventory, login options, measurements,
// microservices, notification 2 and the software and firmware repository) are
// the same before and after the step: the same method, path, query, content
// type, accept header and body bytes. The identity of a resource (and the name
// and the key of a microservice) is a positional parameter, the body and the
// other parameters (the active flag of a feature, the items of a bulk request,
// the child IDs) are fields of the options.

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features/tenantoverrides"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childdevices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices/currentmicroservice"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices/loggers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
)

func round3bCases(t *testing.T) []restCase {
	t.Helper()
	ctx := context.Background()
	raw := json.RawMessage(`{"zeta":1,"name":"n","b":[2,1],"a":1.50}`)
	m := map[string]any{"name": "n", "x": 1}
	t.Chdir(t.TempDir())
	manifest := "cumulocity.json"
	require.NoError(t, os.WriteFile(manifest, []byte(`{"name":"my-ms","version":"1.0.0","requiredRoles":["ROLE_A"],"roles":["ROLE_B"]}`), 0o600))
	items := func(n int) iter.Seq2[any, error] {
		return func(yield func(any, error) bool) {
			for i := 0; i < n; i++ {
				if !yield(map[string]any{"id": fmt.Sprint(i), "name": "n"}, nil) {
					return
				}
			}
		}
	}
	drain := func(it *pagination.Iterator[jsonmodels.ManagedObject]) error {
		for _, err := range it.Items() {
			if err != nil {
				return err
			}
		}
		return nil
	}
	return []restCase{
		{"features.Enable", func(c *Client) error { return c.Features.Enable(ctx, "f1", features.EnableOptions{}).Err }},
		{"features.Disable", func(c *Client) error { return c.Features.Disable(ctx, "f1", features.DisableOptions{}).Err }},
		{"tenantoverrides.Set true", func(c *Client) error {
			return c.Features.Tenants.Set(ctx, "f1", tenantoverrides.SetOptions{Active: true}).Err
		}},
		{"tenantoverrides.Set false", func(c *Client) error { return c.Features.Tenants.Set(ctx, "f1", tenantoverrides.SetOptions{}).Err }},
		{"tenantoverrides.Enable", func(c *Client) error {
			return c.Features.Tenants.Enable(ctx, "f1", tenantoverrides.EnableOptions{}).Err
		}},
		{"tenantoverrides.Disable", func(c *Client) error {
			return c.Features.Tenants.Disable(ctx, "f1", tenantoverrides.DisableOptions{}).Err
		}},
		{"tenantoverrides.SetForTenant true", func(c *Client) error {
			return c.Features.Tenants.SetForTenant(ctx, "f1", "t2", tenantoverrides.SetForTenantOptions{Active: true}).Err
		}},
		{"tenantoverrides.SetForTenant false", func(c *Client) error {
			return c.Features.Tenants.SetForTenant(ctx, "f1", "t2", tenantoverrides.SetForTenantOptions{}).Err
		}},
		{"tenantoverrides.EnableForTenant", func(c *Client) error {
			return c.Features.Tenants.EnableForTenant(ctx, "f1", "t2", tenantoverrides.EnableForTenantOptions{}).Err
		}},
		{"tenantoverrides.DisableForTenant", func(c *Client) error {
			return c.Features.Tenants.DisableForTenant(ctx, "f1", "t2", tenantoverrides.DisableForTenantOptions{}).Err
		}},
		{"tenantoverrides.DeleteForTenant", func(c *Client) error {
			return c.Features.Tenants.DeleteForTenant(ctx, "f1", "t2", tenantoverrides.DeleteForTenantOptions{}).Err
		}},

		{"managedobjects.CreateBulk", func(c *Client) error {
			return c.ManagedObjects.CreateBulk(ctx, managedobjects.CreateBulkOptions{Items: []any{m, raw}}).Err
		}},
		{"managedobjects.UpdateBulk", func(c *Client) error {
			return c.ManagedObjects.UpdateBulk(ctx, managedobjects.UpdateBulkOptions{Items: []any{map[string]any{"id": "1", "name": "a"}, map[string]any{"id": "2", "name": "b"}}}).Err
		}},
		{"managedobjects.CreateBulkStream", func(c *Client) error {
			return drain(c.ManagedObjects.CreateBulkStream(ctx, managedobjects.CreateBulkStreamOptions{Items: items(3), BatchSize: 2}))
		}},
		{"managedobjects.UpdateBulkStream", func(c *Client) error {
			return drain(c.ManagedObjects.UpdateBulkStream(ctx, managedobjects.UpdateBulkStreamOptions{Items: items(3), BatchSize: 2}))
		}},
		{"managedobjects.GetAvailability", func(c *Client) error {
			return c.ManagedObjects.GetAvailability(ctx, "7", managedobjects.GetAvailabilityOptions{}).Err
		}},
		{"managedobjects.GetUser", func(c *Client) error { return c.ManagedObjects.GetUser(ctx, "7", managedobjects.GetUserOptions{}).Err }},
		{"managedobjects.UpdateUser map", func(c *Client) error {
			return c.ManagedObjects.UpdateUser(ctx, "7", managedobjects.UpdateUserOptions{Body: m}).Err
		}},
		{"managedobjects.UpdateUser raw", func(c *Client) error {
			return c.ManagedObjects.UpdateUser(ctx, "7", managedobjects.UpdateUserOptions{Body: raw}).Err
		}},
		{"managedobjects.ListSupportedMeasurements", func(c *Client) error {
			return c.ManagedObjects.ListSupportedMeasurements(ctx, "7", managedobjects.ListSupportedMeasurementsOptions{}).Err
		}},
		{"managedobjects.ListSupportedSeries", func(c *Client) error {
			return c.ManagedObjects.ListSupportedSeries(ctx, "7", managedobjects.ListSupportedSeriesOptions{}).Err
		}},
		{"childadditions.Assign map", func(c *Client) error {
			return c.ManagedObjects.ChildAdditions.Assign(ctx, "7", childadditions.AssignOptions{Body: m}).Err
		}},
		{"childadditions.Assign raw", func(c *Client) error {
			return c.ManagedObjects.ChildAdditions.Assign(ctx, "7", childadditions.AssignOptions{Body: raw}).Err
		}},
		{"childadditions.Assign id", func(c *Client) error {
			return c.ManagedObjects.ChildAdditions.Assign(ctx, "7", childadditions.AssignOptions{Body: "8"}).Err
		}},
		{"childadditions.Assign ids", func(c *Client) error {
			return c.ManagedObjects.ChildAdditions.Assign(ctx, "7", childadditions.AssignOptions{Body: []string{"8", "9"}}).Err
		}},
		{"childdevices.Assign id", func(c *Client) error {
			return c.ManagedObjects.ChildDevices.Assign(ctx, "7", childdevices.AssignOptions{Body: "8"}).Err
		}},
		{"childassets.Assign id", func(c *Client) error {
			return c.ManagedObjects.ChildAssets.Assign(ctx, "7", childassets.AssignOptions{Body: "8"}).Err
		}},
		{"childadditions.Unassign", func(c *Client) error {
			return c.ManagedObjects.ChildAdditions.Unassign(ctx, "7", "8", childadditions.UnassignOptions{}).Err
		}},
		{"childadditions.UnassignMany", func(c *Client) error {
			return c.ManagedObjects.ChildAdditions.UnassignMany(ctx, "7", childadditions.UnassignManyOptions{ChildIDs: []string{"8", "9"}}).Err
		}},
		{"childassets.Assign map", func(c *Client) error {
			return c.ManagedObjects.ChildAssets.Assign(ctx, "7", childassets.AssignOptions{Body: m}).Err
		}},
		{"childassets.Unassign", func(c *Client) error {
			return c.ManagedObjects.ChildAssets.Unassign(ctx, "7", "8", childassets.UnassignOptions{}).Err
		}},
		{"childassets.UnassignMany", func(c *Client) error {
			return c.ManagedObjects.ChildAssets.UnassignMany(ctx, "7", childassets.UnassignManyOptions{ChildIDs: []string{"8", "9"}}).Err
		}},
		{"childdevices.Assign map", func(c *Client) error {
			return c.ManagedObjects.ChildDevices.Assign(ctx, "7", childdevices.AssignOptions{Body: m}).Err
		}},
		{"childdevices.Unassign", func(c *Client) error {
			return c.ManagedObjects.ChildDevices.Unassign(ctx, "7", "8", childdevices.UnassignOptions{}).Err
		}},
		{"childdevices.UnassignMany", func(c *Client) error {
			return c.ManagedObjects.ChildDevices.UnassignMany(ctx, "7", childdevices.UnassignManyOptions{ChildIDs: []string{"8", "9"}}).Err
		}},

		{"loginoptions.ListNoAuth", func(c *Client) error {
			return c.LoginOptions.ListNoAuth(ctx, loginoptions.ListNoAuthOptions{Management: true, Tenant: "t2", PaginationOptions: pagination.PaginationOptions{PageSize: 5}}).Err
		}},
		{"loginoptions.ListNoAuth empty", func(c *Client) error { return c.LoginOptions.ListNoAuth(ctx, loginoptions.ListNoAuthOptions{}).Err }},
		{"loginoptions.UpdateAccess", func(c *Client) error {
			return c.LoginOptions.UpdateAccess(ctx, "OAUTH2", loginoptions.UpdateAccessOptions{TargetTenant: "t2", OnlyManagementTenantAccess: true}).Err
		}},
		{"loginoptions.UpdateAccess no tenant", func(c *Client) error {
			return c.LoginOptions.UpdateAccess(ctx, "BASIC", loginoptions.UpdateAccessOptions{}).Err
		}},

		{"measurements.CreateMany", func(c *Client) error {
			return c.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []any{map[string]any{"type": "t", "source": map[string]any{"id": "7"}}}}}).Err
		}},
		{"measurements.CreateMany raw", func(c *Client) error {
			return c.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: json.RawMessage(`{"measurements":[{"type":"t","source":{"id":"7"},"time":"2024-01-01T00:00:00Z"}]}`)}).Err
		}},
		{"measurements.CreateMany name source", func(c *Client) error {
			return c.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: json.RawMessage(`{"measurements":[{"type":"t","source":{"id":"name:dev01"}}]}`)}).Err
		}},
		{"measurements.Export", func(c *Client) error {
			return c.Measurements.Export(ctx, "text/csv", measurements.ExportOptions{Source: "7", Type: "t", PaginationOptions: pagination.PaginationOptions{PageSize: 5}}).Err
		}},
		{"measurements.Export name source", func(c *Client) error {
			return c.Measurements.Export(ctx, "application/vnd.ms-excel", measurements.ExportOptions{Source: "name:dev01"}).Err
		}},

		{"microservices.Deploy", func(c *Client) error {
			return c.Microservices.Deploy(ctx, "my-key", "my-ms2", microservices.DeployOptions{File: manifest, Availability: "MARKET", ContextPath: "cp", ResourceURL: "http://x", Tenant: "t100"}).Err
		}},
		{"microservices.Deploy defaults", func(c *Client) error {
			return c.Microservices.Deploy(ctx, "", "", microservices.DeployOptions{File: manifest, SkipSubscription: true}).Err
		}},
		{"microservices.Enable", func(c *Client) error {
			return c.Microservices.Enable(ctx, "t100", microservices.EnableOptions{Body: map[string]any{"application": map[string]any{"id": "7"}}}).Err
		}},
		{"microservices.Enable raw", func(c *Client) error {
			return c.Microservices.Enable(ctx, "t100", microservices.EnableOptions{Body: json.RawMessage(`{"application":{"id":"7"},"x":1.50}`)}).Err
		}},
		{"microservices.GetStatus", func(c *Client) error {
			return c.Microservices.GetStatus(ctx, "7", microservices.GetStatusOptions{}).Err
		}},
		{"microservices.ListServiceUsers", func(c *Client) error {
			return c.Microservices.ListServiceUsers(ctx, "7", microservices.ListServiceUsersOptions{}).Err
		}},
		{"microservices.Unsubscribe", func(c *Client) error {
			return c.Microservices.Unsubscribe(ctx, "t2", "7", microservices.UnsubscribeOptions{}).Err
		}},
		{"microservices.Upload", func(c *Client) error {
			return c.Microservices.Upload(ctx, "7", microservices.UploadOptions{FilePath: manifest, Name: "ms.zip", ContentType: "application/zip"}).Err
		}},
		{"currentmicroservice.ListSettings", func(c *Client) error {
			return c.Microservices.Current.ListSettings(ctx, currentmicroservice.ListSettingsOptions{}).Err
		}},
		{"currentmicroservice.ListUsers", func(c *Client) error {
			return c.Microservices.Current.ListUsers(ctx, currentmicroservice.ListUsersOptions{}).Err
		}},
		{"loggers.Set", func(c *Client) error {
			return c.Microservices.Loggers.Set(ctx, "ms1", "com.x", loggers.SetOptions{Body: map[string]any{"configuredLevel": "DEBUG"}}).Err
		}},
		{"loggers.Set reset", func(c *Client) error {
			return c.Microservices.Loggers.Set(ctx, "ms1", "com.x", loggers.SetOptions{Body: json.RawMessage(`{"configuredLevel":null}`)}).Err
		}},

		{"notification2.CreateToken", func(c *Client) error {
			return c.Notification2.CreateToken(ctx, notification2.CreateTokenOptions{ExpiresIn: 30 * time.Minute, Subscription: "sub", Subscriber: "me", Shared: true}).Err
		}},
		{"notification2.CreateToken default subscriber", func(c *Client) error {
			return c.Notification2.CreateToken(ctx, notification2.CreateTokenOptions{Subscription: "sub", DefaultSubscriber: "dflt"}).Err
		}},
		{"notification2.CreateToken body", func(c *Client) error {
			return c.Notification2.CreateToken(ctx, notification2.CreateTokenOptions{Body: raw, Subscription: "sub"}).Err
		}},
		{"notification2.UnsubscribeSubscriber", func(c *Client) error {
			return c.Notification2.UnsubscribeSubscriber(ctx, "tok.en.x", notification2.UnsubscribeSubscriberOptions{}).Err
		}},

		{"firmwareversions.DeleteAndCreate", func(c *Client) error {
			return c.Repository.Firmware.Versions.DeleteAndCreate(ctx, "7", firmwareversions.DeleteAndCreateOptions{FirmwareID: "5", Version: "1.0", URL: "http://x/fw"}).Err
		}},
		{"softwareversions.DeleteAndCreate", func(c *Client) error {
			return c.Repository.Software.Versions.DeleteAndCreate(ctx, "7", softwareversions.DeleteAndCreateOptions{SoftwareID: "5", Version: "1.0", URL: "http://x/sw"}).Err
		}},
	}
}

// TestRound3b_RequestsUnchanged compares the requests of every changed call
// with the ones recorded from the API before the step (round3bGolden).
func TestRound3b_RequestsUnchanged(t *testing.T) {
	cases := round3bCases(t)
	got := map[string][]string{}
	for _, tc := range cases {
		got[tc.name] = round3aRequests(t, tc.call)
	}
	if path := os.Getenv("ROUND3B_GOLDEN_DUMP"); path != "" {
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		b.WriteString("package api\n\n// round3bGolden are the requests of round3bCases recorded before round 3, part b, of the change one-crud-shape.\nvar round3bGolden = map[string][]string{\n")
		for _, n := range names {
			fmt.Fprintf(&b, "\t%q: {\n", n)
			for _, l := range got[n] {
				fmt.Fprintf(&b, "\t\t%q,\n", l)
			}
			b.WriteString("\t},\n")
		}
		b.WriteString("}\n")
		require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o600))
		return
	}
	for _, tc := range cases {
		want, ok := round3bGolden[tc.name]
		if assert.True(t, ok, "no golden for %s", tc.name) {
			assert.Equal(t, want, got[tc.name], tc.name)
		}
	}
	assert.Len(t, round3bGolden, len(cases))
}

// TestRound3b_UpdateAccessBody checks the body of UpdateAccess: the typed
// field alone, a Body sent as it is, and a true typed field written over it.
func TestRound3b_UpdateAccessBody(t *testing.T) {
	ctx := context.Background()
	call := func(opt loginoptions.UpdateAccessOptions) []string {
		return restRequests(t, func(c *Client) error { return c.LoginOptions.UpdateAccess(ctx, "OAUTH2", opt).Err })
	}
	assert.Equal(t, []string{`PUT /tenant/loginOptions/OAUTH2 | ct=application/json | accept=application/json | {"onlyManagementTenantAccess":true}` + "\n"},
		call(loginoptions.UpdateAccessOptions{OnlyManagementTenantAccess: true}))
	assert.Equal(t, []string{`PUT /tenant/loginOptions/OAUTH2?targetTenant=t2 | ct=application/json | accept=application/json | {"onlyManagementTenantAccess":false}` + "\n"},
		call(loginoptions.UpdateAccessOptions{TargetTenant: "t2", Body: loginoptions.LoginOptionTenantAccess{}}))
	assert.Equal(t, []string{`PUT /tenant/loginOptions/OAUTH2 | ct=application/json | accept=application/json | {"zeta":1,"a":1.50}` + "\n"},
		call(loginoptions.UpdateAccessOptions{Body: json.RawMessage(`{"zeta":1,"a":1.50}`)}))
	assert.Equal(t, []string{`PUT /tenant/loginOptions/OAUTH2 | ct=application/json | accept=application/json | {"zeta":1,"onlyManagementTenantAccess":true}` + "\n"},
		call(loginoptions.UpdateAccessOptions{Body: json.RawMessage(`{"zeta":1}`), OnlyManagementTenantAccess: true}))
}

// TestRound3b_BulkStreamBatchSize checks the batch size of the stream options.
func TestRound3b_BulkStreamBatchSize(t *testing.T) {
	assert.Equal(t, managedobjects.DefaultBulkBatchSize, managedobjects.CreateBulkStreamOptions{}.EffectiveBatchSize())
	assert.Equal(t, managedobjects.DefaultBulkBatchSize, managedobjects.UpdateBulkStreamOptions{BatchSize: 500}.EffectiveBatchSize())
	assert.Equal(t, 7, managedobjects.UpdateBulkStreamOptions{BatchSize: 7}.EffectiveBatchSize())
}
