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
// error or a 5xx response is retried. To stream a client that was created by
// the caller, call api/notification2.StreamClient before the caller connects
// it, so that no message which the platform sends at connect is dropped.
//
// A stream filters the messages by action with the constants of package stream:
// give stream.Options{Actions: []string{stream.ActionCreate}} to SubscribeStream
// of the Notification2 service of the client, and compare the Action of a message
// with stream.ActionCreate.
package notification2
