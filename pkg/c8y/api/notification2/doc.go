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
// # Subscribe to a group
//
// A subscription of the context mo on a device group delivers different items
// per API. Checked live (run 50282116952 of 2026-12-18, a group G with a
// subgroup S, a device D in S and a device E directly in G):
//
//   - alarmsWithChildren and eventsWithChildren deliver the items of G, S, E
//     and D, so the whole tree, including the nested subgroup and its device.
//   - alarms, events and measurements deliver the items of G itself only. There
//     is no measurements variant with children.
//   - managedobjects delivers the changes of G itself only.
//   - operations delivered nothing for G, S, E or D.
//
// For the APIs without a children variant, subscribe once per device (Source is
// the device id, and a token of one name consumes all subscriptions of that
// name), or use a subscription of the context tenant and keep the items whose
// source is a member of the group (read the source id with [DescriptionSource],
// or for a CREATE or UPDATE from source.id of the payload).
//
//	created := client.Notification2.Create(ctx, notification2.CreateOptions{
//		Context:            "mo",
//		Subscription:       "group-alarms",
//		Source:             "12345", // the group
//		SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarmsWithChildren"}},
//	})
//	fmt.Println(created.Err)
//
// # What a message looks like
//
// Each message has three header lines and the payload. The identifier is a
// unique, rising string that the consumer sends back to acknowledge. The
// description is "/<tenant>/<api>/<sourceId>", for example
// /t12345/alarms/391020227 ([DescriptionSource] splits it). The action is
// CREATE, UPDATE or DELETE. The payload of a CREATE or UPDATE is the JSON of the
// item. The payload of a DELETE is not JSON (a Java object string), so do not
// parse it. A managed object which is created is not seen by a subscription on
// that object (the first message is an UPDATE).
//
// The payload of an alarm UPDATE has source.id and source.self but no
// source.name. The payload of an alarm CREATE, of an event CREATE and of an
// event UPDATE has source.name (checked live, run 50282116952). To get the name
// of the source of an alarm UPDATE, keep it from the CREATE or read the managed
// object from the inventory.
//
// # A long-running consumer in a microservice
//
// For a consumer which must run for days, use microservice.SubscribeNotifications
// of package github.com/reubenmiller/go-c8y/v2/pkg/microservice and not a bare
// stream. It reconnects with a fresh token and a back-off, creates the
// subscription again when NotificationOptions.Subscription is set, and
// acknowledges a message after the handler returns nil. A multi-tenant service
// starts one call per tenant in WatchSubscriptions. A service with one tenant
// (C8Y_MICROSERVICE_ISOLATION=PER_TENANT) gets its tenant from C8Y_TENANT,
// C8Y_USER and C8Y_PASSWORD: after Bootstrap, GetServiceUser("") returns its
// one service user, whose Tenant is the tenant to pass.
//
// # Deleted subscriptions and expired tokens
//
// Checked live (run 50282116952):
//
//   - Deleting a subscription while a consumer is connected does not close the
//     socket. It stays open, and nothing more arrives. The stream goes quiet, it
//     does not end. A service that must notice the deletion has to compare its
//     subscriptions with the platform (list them now and then) and connect again.
//   - A token request for the name of a deleted subscription still answers a
//     token, and the token still upgrades. Only one consumer per subscriber may
//     be connected: a second upgrade answers 409 ("Exclusive consumer is already
//     connected").
//   - A token cannot be used to connect after its expiry (401, no clock skew),
//     but a socket that is already open keeps working past it. The client
//     renews a token which expires within 5 seconds before it connects.
//   - TypeFilter accepts one type, quoted or not, or two or more types joined
//     with "or" (single or double quotes, or no quotes). "and" is refused with
//     422. A "*" wildcard such as "c8y_*" is accepted.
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
