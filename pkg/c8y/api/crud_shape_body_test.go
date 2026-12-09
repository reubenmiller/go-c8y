package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/child"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Create and Update of the inventory family with only opt.Body set send
// the request which Create(ctx, body) and Update(ctx, id, body) sent before
// step 4a of the change one-crud-shape: the same method and path, and the
// same body bytes. A raw body is not re-ordered or changed in any way, and a
// map body (to which agents, device groups, device profiles and smart groups
// add the fragments of their kind) is sent as encoding/json writes it. The
// JSON encoder of the HTTP client ends the body with a newline. The expected
// bytes were checked against the same calls with the API before step 4a.
func TestCRUDShape_BodyOnlyRequestsUnchanged(t *testing.T) {
	ss := newScriptServer(t, func(r recorded, n int) (int, string) {
		return http.StatusOK, `{"id":"7"}`
	})
	client := newScriptClient(ss)
	ctx := context.Background()

	// key order, nesting and numbers which a re-encoding would change
	const raw = `{"zeta":1,"name":"n","c8y_Extra":{"b":[2,1],"a":1.50},"alpha":true}`
	body := json.RawMessage(raw)

	type call struct {
		name   string
		method string
		path   string
		do     func() error
	}
	calls := []call{
		{"managedobjects.Create", "POST", "/inventory/managedObjects", func() error {
			return client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: body}).Err
		}},
		{"managedobjects.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.ManagedObjects.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"devices.Create", "POST", "/inventory/managedObjects", func() error {
			return client.Devices.Create(ctx, managedobjects.CreateOptions{Body: body}).Err
		}},
		{"devices.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.Devices.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"agents.Create", "POST", "/inventory/managedObjects", func() error {
			return client.Agents.Create(ctx, managedobjects.CreateOptions{Body: body}).Err
		}},
		{"agents.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.Agents.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"devicegroups.Create", "POST", "/inventory/managedObjects", func() error {
			return client.DeviceGroups.Create(ctx, managedobjects.CreateOptions{Body: body}).Err
		}},
		{"devicegroups.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.DeviceGroups.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"deviceprofiles.Create", "POST", "/inventory/managedObjects", func() error {
			return client.DeviceProfiles.Create(ctx, managedobjects.CreateOptions{Body: body}).Err
		}},
		{"deviceprofiles.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.DeviceProfiles.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"smartgroups.Create", "POST", "/inventory/managedObjects", func() error {
			return client.SmartGroups.Create(ctx, managedobjects.CreateOptions{Body: body}).Err
		}},
		{"smartgroups.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.SmartGroups.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"childadditions.Create", "POST", "/inventory/managedObjects/5/childAdditions", func() error {
			return client.ManagedObjects.ChildAdditions.Create(ctx, "5", child.CreateOptions{Body: body}).Err
		}},
		{"childassets.Create", "POST", "/inventory/managedObjects/5/childAssets", func() error {
			return client.ManagedObjects.ChildAssets.Create(ctx, "5", child.CreateOptions{Body: body}).Err
		}},
		{"childdevices.Create", "POST", "/inventory/managedObjects/5/childDevices", func() error {
			return client.ManagedObjects.ChildDevices.Create(ctx, "5", child.CreateOptions{Body: body}).Err
		}},
		{"softwareitems.Create", "POST", "/inventory/managedObjects", func() error {
			return client.Repository.Software.Items.Create(ctx, softwareitems.CreateOptions{Body: body}).Err
		}},
		{"softwareitems.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.Repository.Software.Items.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"softwareversions.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.Repository.Software.Versions.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"firmwareitems.Create", "POST", "/inventory/managedObjects", func() error {
			return client.Repository.Firmware.Items.Create(ctx, firmwareitems.CreateOptions{Body: body}).Err
		}},
		{"firmwareitems.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.Repository.Firmware.Items.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"firmwareversions.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.Repository.Firmware.Versions.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
		{"firmwarepatches.Update", "PUT", "/inventory/managedObjects/7", func() error {
			return client.Repository.Firmware.Patches.Update(ctx, "7", managedobjects.UpdateOptions{Body: body}).Err
		}},
	}

	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			before := ss.total()
			require.NoError(t, c.do())
			ss.mu.Lock()
			sent := ss.requests[before:]
			ss.mu.Unlock()
			require.Len(t, sent, 1, "one request, no lookup")
			assert.Equal(t, c.method, sent[0].Method)
			assert.Equal(t, c.path, sent[0].Path)
			assert.Equal(t, raw+"\n", sent[0].Body, "the body bytes are the raw body")
		})
	}

	// A map body: the request is what encoding/json writes for the map with
	// the fragments of the kind added. They are added to a copy: the map of the
	// caller is not modified.
	t.Run("map body", func(t *testing.T) {
		before := ss.total()
		m := map[string]any{"name": "g", "c8y_Extra": map[string]any{"b": 1}}
		require.NoError(t, client.DeviceGroups.Create(ctx, managedobjects.CreateOptions{Body: m}).Err)
		ss.mu.Lock()
		sent := ss.requests[before:]
		ss.mu.Unlock()
		require.Len(t, sent, 1)
		want, err := json.Marshal(map[string]any{
			"name": "g", "c8y_Extra": map[string]any{"b": 1},
			"c8y_IsDeviceGroup": map[string]any{}, "type": "c8y_DeviceGroup",
		})
		require.NoError(t, err)
		assert.Equal(t, string(want)+"\n", sent[0].Body)
		assert.Equal(t, map[string]any{"name": "g", "c8y_Extra": map[string]any{"b": 1}}, m)
	})
}
