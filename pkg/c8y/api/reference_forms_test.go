package api_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// objectWithExternalID creates a managed object with the external id
// c8y_Serial:<name> and returns its id.
func objectWithExternalID(t *testing.T, client *api.Client, name string, body map[string]any) string {
	t.Helper()
	body["name"] = name
	mo := client.ManagedObjects.Create(t.Context(), managedobjects.CreateOptions{Body: body})
	require.NoError(t, mo.Err)
	require.NoError(t, client.Identity.Create(t.Context(), mo.Data.ID(), identity.CreateOptions{Type: "c8y_Serial", ExternalID: name}).Err)
	return mo.Data.ID()
}

func TestExternalIDReferenceChecksTheKind(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupFirstMatch)
	resolvers := map[string]func(context.Context, string, map[string]any) (string, error){
		"device":             client.Devices.ResolveID,
		"agent":              client.Agents.ResolveID,
		"device group":       client.DeviceGroups.ResolveID,
		"smart group":        client.SmartGroups.ResolveID,
		"device profile":     client.DeviceProfiles.ResolveID,
		"software item":      client.Repository.Software.Items.ResolveID,
		"firmware item":      client.Repository.Firmware.Items.ResolveID,
		"configuration item": client.Repository.Configuration.ResolveID,
	}
	ids := map[string]string{}
	for kind, body := range map[string]map[string]any{
		"device":             {"c8y_IsDevice": map[string]any{}},
		"agent":              {"com_cumulocity_model_Agent": map[string]any{}},
		"device group":       {"c8y_IsDeviceGroup": map[string]any{}, "type": "c8y_DeviceGroup"},
		"smart group":        {"type": "c8y_DynamicGroup"},
		"device profile":     {"type": "c8y_Profile"},
		"software item":      {"type": "c8y_Software"},
		"firmware item":      {"type": "c8y_Firmware"},
		"configuration item": {"type": "c8y_ConfigurationDump"},
	} {
		ids[kind] = objectWithExternalID(t, client, kind, body)
	}
	for want, resolve := range resolvers {
		for kind, id := range ids {
			got, err := resolve(t.Context(), "ext:c8y_Serial:"+kind, nil)
			if kind == want {
				assert.NoError(t, err, want)
				assert.Equal(t, id, got, want)
				continue
			}
			var wrong *api.WrongKindError
			require.True(t, errors.As(err, &wrong), "%s for %s: %v", kind, want, err)
			assert.True(t, errors.Is(err, api.ErrWrongKind))
			assert.False(t, api.IsNotFound(err), "a get-or-create must not create")
			assert.True(t, api.IsLookupError(err))
			assert.Equal(t, id, wrong.ID)
			assert.Empty(t, got)
		}
		_, err := resolve(t.Context(), "ext:c8y_Serial:unknown", nil)
		assert.True(t, api.IsNotFound(err), "%s: %v", want, err)
	}

	id, err := client.ManagedObjects.ResolveID(t.Context(), "ext:c8y_Serial:device group", nil)
	require.NoError(t, err)
	assert.Equal(t, ids["device group"], id, "any object")
	_, err = client.Agents.ResolveID(t.Context(), "ext:c8y_Serial:device", nil)
	assert.EqualError(t, err, "ext:c8y_Serial:device: managed object "+ids["device"]+" is not an agent")

	got := client.Repository.Software.Items.Get(t.Context(), "id:"+ids["software item"], softwareitems.GetOptions{})
	require.NoError(t, got.Err)
}

