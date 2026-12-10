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
// SubscribeStream returns when the platform has acknowledged the subscription
// of every channel, so an event created after it returned reaches the stream.
// A channel which the platform rejects (a subscribe to the id of an object that
// does not exist) is an error: SubscribeStream fails with a *[SubscribeError],
// for which errors.Is(err, [ErrSubscriptionRejected]) is true and Retryable is
// false; the subscribe of the client delivers the same error. When the platform
// gives no answer within 10 seconds the call fails with Retryable true, and
// when the context ends first it fails with the error of the context. A failed
// call has released its channels. If the platform rejects a channel after a
// reconnect, the streams of that channel end and Items yields the error once.
// The platform accepts a channel name it does not know. The acknowledgement
// completes when the reply of the platform is read.
//
// To receive the operations of a device without missing one, subscribe, list
// what is pending once, then read the stream, and list again on
// [StateConnected] after [StateReconnecting] (docs/OBSERVABILITY.md).
//
// To see the state of the connection, set [ClientOptions.OnStateChange] or call
// [Client.SetOnStateChange] on the client of client.Realtime() before the first
// connect. The state is [State], the type of the Notification 2.0 client too
// (an alias of stream.State): [StateConnected] after the handshake and, after a
// reconnect, once the channels which were active have been answered again;
// [StateReconnecting] with the cause; [StateRejected] when the client stops for
// good; [StateClosed] after Close. The platform does not replay the events it
// published while the client reconnected: list what you need on
// [StateConnected] after [StateReconnecting]. A refused reconnect (401, 403 or
// 404) stops the client with an error for which errors.Is(err,
// [ErrHandshakeFailed]) is true and whose text names the HTTP status and the
// message of the platform.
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
