// Package smartrest reads and writes SmartREST, the CSV protocol which
// Cumulocity devices speak over MQTT, and holds a catalog of the static
// templates. It does not use the network. Publish what [Message] returns with
// an MQTT client.
//
// # Rows
//
// A [Record] is one row: a template ID and its values. [Row] builds one from
// Go values, [Encode] writes rows, [Parse] reads them, and there are functions
// for the common messages, for example [Temperature]:
//
//	msg := smartrest.Message(
//		smartrest.Temperature(25),
//		smartrest.CriticalAlarm("c8y_Overheat", "Too hot, stop"),
//		smartrest.Row("200", "c8y_Water", "level", 3.2, "m"),
//	)
//	fmt.Printf("%s\n%s\n", msg.Topic, msg.Payload)
//
// # Quoting
//
// The two directions have different quoting rules, and the catalog picks the
// rule of a template.
//
//   - From a device to the platform (s/us) it is normal CSV: a quote is
//     doubled ("say ""hi""") and a backslash is an ordinary character.
//   - From the platform to a device (s/ds) a quote is written as \" and a
//     backslash is not escaped.
//
// A template which is not in the catalog (an own template) is written with the
// rule of a device and read with the rule of the platform.
//
// # Limits
//
// The platform does not escape a backslash, so some received rows cannot be
// read safely: a quoted value which ends in a backslash and is followed by
// another value, and a value with a quote followed by a line break, three or
// more digits and a comma, which looks like the end of a row. Both are
// reported as they are read, which is not what the platform meant, or as
// [ErrUnclosedQuote]. For the same reason an own template which this package
// wrote with a backslash before a quote is not read back unchanged.
//
// # The catalog
//
// [Templates] and [LookupTemplate] describe each static template: its number,
// name, direction and fields. [Record.Check] compares a row with the catalog
// before it is sent. Nothing checks a row by itself, so that templates which
// the catalog does not know can be sent.
package smartrest