func TestReferenceWithoutAValueSendsNoRequest(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupFirstMatch)
	resolvers := map[string]func(context.Context, string, map[string]any) (string, error){
		"managed object": client.ManagedObjects.ResolveID,
		"device":         client.Devices.ResolveID,
		"agent":          client.Agents.ResolveID,
		"device group":   client.DeviceGroups.ResolveID,
		"software":       client.Repository.Software.Items.ResolveID,
		"firmware":       client.Repository.Firmware.Items.ResolveID,
		"configuration":  client.Repository.Configuration.ResolveID,
	}
	for name, resolve := range resolvers {
		for _, ref := range []string{"id:", "id: ", "name:", "query:", "ext:", "ext:c8y_Serial", "ext:c8y_Serial:", "ext:c8y_Serial: "} {
			srv.ResetRequests()
			id, err := resolve(t.Context(), ref, nil)
			assert.Error(t, err, "%s %q", name, ref)
			assert.Empty(t, id, "%s %q", name, ref)
			assert.Empty(t, srv.Requests(), "%s %q", name, ref)
		}
	}
	_, err := client.UserGroups.ResolveID(t.Context(), "id:", nil)
	require.Error(t, err)
	_, err = client.RemoteAccess.Configurations.ResolveID(t.Context(), "1", "id:", nil)
	require.Error(t, err)
	_, err = client.RemoteAccess.Configurations.ResolveID(t.Context(), "1", "name: ", nil)
	require.ErrorContains(t, err, "empty")
	_, err = client.TrustedCertificates.ResolveID(t.Context(), "id:", nil)
	require.ErrorContains(t, err, "empty")
	id, err := client.RemoteAccess.Configurations.ResolveID(t.Context(), "1", "id:7", nil)
	require.NoError(t, err)
	assert.Equal(t, "7", id)
	srv.ResetRequests()
	require.Error(t, client.Alarms.DeleteMany(t.Context(), alarms.DeleteManyOptions{Source: "id:"}).Err)
	assert.Empty(t, srv.Requests(), "the alarms of all devices would be deleted")
}

func TestReferenceToAnObjectWithoutAnIDIsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	client, err := api.NewClient(api.ClientOptions{BaseURL: server.URL, Auth: authentication.Basic("t1", "u", "p")})
	require.NoError(t, err)
	defer client.Close()
	for _, resolve := range []func(context.Context, string, map[string]any) (string, error){client.ManagedObjects.ResolveID, client.Devices.ResolveID, client.Agents.ResolveID} {
		id, err := resolve(t.Context(), "ext:c8y_Serial:A", nil)
		assert.Error(t, err)
		assert.Empty(t, id)
	}
}

func TestQueryReferenceIsAlwaysStrict(t *testing.T) {
	srv := fakeserver.New(t)
	client := nameLookupClient(t, srv, api.NameLookupFirstMatch)
	ctx := api.WithNameLookup(t.Context(), api.NameLookupFirstMatch)
	for range 2 {
		for _, body := range []map[string]any{
			{"name": "x", "c8y_IsDevice": map[string]any{}, "com_cumulocity_model_Agent": map[string]any{}},
			{"name": "x", "type": "c8y_Software"}, {"name": "x", "type": "c8y_Firmware"}, {"name": "x", "type": "c8y_ConfigurationDump"},
		} {
			require.NoError(t, client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: body}).Err)
		}
	}
	for name, resolve := range map[string]func(context.Context, string, map[string]any) (string, error){
		"managed object": client.ManagedObjects.ResolveID,
		"device":         client.Devices.ResolveID,
		"agent":          client.Agents.ResolveID,
		"software":       client.Repository.Software.Items.ResolveID,
		"firmware":       client.Repository.Firmware.Items.ResolveID,
		"configuration":  client.Repository.Configuration.ResolveID,
	} {
		_, err := resolve(ctx, "query:name eq 'x'", nil)
		assert.True(t, api.IsAmbiguous(err), "%s: %v", name, err)
		_, err = resolve(ctx, "name:x", nil)
		assert.NoError(t, err, name)
	}
	srv.ResetRequests()
	r := client.ManagedObjects.GetOrCreate(ctx, "query:name eq 'x'", managedobjects.CreateOptions{Name: "x"})
	assert.True(t, api.IsAmbiguous(r.Err))
	for _, req := range srv.Requests() {
		assert.NotEqual(t, "POST", req.Method)
	}
}
