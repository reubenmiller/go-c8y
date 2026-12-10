## Context

- Checked on go-c8y origin/v2 at 5fee4e23. Options with `Body any`: users/api.go:218-262, usergroups/api.go:193-209, userroles/inventoryroles/api.go:105-108 and :144-147. Read models: jsonmodels/user.go, user_group.go, role.go (gjson wrappers). Upsert rule of the repository families: softwareitems/api.go:434-450, firmwareitems/api.go:525-540, configuration/api.go:661-680.
- Round 8 decided: typed bodies after v2.0.0 (Q5 a); child list items stay references; get-or-create creates only on not found and reads in a dry run (PR 8c).

## Goals / Non-Goals

**Goals:** a typed body that the compiler checks; a one-call "make it so" for users and groups; no new option field and no breaking change.

**Non-Goals:** typed bodies for global roles (`userroles` has no create); generated write types for every OAS model (roadmap, generated accessors); membership sync (add and remove group members) in Upsert.

## Decisions

### D1 Write types in package model
- `model.User`, `model.UserGroup`, `model.InventoryRole`, `model.InventoryPermission`, with JSON tags as the platform keys and `omitempty` on every field; `Enabled *bool` so that false is sent.
- They go into `Body` (`users.CreateOptions{Body: model.User{...}}`). A field on the options (`User *model.User`) was considered and not taken: it adds a second way to set the body and a rule for both being set.
- The godoc of `Create` and `Update` shows the typed form first and keeps the key list for maps.

### D2 Upsert
- `Users.Upsert(ctx, userName string, opt users.UpsertOptions) op.Result[jsonmodels.User]` with `UpsertOptions{Tenant string; Body any}`. The user name is the id of a user, so the reference is the name itself (no `name:` scheme). `Body` must set `userName` to the same name, or the call fails before a request.
- `UserGroups.Upsert(ctx, ref string, opt usergroups.UpsertOptions)` with the usergroups reference rules (`name:` or id); the name lookup follows the lookup mode of round 9 (change lookups-and-fast-failure).
- Rule: get; on not found create; else compare each key of the marshalled body with the current object and update with the body only if one differs; `password` is never compared and always counts as a change when set (it cannot be read). `Meta["created"]` or `Meta["updated"]` is true for the action taken.
- In a dry run the get is sent for real and the create or update is a dry-run request (the round 8 rule).

### D3 GetOrCreate
- `Users.GetOrCreate(ctx, userName, opt users.CreateOptions)` and `UserGroups.GetOrCreate(ctx, ref, opt usergroups.CreateOptions)` with `op.GetOrCreateR`, as the repository families.

## Risks / Trade-offs

- [The compare sees a server-side default as a difference, for example `enabled` missing in the read] -> only keys that the body sets are compared; a key missing in the read counts as a difference, which costs one update, not a wrong result.
- [The password is sent on every Upsert that sets it] -> documented; leave it out after the first run.

## Compile cost

Three structs; two `GetOrCreate` and two `Upsert` instantiations of the existing helpers. Measured with `TestCompiledFunctionBudget` when scheduled; the budget must not be raised for it.

## Test strategy

Offline against the fake server: the JSON of each type (omitempty, `enabled: false`); Upsert creates, updates on a changed key, skips when equal, updates when a password is set; dry run sends the get only; GetOrCreate creates only on not found.
