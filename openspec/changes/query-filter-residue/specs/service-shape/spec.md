## MODIFIED Requirements

### Requirement: A list does not send filters the platform ignores with a query
A `List`, `ListAll`, `Count` or `Find` method of the inventory family (devices, agents, managed objects, device groups, device profiles, smart groups) that sends a query (`q` or `query`) SHALL fold `Type`, `FragmentType` and `Owner` into that query and SHALL NOT send them as separate parameters, as `Devices.List` does. A filter that the live matrix test records as ignored together with `q` or `query`, and that the inventory query language cannot express, SHALL make the method fail with a validation error that names both fields, without a request. A filter that the matrix records as applied SHALL be sent as it is and SHALL be documented as applied in the godoc of its field. Without a query, the filters SHALL be sent as they are. The live matrix test SHALL measure every filter parameter of GET /inventory/managedObjects (`type`, `fragmentType`, `text`, `owner`, `onlyRoots`, `childDeviceId`, `childAdditionId`, `childAssetId`, `ids`) with `q` and with `query`, SHALL check each selective filter with a control request without a query, and SHALL assert every recorded outcome, so a change of platform behavior fails the test-live job. `TestAPISurfaceRules` SHALL fail when an options type with a query field and a filter field has no `inventoryfold` call in its package, unless it is a permanent exception.

#### Scenario: Agents by type with a query
- **WHEN** a caller uses `client.Agents.List(ctx, agents.ListOptions{Query: "$filter=(name eq 'a*')", Type: "myType"})` in a dry run
- **THEN** the request has a `q` whose filter requires both `name eq 'a*'` and `type eq 'myType'`, and the request has no `type` parameter

#### Scenario: Managed objects with a device query and a fragment
- **WHEN** a caller uses `client.ManagedObjects.List` with `DeviceQuery` and `FragmentType: "c8y_X"` set, in a dry run
- **THEN** the request's `q` contains `has(c8y_X)` and the request has no `fragmentType` parameter

#### Scenario: A filter that cannot be folded
- **WHEN** the matrix records that a filter P is ignored with `q`, and a caller sets P together with the query field of a `List` method
- **THEN** the method returns `op.StatusFailed` with an error naming P and the query field, and sends no request

#### Scenario: Find devices by type with a query
- **WHEN** a caller uses `client.Devices.Find(ctx, devices.FindOptions{Query: "$filter=(name eq 'a*')", Type: "myType", FragmentType: "c8y_X"})` in a dry run
- **THEN** the request has a `query` whose filter requires `name eq 'a*'`, `type eq 'myType'` and `has(c8y_X)`, and the request has no `type` or `fragmentType` parameter

#### Scenario: Find devices by ids with a query
- **WHEN** a caller uses `client.Devices.Find(ctx, devices.FindOptions{Query: "$filter=(name eq 'a*')", IDs: []string{"1", "2"}})`
- **THEN** `result.Status` is `op.StatusFailed`, `result.Err` names `IDs` and `Query`, and the fake server records no request

#### Scenario: Find devices without a query
- **WHEN** a caller uses `client.Devices.Find(ctx, devices.FindOptions{Type: "myType", IDs: []string{"1"}})` in a dry run
- **THEN** the request has the parameters `type=myType` and `ids=1` and no `query`, as before

#### Scenario: Device groups by fragment with a query
- **WHEN** a caller uses `client.DeviceGroups.List(ctx, devicegroups.ListOptions{Query: "$filter=(name eq 'g*')", FragmentType: "c8y_X"})` in a dry run
- **THEN** the request's `query` contains `has(c8y_X)` and the request has no `fragmentType` parameter; `client.DeviceProfiles.List` and `client.SmartGroups.List` do the same with `Type` and `FragmentType`

#### Scenario: Child filters follow the matrix
- **WHEN** a caller uses `client.ManagedObjects.List` with `Query` and `ChildAdditionID` (or `ChildAssetID`) set, in a dry run
- **THEN** the request is the one the recorded outcome calls for: the parameter is sent next to the query when the matrix records it as applied, it is a condition of the query when the matrix records a working fold, and otherwise the method fails with an error naming the field and `Query` and sends no request

#### Scenario: New options type that combines a query with a filter
- **WHEN** a contributor adds an options type with `Query string` tagged `url:"query"` and `Owner string` tagged `url:"owner"` to a public package and sends it with `httpcore.QueryParameters` without `inventoryfold`
- **THEN** `TestAPISurfaceRules` fails and names the type
