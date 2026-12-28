package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The platform rejects one of two channels after a reconnect. The error names
// it, and the caller can subscribe to the other one with the same client.
func TestSubscribeToTheRestAfterARejection(t *testing.T) {
	c, srv := newFakeClient(t, 10*time.Millisecond)
	base := srv.URL() + "/inventory/managedObjects"
	srv.ManagedObjects.CreateWithID("1", json.RawMessage(`{"id":"1","self":"`+base+`/1"}`))
	srv.ManagedObjects.CreateWithID("2", json.RawMessage(`{"id":"2","self":"`+base+`/2"}`))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	res := c.SubscribeStream(ctx, []string{"/alarms/1", "/events/2"}, SubscribeStreamOptions{})
	require.NoError(t, res.Err)
	waitConn(t, srv, "/events/2")
	srv.ManagedObjects.Delete("2")
	srv.Realtime.DropConnections()

	var rejected *SubscribeError
	for _, err := range res.Data.Items() {
		require.True(t, errors.As(err, &rejected), "got %v", err)
		break
	}
	require.NotNil(t, rejected)
	require.Equal(t, "/events/2", rejected.Channel)

	rest := c.SubscribeStream(ctx, []string{"/alarms/1"}, SubscribeStreamOptions{})
	require.NoError(t, rest.Err)
	defer rest.Data.Close()
	publish(t, waitConn(t, srv, "/alarms/1"), "/alarms/1")
	require.NoError(t, nextItem(t, rest.Data))
}
