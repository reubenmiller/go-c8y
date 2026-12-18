## ADDED Requirements

### Requirement: Repository patches and binaries are stored as on the platform
The fake server SHALL store a firmware or software version and a patch created through `POST /inventory/managedObjects/{id}/childAdditions` as a child addition of the item, with the body as sent. Under `bygroupid(<item>)` it SHALL answer `type eq 'c8y_FirmwareBinary'`, `not(has(c8y_Patch))`, `has(c8y_Patch)`, `c8y_Patch.dependency eq '<version>'` and `c8y_Firmware.version eq '<version>'` with the sets that the live probe of go-c8y PR #336 (run 50333381792) recorded. An uploaded binary SHALL NOT be a child addition of the version or patch that links it by `url`, and a delete of the item with `forceCascade=true` SHALL leave the binary, as on the platform. docs/maintainers/FAKESERVER_COVERAGE.md SHALL cite the run.

#### Scenario: The probe's queries
- **WHEN** a test builds the probe tree on the fake server (firmware F, versions 1.0.0 with a file and 2.0.0 with a url, patch 1.0.1 with dependency 1.0.0 and a file) and lists `GET /inventory/managedObjects` with the query `$filter=bygroupid(<F>) and type eq 'c8y_FirmwareBinary'`, then with `and not(has(c8y_Patch))`, with `and has(c8y_Patch)`, with `and has(c8y_Patch) and c8y_Patch.dependency eq '9.9.9'`, and with `and c8y_Firmware.version eq '1.0.1' and not(has(c8y_Patch))`
- **THEN** the answers hold {patch, 1.0.0, 2.0.0}, {1.0.0, 2.0.0}, {patch}, {} and {}

#### Scenario: Binaries stay after a cascade delete
- **WHEN** the same test deletes F with `forceCascade=true`
- **THEN** the versions and the patch are gone, the two uploaded binaries are still listed by `client.Binaries.List`, and the child additions of the version 1.0.0 and of the patch were empty before the delete
