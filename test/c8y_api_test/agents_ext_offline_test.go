package api_test

import (
	"context"
	"io"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	notif "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentsOffline_GetOrCreateByExternalID(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	ref := "ext:c8y_Serial:r10c-agent-1"

	first := client.Agents.GetOrCreate(ctx, ref, agents.CreateOptions{Name: "r10c-agent-1"})
	require.NoError(t, first.Err)
	assert.Equal(t, op.StatusCreated, first.Status)
	id := first.Data.ID()
	t.Cleanup(func() { client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{}) })

	created := client.ManagedObjects.Get(ctx, id, managedobjects.GetOptions{})
	require.NoError(t, created.Err)
	assert.True(t, created.Data.Get(agents.FragmentIsDevice).Exists())
	assert.True(t, created.Data.Get(agents.FragmentIsAgent).Exists())

	second := client.Agents.GetOrCreate(ctx, ref, agents.CreateOptions{Name: "r10c-agent-1"})
	require.NoError(t, second.Err)
	assert.Equal(t, id, second.Data.ID())
	assert.Equal(t, true, second.Meta["found"])
}

func TestNotification2Offline_SourceByName(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	dev := client.Devices.Create(ctx, devices.CreateOptions{Name: "r10c-dev01"})
	require.NoError(t, dev.Err)
	t.Cleanup(func() { client.ManagedObjects.Delete(ctx, dev.Data.ID(), managedobjects.DeleteOptions{}) })

	res := client.Notification2.Create(api.WithDryRun(ctx, true), notif.CreateOptions{
		Subscription:       "s1",
		Context:            "mo",
		Source:             "name:r10c-dev01",
		SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarms"}},
	})
	require.NoError(t, res.Err)
	body, err := io.ReadAll(res.Request.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"context":"mo","subscription":"s1","subscriptionFilter":{"apis":["alarms"]},"source":{"id":"`+dev.Data.ID()+`"}}`, string(body))
}
