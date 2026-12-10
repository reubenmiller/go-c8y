## ADDED Requirements

### Requirement: Measurement values go into the options as built
`measurements.CreateOptions` SHALL have `Values []model.MeasurementFragment`. Each value SHALL be merged into the body under its key after `Fragments`, so a value wins over a fragment with the same key. The items of `CreateManyOptions` SHALL take it too.

#### Scenario: A slice of values
- **WHEN** a caller builds `vals := []model.MeasurementFragment{model.MeasurementValue("c8y_Temperature", "T", 21.5, "C"), model.Series("c8y_Power").Value("L1", 1.2, "kW")}` and creates a measurement with `measurements.CreateOptions{Source: "1", Type: "t", Time: now, Values: vals}` in a dry run
- **THEN** the code compiles without a conversion, and the body has `c8y_Temperature.T` with value 21.5 and unit C and `c8y_Power.L1` with value 1.2 and unit kW

#### Scenario: Values win over fragments
- **WHEN** a caller sets `Fragments: []model.Fragment{model.Frag("c8y_Temperature", map[string]any{"T": map[string]any{"value": 1}})}` and `Values` with `model.MeasurementValue("c8y_Temperature", "T", 2, "C")`
- **THEN** the body has `c8y_Temperature.T.value` 2

#### Scenario: Collection items
- **WHEN** a caller sends `CreateManyOptions{Items: []measurements.CreateOptions{{Source: "1", Type: "t", Time: now, Values: vals}}}` in a dry run
- **THEN** the collection item has the two fragments

## MODIFIED Requirements

### Requirement: The dry-run log line is short
Without a dry-run handler, a dry-run request SHALL be logged at Debug with its method and URL only, and its redacted headers SHALL be logged at Debug in a second record. A dry-run subscribe without a handler SHALL be logged at Debug. Nothing of a dry run SHALL be logged at Info.

#### Scenario: Info logger
- **WHEN** a client with an Info logger sends `client.Alarms.Create` in a dry run without a handler
- **THEN** the log has no record

#### Scenario: Debug logger
- **WHEN** the same call runs with a Debug logger
- **THEN** the log has one Debug record `DRY RUN` with `method` and `url` and no `headers` attribute, and one Debug record `DRY RUN headers`

### Requirement: Child lists say what their items hold
The godoc of `List` and `ListAll` of `childassets`, `childdevices` and `childadditions` SHALL say that each item is a reference whose `ID()`, `Name()` and `Self()` are always set and whose other fragments are not guaranteed, and SHALL show how to read the full objects. The `bygroupid` recipe SHALL say that the query returns the direct children of the object (child assets, child additions and child devices) and not their children, and how to keep only the devices.

#### Scenario: Live fields
- **WHEN** the live test `TestLive_ChildReferenceFields` assigns a device with the fragment `c8y_Hardware` to a group and lists the child assets of the group
- **THEN** the item has `ID()`, `Name()` and `Self()` of the device, the stored `c8y_Hardware` fragment is in the reference (the platform fills it), and the documented `bygroupid` query returns the full object

#### Scenario: Scope of the recipe
- **WHEN** the live test `TestLive_ByGroupIDScope` builds group G with subgroup S, device d1 and addition addG, puts device d2 and addition addS in S and child device cd under d1, and lists `bygroupid(G)`, `bygroupid(S)` and `bygroupid(d1)`
- **THEN** the results are {S, d1, addG}, {d2, addS} and {cd}, as the package doc says

### Requirement: Child assignment takes a typed child id
The `Assign` calls of childassets, childdevices and childadditions SHALL take the child id as a typed option and SHALL fail before the request when it is empty.

#### Scenario: Typed id
- **WHEN** a caller assigns a child with `AssignOptions{ChildID: "42"}`
- **THEN** the request body is `{"managedObject":{"id":"42"}}`, and an empty `ChildID` fails without a request

### Requirement: A dry-run create is obvious
In a dry run, a create SHALL return a value whose id is `core.DryRunID`, and `Result.DryRun` SHALL be true.

#### Scenario: Dry-run create
- **WHEN** a caller creates a managed object with `api.WithDryRun(ctx, true)`
- **THEN** `result.DryRun` is true and `result.Value.ID()` is `core.DryRunID`
