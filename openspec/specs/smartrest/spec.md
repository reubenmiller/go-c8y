# smartrest Specification

## Purpose
Package `pkg/c8y/smartrest` writes, reads and checks SmartREST rows with a catalog of the static templates, without network access. Applied by the archived change add-mqtt-and-smartrest.
## Requirements
### Requirement: SmartREST rows are written with the quoting of their direction
Package `pkg/c8y/smartrest` SHALL write rows from a device to the platform with normal CSV quoting (a quote is doubled, a backslash is an ordinary character), and rows from the platform to a device with the platform's quoting (`\"` for a quote, no escaping of a backslash). The direction SHALL come from the catalog; an unknown template SHALL be written as a row of a device. `Encode` SHALL drop trailing empty fields and join rows with a line feed.

#### Scenario: A quote in a device message
- **WHEN** `smartrest.Encode(smartrest.Row("400", "c8y_Test", "say \"hi\", ok"))` is called
- **THEN** the result is `400,c8y_Test,"say ""hi"", ok"`

#### Scenario: A quote in an operation
- **WHEN** `smartrest.Encode(smartrest.Row("511", "dev01", "say \"hi\", ok"))` is called
- **THEN** the result is `511,dev01,"say \"hi\", ok"`

#### Scenario: Values of Go types
- **WHEN** `smartrest.Row("200", "c8y_Water", "level", 0.0000001, nil, nil)` is encoded
- **THEN** the result is `200,c8y_Water,level,0.0000001`, without an exponent and without trailing commas

### Requirement: Received rows are parsed as the platform writes them
`Parse` SHALL return every row of a payload in order, read `\"` inside quotes as a quote except where the quote is the last character of the row, keep single backslashes, and read the text of the error rows 40, 41 and 50 as one field although it has commas. Input that ends inside a quoted field of a device row SHALL be an error for which `errors.Is(err, smartrest.ErrUnclosedQuote)` is true, and no input SHALL cause a panic.

#### Scenario: Several pending operations in one message
- **WHEN** the payload is `510,dev01` and `511,dev01,ls` separated by a line feed
- **THEN** `Parse` returns two records, with the names `restart` and `command`, and `Field("command")` of the second is `ls`

#### Scenario: A value that ends in a backslash
- **WHEN** the payload is `511,dev01,"ends with quote \"x\" \"`
- **THEN** `Field("command")` is `ends with quote "x" \`

#### Scenario: An error text with commas
- **WHEN** the payload is `41,200,requires '3' values: fragment, series, value`
- **THEN** `Field("template")` is `200` and `Field("message")` is `requires '3' values: fragment, series, value`

#### Scenario: Round trip
- **WHEN** the fuzz test encodes and parses rows with quotes, commas, line breaks, backslashes and non-ASCII text
- **THEN** the values are the same, except for a downstream field that ends in a backslash before another field

### Requirement: The static templates are in a catalog
`Templates` and `LookupTemplate` SHALL return the static templates of the platform with number, name, direction, fields (name, type, required, repeated, default) and the number of the reply, as listed in the design. The catalog SHALL need no parsing at start, SHALL not use the network, and a caller SHALL not be able to change it.

#### Scenario: Look up by name or number
- **WHEN** `LookupTemplate("criticalAlarm")`, `LookupTemplate("CRITICALALARM")` and `LookupTemplate("301")` are called
- **THEN** all three return the template 301 with the fields `type` (required), `text` and `time`

#### Scenario: The examples are valid
- **WHEN** the offline test reads the example of every template
- **THEN** each one passes `Check`, and encoding the parsed example gives the example again

### Requirement: A row can be checked before it is sent
`Record.Check` SHALL report an unknown template with `ErrUnknownTemplate`, and otherwise name every missing required field, wrong value type and surplus value of the row in one error. `Row`, `Encode` and `Message` SHALL not check, so that own templates can be sent.

#### Scenario: Missing and wrong values
- **WHEN** `smartrest.Row("200", "c8y_Water", "", "abc").Check()` is called
- **THEN** the error names the missing field `series` and says that `value` is not a number

#### Scenario: Signal strength without values
- **WHEN** `smartrest.Row("210").Check()` is called
- **THEN** the error says that `rssi` or `ber` is required

### Requirement: A record is readable JSON
A `Record` SHALL marshal to an object with `id`, `name` and its fields under their catalog names, with numbers and booleans typed, empty optional fields left out, repeated fields as arrays, repeated groups as arrays of objects, surplus values in `extra`, and the values of an unknown template in `values`.

#### Scenario: A software update
- **WHEN** `528,dev01,app,1.0,url1,install,tool,2.0,,delete` is parsed and marshaled
- **THEN** the JSON has `"name":"updateSoftware"`, `"device":"dev01"` and `software` with two objects, where the second has no `url`

### Requirement: Common messages have functions
The package SHALL have one function for each of the 13 messages in the design, and `Message` SHALL return an `mqttmsg.Message` for the topic `s/us` that `mqtt.Conn.Publish` accepts. The package SHALL not import an MQTT library or the api package.

#### Scenario: Send two rows
- **WHEN** `smartrest.Message(smartrest.Temperature(25), smartrest.CriticalAlarm("c8y_Overheat", "Too hot, stop"))` is called
- **THEN** the topic is `s/us` and the payload is `211,25` and `301,c8y_Overheat,"Too hot, stop"` separated by a line feed

#### Scenario: Light imports
- **WHEN** the offline test lists the dependencies of `pkg/c8y/smartrest`
- **THEN** there is no `eclipse/paho` module and no `pkg/c8y/api` package except `api/types` in the list

