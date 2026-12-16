// Package notification2 provides notification 2.0: manage subscriptions and
// tokens, and consume notifications as a typed stream. SubscribeStream creates
// the token and connects the websocket. Under api.WithDryRun the upgrade
// request is reported instead of connecting.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Notification2.
//
// Example, with a client and ctx in scope:
//
//	created := client.Notification2.Create(ctx, notification2.CreateOptions{
//		Context:      "mo",
//		Subscription: "alarms",
//		Source:       "12345",
//		SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarms"}},
//	})
//	fmt.Println(created.Err)
//
// # Do not read your own writes
//
// A service which writes items of the APIs it reads (for example it creates a
// summary event for every event it gets) gets its own writes back, and can
// loop. Give the subscription a SubscriptionFilter.TypeFilter that names the
// types you read, so the types you write are not delivered. TypeFilter is a
// type, or an "or" list of quoted types, for example
// "'c8y_Temperature' or 'c8y_Pressure'"; the platform allows no other operator.
// The example examples/microservice/notification2-microservice shows it.
//
//	notification2.SubscriptionFilter{
//		APIs:       []string{"events"},
//		TypeFilter: "c8y_Application_Event",
//	}
//
// A stream whose subscription the platform rejected ends with an error for
// which errors.Is(err, [ErrSubscriptionRejected]) is true, and a call on a
// closed client returns [ErrClientClosed]. Both names and [Client] are the
// ones of package pkg/c8y/notification2, so this package is the only import a
// caller needs. To see the state of the connection (connected, reconnecting,
// rejected, closed), set ConnectionOptions.OnStateChange in [ClientOptions] and
// compare the state with [StateConnected], [StateReconnecting],
// [StateRejected] and [StateClosed] of this package. [State] is the type of the
// realtime client too (an alias of stream.State), so one handler serves both. A
// reconnect which the platform refuses ends the client with an error that names
// the HTTP status and the platform message (the UpgradeError of package
// pkg/c8y/notification2 has them as fields).
//
// # One handler for both streams
//
// The messages of this package and of package api/realtime have the same two
// methods, RealtimeAction and GetJSONDoc, so one handler takes a message of
// either stream through a local interface:
//
//	type message interface {
//		RealtimeAction() string
//		GetJSONDoc() jsondoc.JSONDoc
//	}
//
//	func handle(m message) {
//		fmt.Println(m.RealtimeAction(), m.GetJSONDoc().Get("id"))
//	}
//
//	func run(n *notification2.MessageStream, r *stream.Stream[realtime.StreamData[jsondoc.JSONDoc]]) {
//		for m, err := range n.Items() {
//			if err != nil {
//				return
//			}
//			handle(m)
//		}
//		for m, err := range r.Items() {
//			if err != nil {
//				return
//			}
//			handle(m)
//		}
//	}
package notification2
