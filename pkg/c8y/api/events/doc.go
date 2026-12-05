// Package events covers events: create, query, update and delete events, with
// binaries attached to an event (client.Events.Binaries), and follow events in
// realtime with SubscribeStream.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Events.
//
// Example, with a client and ctx in scope:
//
//	created := client.Events.Create(ctx, events.CreateOptions{
//		Source: managedobjects.ByName("my-device"),
//		Type:   "example_DoorOpened",
//		Text:   "Door opened",
//	})
//	fmt.Println(created.Data.ID(), created.Err)
package events
