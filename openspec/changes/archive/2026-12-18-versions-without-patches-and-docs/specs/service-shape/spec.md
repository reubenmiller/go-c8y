## ADDED Requirements

### Requirement: Repository versions leave out patches
`firmwareversions` and `softwareversions` SHALL leave out every managed object with the fragment `c8y_Patch`. `List` and `ListAll` SHALL send `not(has(c8y_Patch))` right after the type term of their query, and the lookup of `ByVersion` and `ByVersionAndName` SHALL send the same query, so `Get`, `Update`, `Delete`, `ResolveID`, `GetOrCreate`, `Upsert` and `DeleteAndCreate` never match a patch. A caller's `Query` SHALL be added to the filter and SHALL NOT remove the patch term. The godoc of both packages, of `ListOptions` and of the reference functions SHALL say that patches are left out and that `firmwarepatches` reads the patches of a firmware.

#### Scenario: Firmware version list
- **WHEN** the fake server has a firmware F with versions 1.0.0 and 2.0.0 and a patch 1.0.1 (dependency 1.0.0), and a caller uses `client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: F})` and `ListAll` with page size 1
- **THEN** both return the two versions only, and the request's `query` is `$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and bygroupid(<F>) $orderby=c8y_Firmware.version,creationTime`

#### Scenario: Version filter
- **WHEN** a caller uses `client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: "12345", Version: "1.0.0"})` in a dry run
- **THEN** the request's `query` is `$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and (c8y_Firmware.version eq '1.0.0') and bygroupid(12345) $orderby=c8y_Firmware.version,creationTime`

#### Scenario: A version reference with the number of a patch
- **WHEN** the fake server has the firmware F of the first scenario and a caller uses `Get`, `Update` and `Delete` of `client.Repository.Firmware.Versions` with `firmwareversions.ByVersion("1.0.1", F)`, and `Get` with `firmwareversions.ByVersionAndName("1.0.1", <name of F>)`
- **THEN** each fails before its request with an error for which `errors.Is(err, core.ErrNotFound)` is true, and the patch 1.0.1 still exists unchanged

#### Scenario: Get or create by the number of a patch
- **WHEN** the fake server has the firmware F of the first scenario and a caller uses `client.Repository.Firmware.Versions.GetOrCreate(ctx, firmwareversions.ByVersion("1.0.1", F), firmwareversions.CreateVersionOptions{FirmwareID: F, Version: "1.0.1"})` twice
- **THEN** the first call creates a version 1.0.1 with `Status` `op.StatusCreated` and `Meta["found"] == false`, the second returns the same id with `Meta["found"] == true`, and the patch 1.0.1 is unchanged; `Upsert` with the same arguments on a fresh tree creates a version too

#### Scenario: A version and a patch with one number
- **WHEN** the fake server has a firmware with a version 1.0.1 and a patch 1.0.1, and a caller uses `client.Repository.Firmware.Versions.Get(ctx, firmwareversions.ByVersion("1.0.1", F), firmwareversions.GetOptions{})` with the default (strict) name lookup
- **THEN** the call returns the version, not an ambiguity error

#### Scenario: Software versions and a software patch
- **WHEN** the fake server has a software S with versions 1.0.0 and 2.0.0 and a software version 1.0.1 with `c8y_Patch: {dependency: "1.0.0"}`, and a caller uses `client.Repository.Software.Versions.List` with `SoftwareID: S`, `List` with empty options, and `Get` with `softwareversions.ByVersion("1.0.1", S)`
- **THEN** both lists leave out the 1.0.1 object, the list with empty options sends `$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch)) $orderby=c8y_Software.version,creationTime`, and `Get` fails with an error for which `errors.Is(err, core.ErrNotFound)` is true

### Requirement: The patch service returns only patches
`firmwarepatches` SHALL keep `has(c8y_Patch)` in the query of `List`, `ListAll` and of its references (`ByVersion`, `ByVersionAndName`, `ByVersionAndDependency`), so a firmware version is never returned as a patch.

#### Scenario: Patches of a firmware
- **WHEN** the fake server has the firmware F of "Firmware version list" and a caller uses `client.Repository.Firmware.Patches.List(ctx, firmwarepatches.ListOptions{FirmwareID: F})`
- **THEN** it returns the patch 1.0.1 only

#### Scenario: A patch reference with the number of a version
- **WHEN** a caller uses `client.Repository.Firmware.Patches.Get` with `firmwarepatches.ByVersion("1.0.0", F)`, with `firmwarepatches.ByVersion("1.0.1", F)`, with `firmwarepatches.ByVersionAndDependency("1.0.1", "1.0.0", F)` and with `firmwarepatches.ByVersionAndDependency("1.0.1", "9.9.9", F)`
- **THEN** the first and the last fail with an error for which `errors.Is(err, core.ErrNotFound)` is true, and the other two return the patch 1.0.1
