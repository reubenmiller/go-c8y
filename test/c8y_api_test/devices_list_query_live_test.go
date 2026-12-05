package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Live check of D5 of the change honest-results: Devices.List sends a device
// query ("q") for every request, and the platform has to apply the other
// filters (type, fragmentType, text) together with it. Result of the first
// run: the platform ignores type and fragmentType when q is set (it returned
// every device of the tenant), so Devices.List folds Type and FragmentType into
// q; this test checks that the folded request selects the right device.
//
// It needs a real tenant (the fake server does not model the combination), so
// it runs in the test-live job only.
func TestLive_DevicesList_QueryCombinedWithFilters(t *testing.T) {
	testcore.SkipOffline(t, "the platform behaviour of q with type, fragmentType and text needs a live tenant")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	suffix := testingutils.RandomString(12)
	typeA := "ci_q_type_a_" + suffix
	typeB := "ci_q_type_b_" + suffix
	fragmentA := "ci_q_frag_" + suffix
	nameA := "ci_q_name_a_" + suffix
	nameB := "ci_q_name_b_" + suffix

	create := func(name, typ string, extra map[string]any) string {
		body := map[string]any{"name": name, "type": typ, "c8y_IsDevice": map[string]any{}}
		for k, v := range extra {
			body[k] = v
		}
		res := client.Devices.Create(ctx, managedobjects.CreateOptions{Body: body})
		require.NoError(t, res.Err)
		id := res.Data.ID()
		t.Cleanup(func() {
			client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
		})
		return id
	}
	idA := create(nameA, typeA, map[string]any{fragmentA: map[string]any{}})
	idB := create(nameB, typeB, nil)
	testcore.SleepIfLive(2 * time.Second)

	ids := func(opt devices.ListOptions) []string {
		items, err := client.Devices.List(ctx, opt).Collect()
		require.NoError(t, err)
		out := make([]string, 0, len(items))
		for _, item := range items {
			out = append(out, item.ID())
		}
		return out
	}

	// zero options: the SDK sends q=$filter=(has(c8y_IsDevice)) and the request is accepted
	assert.NotEmpty(t, ids(devices.ListOptions{}))

	t.Run("type", func(t *testing.T) {
		got := ids(devices.ListOptions{Type: typeA})
		t.Logf("q with type: %v", got)
		assert.Equal(t, []string{idA}, got, "Type must select the device (folded into q)")
	})

	t.Run("fragmentType", func(t *testing.T) {
		got := ids(devices.ListOptions{FragmentType: fragmentA})
		t.Logf("q with fragmentType: %v", got)
		assert.Equal(t, []string{idA}, got, "FragmentType must select the device (folded into q)")
	})

	// text is a full-text search which the platform indexes asynchronously, so
	// its result is reported but does not fail the test
	t.Run("text", func(t *testing.T) {
		got := ids(devices.ListOptions{Text: nameA})
		t.Logf("q with text: %v (device A is %s, device B is %s)", got, idA, idB)
		if len(got) != 1 || got[0] != idA {
			t.Logf("the platform did not apply text together with q (or the text index is behind)")
		}
	})
}
