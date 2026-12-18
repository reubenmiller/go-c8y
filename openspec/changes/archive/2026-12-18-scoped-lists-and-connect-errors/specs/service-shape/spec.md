## MODIFIED Requirements

### Requirement: A list does not send filters the platform ignores with a query
A `List`, `ListAll`, `Count` or `Find` method of the inventory family (devices, agents, managed objects, device groups, device profiles, smart groups) that sends a query (`q` or `query`) SHALL fold `Type`, `FragmentType` and `Owner` into that query and SHALL NOT send them as separate parameters, as `Devices.List` does. A filter that the live matrix test records as ignored together with `q` or `query`, and that the inventory query language cannot express, SHALL make the method fail with a validation error that names both fields, without a request. A filter that the matrix records as applied SHALL be sent as it is and SHALL be documented as applied in the godoc of its field. Without a query, the filters SHALL be sent as they are; the lists of `devicegroups`, `agents`, `smartgroups` and `deviceprofiles` always send one (requirement "Typed inventory lists are scoped by default"). The live matrix test SHALL measure every filter parameter of GET /inventory/managedObjects (`type`, `fragmentType`, `text`, `owner`, `onlyRoots`, `childDeviceId`, `childAdditionId`, `childAssetId`, `ids`) with `q` and with `query`, SHALL check each selective filter with a control request without a query, and SHALL assert every recorded outcome, so a change of platform behavior fails the test-live job. `TestAPISurfaceRules` SHALL fail when an options type with a query field and a filter field has no `inventoryfold` call in its package, unless it is a permanent exception.

#### Scenario: Agents by type with a query
- **WHEN** a caller uses `client.Agents.List(ctx, agents.ListOptions{Query: "$filter=(name eq 'a*')", Type: "myType"})` in a dry run
- **THEN** the request has a `query` whose filter requires both `name eq 'a*'` and `type eq 'myType'`, and the request has neither a `type` nor a `q` parameter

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

### Requirement: Get or create in the inventory family
`agents`, `devicegroups`, `deviceprofiles` and `smartgroups` SHALL have `GetOrCreate(ctx, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject]`. The lookup SHALL use the service's scoped resolver, so `name:` and `query:` only find managed objects of that family. `Agents.GetOrCreate` SHALL also take an `ext:` reference and handle it as `Devices.GetOrCreate` does: the external id is looked up, and when it is not found the managed object is created with `c8y_IsDevice` and `com_cumulocity_model_Agent` and the external id is bound to it; the object an external id names is returned as it is. When the lookup finds nothing, the managed object SHALL be created with the defaults of the service's `Create`. The result SHALL have `Meta["found"]` and `Status` Created when it was created, as `managedobjects.GetOrCreate` does. Every get-or-create (these four, `devices`, `managedobjects` and the repository services) SHALL create only when the lookup result is a not-found; any other lookup error SHALL end the call with that error, with the reference in its text, and SHALL NOT create.

#### Scenario: Group created once
- **WHEN** a caller uses `client.DeviceGroups.GetOrCreate(ctx, devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})` twice against a fake server with no group
- **THEN** the first call sends the scoped lookup and one `POST /inventory/managedObjects` with `c8y_IsDeviceGroup` and the type `c8y_DeviceGroup`, and the second call sends the scoped lookup and a `GET` of the found group, no `POST`, and returns the same id

#### Scenario: A name used by another family
- **WHEN** the fake server has a device named `Plant A` and a caller uses `client.DeviceGroups.GetOrCreate` with `name:Plant A`
- **THEN** a device group is created; the device is not returned

#### Scenario: Agent by external id
- **WHEN** a caller uses `client.Agents.GetOrCreate(ctx, "ext:c8y_Serial:A1", agents.CreateOptions{Name: "A1"})` twice against a fake server without that external id
- **THEN** the first call sends the identity GET and one POST whose body has `c8y_IsDevice` and `com_cumulocity_model_Agent`, the external id `c8y_Serial` `A1` is bound to the new object and the result has `Status` `op.StatusCreated`; the second call returns the same id with `Meta["found"] == true` and sends no POST

#### Scenario: External id on the other family services
- **WHEN** a caller uses `client.DeviceGroups.GetOrCreate(ctx, "ext:c8y_Serial:G1", devicegroups.CreateOptions{})`
- **THEN** the call fails before any request with the error of the device group resolver, as `client.DeviceGroups.Get` does

