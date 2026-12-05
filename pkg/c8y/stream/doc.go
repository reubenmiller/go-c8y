// Package stream is the one stream type of the realtime and Notification 2.0
// subscriptions: [Stream] with the methods Items, Err, Close and Documents, and
// the [Options] which a SubscribeStream method takes to filter and limit it.
//
// A stream ends with a cause. Close by the consumer ends Items without an
// error, a cancelled context ends it with the error of the context, and a
// client which stopped for good (for example a rejected handshake) ends it with
// the error of the client. Items yields that error once, then ends, and Err
// returns it. Close never waits for the consumer, is idempotent and safe to
// call from any goroutine.
//
// Streams are created by the SubscribeStream methods of the services (for
// example client.Alarms.SubscribeStream). The package has no dependency on the
// realtime or the Notification 2.0 client: they build a stream with [New] and
// a [Source] made by [Chan].
package stream
