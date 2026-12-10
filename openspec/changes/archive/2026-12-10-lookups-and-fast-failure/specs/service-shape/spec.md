## MODIFIED Requirements

### Requirement: Ambiguous references have a typed error
When a reference to a user, tenant, binary, UI plugin or DTM asset matches more than one resource, the SDK SHALL return an error for which `errors.Is(err, core.ErrAmbiguous)` is true and `errors.As(err, &*core.AmbiguousError)` gives the resource kind, the reference and the matched ids. The error text SHALL be the text the SDK returns for this case today. In the lookup mode `api.NameLookupStrict` (the default), a `name:` or `query:` reference of the inventory family (managed objects, devices, device groups, agents, device profiles, smart groups, and the device references of the other services) and of the repository items (software, firmware, configuration) SHALL fail in the same way when it matches more than one object, with the ids of the first two matches; in the mode `api.NameLookupFirstMatch` it SHALL resolve to the first match the platform returns. The godoc of each `ByName` and `ByQuery` SHALL say so.

#### Scenario: Two users with a matching name
- **WHEN** a caller gets a user by a name that matches the users with ids `alice1` and `alice2` on the fake server
- **THEN** `errors.As` gives an `*core.AmbiguousError` with `Matches` `["alice1", "alice2"]`, `api.IsAmbiguous(err)` is true, and the error text is unchanged

#### Scenario: Two devices with the same name
- **WHEN** a caller gets `managedobjects.ByName("dev01")` and the fake server has two devices named `dev01` with ids 1 and 2
- **THEN** the result fails, `api.IsAmbiguous(err)` and `api.IsLookupError(err)` are true, `errors.As` gives an `*core.AmbiguousError` with `Matches` `["1", "2"]`, and the lookup request has `pageSize=2`

#### Scenario: First match on request
- **WHEN** the same call runs on a client with `ClientOptions.NameLookup = api.NameLookupFirstMatch`, or with `api.WithNameLookup(ctx, api.NameLookupFirstMatch)`
- **THEN** the result is device 1 with no error, and the lookup request has `pageSize=1`, as before

#### Scenario: Get or create with an ambiguous name
- **WHEN** a caller calls `client.Devices.GetOrCreate(ctx, "name:dev01", ...)` in the default mode with the two devices on the fake server
- **THEN** the result fails with `api.IsAmbiguous(err)` true, no POST is sent and `Meta["found"]` is not set

#### Scenario: Scoped and repository families
- **WHEN** the fake server has two device groups named `g`, two agents named `a` and two software items named `s`
- **THEN** `DeviceGroups.Get(ctx, "name:g")`, `Agents.Get(ctx, "name:a")` and `Repository.Software.Items.Get(ctx, "name:s")` each fail with `api.IsAmbiguous(err)` true in the default mode and return the first match with `NameLookupFirstMatch`

## ADDED Requirements

### Requirement: The name lookup mode is set on the client or the call
Package api SHALL define `NameLookup` with `NameLookupStrict` as its zero value and `NameLookupFirstMatch`. `ClientOptions.NameLookup` SHALL set the mode of every lookup of the client, and `api.WithNameLookup(ctx, mode)` SHALL set it for the calls made with that context and win over the client. The mode SHALL NOT change an `ext:` reference or an id. A dry run SHALL apply the mode, because reference lookups are sent in a dry run.

#### Scenario: Call wins over client
- **WHEN** a client has `NameLookup: api.NameLookupFirstMatch` and a caller resolves `name:dev01` with `api.WithNameLookup(ctx, api.NameLookupStrict)` while two devices have that name
- **THEN** the call fails with `api.IsAmbiguous(err)` true

#### Scenario: One match
- **WHEN** one device is named `dev02` and a caller resolves `name:dev02` in the default mode
- **THEN** one request is sent and the result is the id of that device
