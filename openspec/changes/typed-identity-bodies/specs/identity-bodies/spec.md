## ADDED Requirements

### Requirement: Identity bodies have write types
Package model SHALL have `User`, `UserGroup`, `InventoryRole` and `InventoryPermission` with the platform's JSON keys and `omitempty` on every field, and `User.Enabled` SHALL be a `*bool`. A value of each type SHALL be accepted as the `Body` of the create and update options of its service.

#### Scenario: Create a user with a typed body
- **WHEN** a caller sends `client.Users.Create(ctx, users.CreateOptions{Body: model.User{UserName: "jdoe", Email: "jdoe@example.com", Enabled: &off}})` in a dry run, with `off := false`
- **THEN** the body is `{"userName":"jdoe","email":"jdoe@example.com","enabled":false}`

### Requirement: Users and user groups can be upserted
`Users.Upsert` and `UserGroups.Upsert` SHALL read the object, create it when the read is a not found result, update it with the body when a key that the body sets differs from the current object (a set `password` always counts), and send nothing more otherwise. `Meta["created"]` or `Meta["updated"]` SHALL be true for the action taken. Any other read error SHALL end the call with that error. In a dry run the read SHALL be sent and the create or update SHALL be a dry-run request.

#### Scenario: Create
- **WHEN** the fake server has no user `jdoe` and a caller upserts `jdoe` with `model.User{UserName: "jdoe", Email: "a@example.com"}`
- **THEN** a POST is sent and `Meta["created"]` is true

#### Scenario: Update only on a change
- **WHEN** user `jdoe` has email `a@example.com` and a caller upserts it twice, first with email `b@example.com` and then with the same body
- **THEN** the first call sends one PUT with `Meta["updated"]` true, and the second sends only the GET

#### Scenario: Group by name
- **WHEN** the fake server has a group `operators` and a caller upserts `name:operators` with `model.UserGroup{Name: "operators", Description: "new"}`
- **THEN** one PUT is sent to the id of the group
