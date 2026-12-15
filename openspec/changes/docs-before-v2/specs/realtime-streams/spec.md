## ADDED Requirements

### Requirement: The source of a Notification 2.0 message can be read
After the live check L1 confirms that the second header line of a message names the tenant, the API and the source id (docs-before-v2, design.md D9), `notification2.DescriptionSource(description string) (api, sourceID string, ok bool)` SHALL return the API and the source id of a `Description`, and `ok` false for any other text. `api/notification2` SHALL re-export it. The godoc of `StreamData.Description` and `Message.Description` SHALL show the format L1 recorded. Without that confirmation the function SHALL NOT be added, and docs/ROADMAP_AFTER_V2.md SHALL list it.

#### Scenario: An alarm of a device
- **WHEN** a test calls `DescriptionSource` with the description that L1 recorded for an alarm of device 12345
- **THEN** it returns `"alarms"`, `"12345"` and `true`

#### Scenario: Other text
- **WHEN** a test calls `DescriptionSource("")` and `DescriptionSource("not a path")`
- **THEN** both return `ok` false
