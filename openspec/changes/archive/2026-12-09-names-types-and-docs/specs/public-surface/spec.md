## MODIFIED Requirements

### Requirement: Package doc code compiles
The indented Go code blocks of every public package doc, and of the doc comments of exported functions, methods and types, SHALL type-check against the module when wrapped in a function body. The ```go blocks of README.md and docs/*.md (except docs/API_DESIGN.md and docs/proposals) that are not a complete `package main` program SHALL type-check the same way. `task check-docs` SHALL run this check, and CI SHALL run `task check-docs`. A block that is not Go SHALL start with the line `// not Go`.

#### Scenario: Unused variable in a snippet
- **WHEN** a package doc holds `for alarm, err := range result.Items() { fmt.Println(alarm.Text()) }`
- **THEN** `task check-docs` fails with the package and says that `err` is declared and not used

#### Scenario: A sequence of the wrong shape in a Markdown doc
- **WHEN** docs/V2.md holds `pipeline.ForEach(ctx, slices.Values(names), pipeline.Options{}, fn)`
- **THEN** `task check-docs` fails with docs/V2.md and the line, and says that `iter.Seq[string]` is not `iter.Seq2[string, error]`

#### Scenario: A method doc that names a missing field
- **WHEN** the doc comment of `pipeline.Batch` holds `client.Bulk.CreateAlarms(ctx, batch)`
- **THEN** `task check-docs` fails and names `client.Bulk`

## ADDED Requirements

### Requirement: Package names do not collide
No two public packages under pkg/c8y/api that a user of one service tree imports together SHALL have the same package name, and each package name SHALL be the last element of its import path. The user role and group packages SHALL be api/userroles/roleusers, api/userroles/rolegroups, api/usergroups/groupusers and api/userroles/inventoryroles.

#### Scenario: Users, roles and groups in one file
- **WHEN** a file imports api/users, api/usergroups, api/userroles/roleusers, api/userroles/rolegroups, api/usergroups/groupusers and api/userroles/inventoryroles without aliases
- **THEN** it compiles

### Requirement: Child lists say what their items hold
The godoc of `List` and `ListAll` of `childassets`, `childdevices` and `childadditions` SHALL say that each item is a reference whose `ID()`, `Name()` and `Self()` are always set and whose other fragments are not guaranteed, and SHALL show how to read the full objects.

#### Scenario: Live fields
- **WHEN** the live test `TestLive_ChildReferenceFields` assigns a device with the fragment `c8y_Hardware` to a group and lists the child assets of the group
- **THEN** the item has `ID()`, `Name()` and `Self()` of the device, the stored `c8y_Hardware` fragment is in the reference (the platform fills it), and the documented `bygroupid` query returns the full object

### Requirement: Measurement collections have typed items
`measurements.CreateManyOptions` SHALL have `Items []CreateOptions`, each built as `Create` builds its body, next to `Body`. Setting both SHALL fail before the request. The godoc SHALL say what a `*core.BatchError` with each `Applied` value means for a collection.

#### Scenario: Items and Body send the same request
- **WHEN** a caller uses `client.Measurements.CreateMany(dryCtx, measurements.CreateManyOptions{Items: items})` with two measurements, and again with `Body` set to the same two measurements as maps
- **THEN** both requests have the same body `{"measurements":[...]}`

#### Scenario: Both set
- **WHEN** a caller sets `Items` and `Body`
- **THEN** the call fails before any request with an error that names `Items` and `Body`

### Requirement: The dry-run log line is short
Without a dry-run handler, a dry-run request SHALL be logged at Info with its method and URL only; its redacted headers SHALL be logged at Debug.

#### Scenario: Info logger
- **WHEN** a client with an Info logger sends `client.Alarms.Create` in a dry run without a handler
- **THEN** the log has one Info line `DRY RUN` with `method` and `url` and no `headers` attribute
