## MODIFIED Requirements

### Requirement: Ambiguous references have a typed error
When a reference to a user, tenant, binary, UI plugin or DTM asset matches more than one resource, the SDK SHALL return an error for which `errors.Is(err, core.ErrAmbiguous)` is true and `errors.As(err, &*core.AmbiguousError)` gives the resource kind, the reference and the matched ids. The error text SHALL be the text the SDK returns for this case today. A `name:` or `query:` reference of the inventory family (managed objects, devices, device groups, agents, device profiles, smart groups) SHALL resolve to the first match the platform returns, and the godoc of each `ByName` SHALL say so.

#### Scenario: Two users with a matching name
- **WHEN** a caller gets a user by a name that matches the users with ids `alice1` and `alice2` on the fake server
- **THEN** `errors.As` gives an `*core.AmbiguousError` with `Matches` `["alice1", "alice2"]`, `api.IsAmbiguous(err)` is true, and the error text is unchanged

#### Scenario: Two devices with the same name
- **WHEN** a caller gets `managedobjects.ByName("dev01")` and the fake server has two devices named `dev01` with ids 1 and 2
- **THEN** the result is the device the platform lists first, with no error
