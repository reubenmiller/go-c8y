// Package realtime is the Cumulocity realtime (Bayeux) client and the typed
// streams the services build on it (client.Alarms.SubscribeStream and so on).
// The streams are stream.Stream values (package pkg/c8y/stream): Items reads
// them, and the options (Actions, MaxMessages) are given when subscribing. Name
// the actions with stream.ActionCreate, stream.ActionUpdate and
// stream.ActionDelete.
//
// Use it through api.Client.Realtime(): the client then connects with the
// settings of the API client (TLS, proxy, current authorization, request
// middleware) and respects dry run:
//
//	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
//	defer cancel()
//	opt := realtime.SubscribeStreamOptions{Actions: []string{stream.ActionCreate}}
//	result := client.Realtime().SubscribeStream(ctx, []string{realtime.Alarms("*")}, opt)
//	if result.Err != nil {
//		return result.Err
//	}
//
// The client starts no goroutine before the first connect, and Close stops them
// all (also a reconnect which waits for its next try) and ends the streams. It
// handles no process signal: end a stream with the context or with Close. A
// stream which is closed releases the connection at once, even when its
// consumer stopped reading. After a lost connection the client reconnects, one
// attempt loop at a time, and subscribes again; messages published meanwhile
// are lost. A client which stops for good (a rejected handshake) ends its
// streams with that error.
//
// ConnectContext aborts connecting when its context is cancelled. Under
// api.WithDryRun nothing is connected: the upgrade request goes to the dry-run
// handler (or is logged), and the subscribe methods return a skipped result
// with the channels in Meta[DryRunMetaChannels] and a stream which ends
// immediately. See docs/API_DESIGN.md, "Dry run and websockets".
//
// # One handler for both streams
//
// A message of a stream of this package and a message of a Notification 2.0
// stream (package api/notification2) have the same two methods, RealtimeAction
// and GetJSONDoc, so one handler can take both through a local interface. The
// example is in the package doc of api/notification2.
package realtime
