// Package alarms covers alarms: create, query, update and delete alarms, and
// follow them in realtime with SubscribeStream. Create takes a typed device
// reference (an id, name:, ext: or query: reference) and Upsert de-duplicates
// on source, type and status.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Alarms.
//
// To read the alarms of a device group and its subgroups, see the section
// "Alarms and operations of a group tree" of docs/GROUP_TREES.md in the
// repository.
//
// Example, with a client and ctx in scope:
//
//	created := client.Alarms.Create(ctx, alarms.CreateOptions{
//		Source:   managedobjects.ByName("my-device"),
//		Type:     "example_HighTemperature",
//		Text:     "Temperature is too high",
//		Severity: types.AlarmSeverityMajor,
//	})
//	if created.Err != nil {
//		return created.Err
//	}
//	fmt.Println(created.Data.ID())
package alarms