#### Scenario: Lookup fails with a server error
- **WHEN** the identity GET of `client.Devices.GetOrCreate(ctx, "ext:c8y_Serial:SN-1", ...)` gets 500
- **THEN** the result has the 500 error, its text contains `ext:c8y_Serial:SN-1`, and the fake server records no POST

#### Scenario: Dry run of an existing group
- **WHEN** the fake server has the group `Plant A` and a caller uses `client.DeviceGroups.GetOrCreate(api.WithDryRun(ctx, true), devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})`
- **THEN** the fake server records the scoped lookup and the GET of the group and no POST, and the result has the group's id with `Meta["found"] == true`

## ADDED Requirements

### Requirement: Typed inventory lists are scoped by default
`List` and `ListAll` of `devicegroups`, `agents`, `smartgroups` and `deviceprofiles` SHALL send the scope of the service as the query when `ListOptions.Query` is empty: `devicegroups.ScopeToGroups("")`, `agents.ScopeToAgents("")`, `smartgroups.ScopeToSmartGroups("")` and `deviceprofiles.ScopeToDeviceProfiles("")`, with `Type` and `FragmentType` folded into it. A non-empty `Query` SHALL be sent as it is. All four services SHALL send the query as the `query` parameter, the name lookups included. The godoc of each package and of each `ListOptions.Query` SHALL say what an empty query lists and that a caller's own query is not scoped.

#### Scenario: Device groups with empty options
- **WHEN** a caller uses `client.DeviceGroups.List(ctx, devicegroups.ListOptions{})` and `ListAll` against the fake server with its seed data, one device group and one device
- **THEN** `List` sends `query=$filter=has(c8y_IsDeviceGroup)&withChildren=false`, `ListAll` sends `pageSize=2000&query=$filter=(_id gt '0' and (has(c8y_IsDeviceGroup))) $orderby=_id asc&withChildren=false`, and both return the group only

#### Scenario: The other three with empty options
- **WHEN** a caller uses `List` with empty options of `client.Agents`, `client.SmartGroups` and `client.DeviceProfiles`
- **THEN** the requests have `query=$filter=has(com_cumulocity_model_Agent)`, `query=$filter=type eq 'c8y_DynamicGroup'` and `query=$filter=type eq 'c8y_Profile'`, no `q`, and each returns only objects of its kind

#### Scenario: Type without a query
- **WHEN** a caller uses `client.DeviceGroups.List(ctx, devicegroups.ListOptions{Type: devicegroups.TypeDeviceSubGroup})`
- **THEN** the request has `query=$filter=(has(c8y_IsDeviceGroup)) and (type eq 'c8y_DeviceSubgroup')` and no `type` parameter

#### Scenario: A caller's own query
- **WHEN** a caller uses `client.DeviceGroups.ListAll(ctx, devicegroups.ListOptions{Query: "$filter=(has(c8y_IsDeviceGroup)) $orderby=name"})`
- **THEN** the request's `query` is that query unchanged, as go-c8y-cli sends it

#### Scenario: An agent that is not a device
- **WHEN** the fake server has an object with `com_cumulocity_model_Agent` and without `c8y_IsDevice` named `svc-agent`, and a caller uses `client.Agents.ListAll` with empty options and `client.Agents.Get(ctx, agents.ByName("svc-agent"), agents.GetOptions{})`
- **THEN** both requests use `query`, the list has the object, and the lookup returns it

### Requirement: The Notification 2.0 subscription source is a reference
`notification2.CreateOptions.Source` SHALL be a `string` reference (an id, `name:`, `ext:` or `query:`). When it is set, `Notification2.Create` SHALL resolve it with the device resolver and send `"source": {"id": "<id>"}`, over a `source` of `Body`. Without it, the `source.id` of `Body` SHALL be resolved as today.

#### Scenario: Source by name
- **WHEN** the fake server has the device `dev01` with id 12 and a caller uses `client.Notification2.Create(ctx, notification2.CreateOptions{Subscription: "s1", Context: "mo", Source: "name:dev01", SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarms"}}})`
- **THEN** the POST body has `"source":{"id":"12"}`

#### Scenario: Source by id in a dry run
- **WHEN** a caller uses the same call with `Source: "12"` under `api.WithDryRun`
- **THEN** the dry-run request body has `"source":{"id":"12"}` and no lookup is sent
