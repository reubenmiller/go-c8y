// Package notification2 is the websocket consumer of Cumulocity notification
// 2.0 subscriptions. The service api.Client.Notification2 creates tokens and
// clients; its SubscribeStream returns a stream of messages.
//
// A client created by the service connects with the settings of the API client
// (TLS, proxy, request middleware, extra headers) through SetConnector, and
// respects dry run: ConnectContext returns an error matching wsdial.ErrDryRun
// without connecting, and DryRunStream turns it into a skipped result with a
// stream which ends immediately. The token in the URL authenticates the
// connection, so no Authorization header is sent and the token is redacted in
// dry-run output.
//
// A client reconnects with a back-off after a lost connection. It stops for
// good when the platform rejects the subscription (a websocket upgrade answered
// with a 4xx status other than 408 and 429, or a failed token renewal that wraps
// ErrSubscriptionRejected): Client.Err returns the error, Client.Done is closed
// and a stream yields the error once. A network error, a timeout, a certificate
// error or a 5xx response is retried. To use a client that was created and
// connected by the caller, stream it with api/notification2.StreamClient.
//
// A stream filters the messages by action with the constants of package stream:
//
//	client.Notification2.SubscribeStream(ctx, notification2.SubscribeStreamOptions{
//		Options: stream.Options{Actions: []string{stream.ActionCreate}},
//	})
//	msg.Action == stream.ActionCreate
package notification2
