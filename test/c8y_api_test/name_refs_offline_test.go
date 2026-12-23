package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_NameRefs_AreTakenLiterally is one table for every resolver of the SDK: a
// name, a type and a version which hold a ":" (or start with "name:" or "id:")
// select the object with that name, never the object named by the text before
// the ":" or by the text after the prefix.
func Test_NameRefs_AreTakenLiterally(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	ctx := context.Background()

	mo := func(body map[string]any) string {
		t.Helper()
		r := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: body})
		require.NoError(t, r.Err)
		return r.Data.ID()
	}
	child := func(parent string, body map[string]any) string {
		t.Helper()
		r := client.ManagedObjects.ChildAdditions.Create(ctx, parent, childadditions.CreateOptions{Body: body})
		require.NoError(t, r.Err)
		return r.Data.ID()
	}
	app := func(name, appType string) string {
		t.Helper()
		r := client.Applications.Create(ctx, applications.CreateOptions{Body: map[string]any{"name": name, "key": name + appType, "type": appType,
			"applicationVersions": []any{map[string]any{"version": "1"}}}})
		require.NoError(t, r.Err)
		return r.Data.ID()
	}

	// the decoys come first, so a lookup of a shortened name would find them
	software := func(name, softwareType string) string {
		return mo(map[string]any{"type": "c8y_Software", "name": name, "softwareType": softwareType})
	}
	firmware := func(name string) string { return mo(map[string]any{"type": "c8y_Firmware", "name": name}) }
	config := func(name, configType string) string {
		return mo(map[string]any{"type": "c8y_ConfigurationDump", "name": name, "configurationType": configType})
	}

	software("sw", "apt")
	sw2 := software("sw:2", "apt")
	swTypeColon := software("sw:2", "a:b")
	software("name", "apt")
	swPrefixed := software("name:sw", "apt")

	firmware("fwa")
	fw2 := firmware("fwa:2")
	fwPrefixed := firmware("id:fwa")

	config("cfga", "t2")
	config("cfga", "x")
	cfg2 := config("cfga:t2", "x")
	cfgTyped := config("cfga:t2", "a:b")

	app("hosted", "HOSTED")
	appColon := app("hosted:HOSTED", "HOSTED")
	app("nginx", "MICROSERVICE")
	msColon := app("nginx:latest", "MICROSERVICE")

	version := func(parent, fragment, moType, number, dependency string) string {
		body := map[string]any{"type": moType, fragment: map[string]any{"version": number}}
		if dependency != "" {
			body["c8y_Patch"] = map[string]any{"dependency": dependency}
		}
		return child(parent, body)
	}
	version(sw2, "c8y_Software", "c8y_SoftwareBinary", "1", "")
	swVersion := version(sw2, "c8y_Software", "c8y_SoftwareBinary", "1:2.0", "")
	swTypedVersion := version(swTypeColon, "c8y_Software", "c8y_SoftwareBinary", "1:2.0", "")
	swPrefixedVersion := version(swPrefixed, "c8y_Software", "c8y_SoftwareBinary", "1.0", "")
	version(fw2, "c8y_Firmware", "c8y_FirmwareBinary", "1", "")
	fwVersion := version(fw2, "c8y_Firmware", "c8y_FirmwareBinary", "1:2.0", "")
	fwPatch := version(fw2, "c8y_Firmware", "c8y_FirmwareBinary", "1:2.1", "1:2.0")
	fwPrefixedVersion := version(fwPrefixed, "c8y_Firmware", "c8y_FirmwareBinary", "1.0", "")

	group := func(body map[string]any) (string, string) {
		name := body["name"].(string)
		mo(map[string]any{"name": "g", "type": body["type"], body["marker"].(string): map[string]any{}})
		return name, mo(map[string]any{"name": name, "type": body["type"], body["marker"].(string): map[string]any{}})
	}
	_, devGroup := group(map[string]any{"name": "g:1", "type": "c8y_DeviceGroup", "marker": "c8y_IsDeviceGroup"})
	_, smartGroup := group(map[string]any{"name": "g:1", "type": "c8y_DynamicGroup", "marker": "c8y_IsDynamicGroup"})
	_, profile := group(map[string]any{"name": "g:1", "type": "c8y_Profile", "marker": "c8y_IsProfile"})
	_, device := group(map[string]any{"name": "id:10004", "type": "c8y_Device", "marker": "c8y_IsDevice"})
	_, agent := group(map[string]any{"name": "name:a", "type": "c8y_Agent", "marker": "com_cumulocity_model_Agent"})

	type resolve func(ctx context.Context, ref string, meta map[string]any) (string, error)
	sw := client.Repository.Software
	fw := client.Repository.Firmware
	cases := []struct {
		name    string
		resolve resolve
		ref     string
		want    string
	}{
		{"software", sw.Items.ResolveID, softwareitems.ByName("sw:2"), ""},
		{"software and type", sw.Items.ResolveID, softwareitems.ByName("sw:2", "apt"), sw2},
		{"software and type with a colon", sw.Items.ResolveID, softwareitems.ByName("sw:2", "a:b"), swTypeColon},
		{"software name: prefix", sw.Items.ResolveID, "name:name:sw", swPrefixed},
		{"firmware", fw.Items.ResolveID, firmwareitems.ByName("fwa:2"), fw2},
		{"firmware id: prefix", fw.Items.ResolveID, "name:id:fwa", fwPrefixed},
		{"configuration", client.Repository.Configuration.ResolveID, configuration.ByName("cfga:t2"), ""},
		{"configuration and type", client.Repository.Configuration.ResolveID, configuration.ByName("cfga:t2", "x"), cfg2},
		{"configuration and type with a colon", client.Repository.Configuration.ResolveID, configuration.ByName("cfga:t2", "a:b"), cfgTyped},
		{"application", client.Applications.ResolveID, "name:hosted:HOSTED", appColon},
		{"application and type", client.Applications.ResolveID, client.Applications.ByName("hosted:HOSTED", "HOSTED"), appColon},
		{"microservice", client.Microservices.ResolveID, "name:nginx:latest", msColon},
		{"ui plugin", client.UIPlugins.ResolveID, "name:hosted:HOSTED", appColon},
		{"software version", sw.Versions.ResolveID, softwareversions.ByVersion("1:2.0", sw2), swVersion},
		{"software version by name", sw.Versions.ResolveID, softwareversions.ByVersionAndName("1:2.0", "sw:2", "apt"), swVersion},
		{"software version by name and type with a colon", sw.Versions.ResolveID, softwareversions.ByVersionAndName("1:2.0", "sw:2", "a:b"), swTypedVersion},
		{"software version of name: prefix", sw.Versions.ResolveID, softwareversions.ByVersionAndName("1.0", "name:sw"), swPrefixedVersion},
		{"firmware version", fw.Versions.ResolveID, firmwareversions.ByVersion("1:2.0", fw2), fwVersion},
		{"firmware version by name", fw.Versions.ResolveID, firmwareversions.ByVersionAndName("1:2.0", "fwa:2"), fwVersion},
		{"firmware version of id: prefix", fw.Versions.ResolveID, firmwareversions.ByVersionAndName("1.0", "id:fwa"), fwPrefixedVersion},
		{"firmware patch", fw.Patches.ResolveID, firmwarepatches.ByVersion("1:2.1", fw2), fwPatch},
		{"firmware patch by name", fw.Patches.ResolveID, firmwarepatches.ByVersionAndName("1:2.1", "fwa:2"), fwPatch},
		{"firmware patch by dependency", fw.Patches.ResolveID, firmwarepatches.ByVersionAndDependency("1:2.1", "1:2.0", fw2), fwPatch},
		{"device group", client.DeviceGroups.ResolveID, "name:g:1", devGroup},
		{"smart group", client.SmartGroups.ResolveID, "name:g:1", smartGroup},
		{"device profile", client.DeviceProfiles.ResolveID, "name:g:1", profile},
		{"managed object", client.ManagedObjects.ResolveID, "name:id:10004", device},
		{"agent", client.Agents.ResolveID, "name:name:a", agent},
		// these take the whole text as the id or the name
		{"user role", client.UserRoles.ResolveID, "ROLE:a", "ROLE:a"},
		{"user", client.Users.ResolveID, "name:a", "name:a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.resolve(api.WithNameLookup(ctx, api.NameLookupStrict), tc.ref, nil)
			if tc.want == "" {
				// two objects have the name (one per type)
				assert.True(t, api.IsAmbiguous(err), "got %q, %v", got, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	// An application, a microservice and a UI plugin are looked up in a list of
	// the client. The match is exact, as in go-c8y-cli v2.60.0: the case counts
	// and "*" and "?" are no wildcards, so a delete never takes a neighbor.
	t.Run("exact match of the list lookups", func(t *testing.T) {
		app("shop", "HOSTED")
		app("shop-ms", "MICROSERVICE")
		wantApp, wantMS := app("Shop", "HOSTED"), app("Shop-ms", "MICROSERVICE")
		for name, tc := range map[string]struct {
			resolve resolve
			ref     string
			want    string // empty: not found
		}{
			"application":                 {client.Applications.ResolveID, "name:Shop", wantApp},
			"application and type":        {client.Applications.ResolveID, client.Applications.ByName("Shop", "HOSTED"), wantApp},
			"microservice":                {client.Microservices.ResolveID, "name:Shop-ms", wantMS},
			"ui plugin":                   {client.UIPlugins.ResolveID, "name:Shop", wantApp},
			"application, other case":     {client.Applications.ResolveID, "name:SHOP", ""},
			"microservice, other case":    {client.Microservices.ResolveID, "name:SHOP-MS", ""},
			"ui plugin, other case":       {client.UIPlugins.ResolveID, "name:SHOP", ""},
			"application, wildcard":       {client.Applications.ResolveID, "name:sho*", ""},
			"microservice, wildcard":      {client.Microservices.ResolveID, "name:shop-m?", ""},
			"microservice path, wildcard": {client.Microservices.ResolveID, "contextPath:*", ""},
			"ui plugin, wildcard":         {client.UIPlugins.ResolveID, "name:*", ""},
		} {
			t.Run(name, func(t *testing.T) {
				got, err := tc.resolve(ctx, tc.ref, nil)
				if tc.want == "" {
					assert.True(t, api.IsNotFound(err), "got %q, %v", got, err)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, tc.want, got)
			})
		}
	})

	// an extra part must not be dropped from a reference written by hand
	for name, tc := range map[string]struct {
		resolve resolve
		ref     string
	}{
		"firmware version": {fw.Versions.ResolveID, "version:1.0:name:fwa:2"},
		"software version": {sw.Versions.ResolveID, "version:1:software:" + sw2 + ":x"},
		"firmware patch":   {fw.Patches.ResolveID, "version:1:name:fwa:2"},
		"patch dependency": {fw.Patches.ResolveID, "version:1:dependency:1:firmware:" + fw2 + ":x"},
	} {
		t.Run("extra part of a "+name, func(t *testing.T) {
			got, err := tc.resolve(ctx, tc.ref, nil)
			assert.Error(t, err, "resolved to %q", got)
		})
	}
}
