## Why

**After v2.0.0.** This change is designed now and scheduled after v2.0.0 (round 8, Q5 of names-types-and-docs, answered (a) on 2026-12-09: typed bodies come after v2.0.0, the godoc lists the JSON keys now). Every part of it is additive, so it can ship in a v2 minor release.

In the round 8 re-run, tenant-as-code (8/10) wrote users, user groups and inventory roles as maps and kept its own identity maps to compare the wanted state with the tenant. Two things keep it there:

1. **No typed bodies.** `users.CreateOptions` and `UpdateOptions` hold `Tenant` and `Body any` only (pkg/c8y/api/users/api.go:218-262); `usergroups.CreateOptions` the same (usergroups/api.go:193-209); inventory roles `Body any` (userroles/inventoryroles/api.go:105-108, :144-147). The godoc lists the JSON keys (users/api.go:226-248), so a map works, but a typo in a key is found by the platform, not the compiler. There is no `model.User` or `model.UserGroup` write type (pkg/c8y/api/model has `UserRole` and `UserRoleReference` only, model/userroles.go).
2. **No Upsert.** The repository families have `GetOrCreate` and `Upsert` (for example softwareitems/api.go:434-450); users and user groups have neither, so tenant-as-code wrote get, compare and update by hand.

It is an openspec change, not only a roadmap entry, because its shape needs decisions that a later implementer should not guess: the names of the write types, which keys an `Upsert` compares, and how the user name (the id of a user) works as a reference.

## What Changes

- Write types in package model: `model.User` (`userName`, `password`, `sendPasswordResetEmail`, `email`, `firstName`, `lastName`, `phone`, `displayName`, `enabled` as `*bool`, `customProperties`), `model.UserGroup` (`name`, `description`), `model.InventoryRole` (`name`, `description`, `permissions` with `model.InventoryPermission`). Fields are `omitempty`, so an update sends only what is set. `Body any` already takes a struct, so the types work with today's options; no new option field.
- `Users.Upsert(ctx, userName, opt UpsertOptions)` and `UserGroups.Upsert(ctx, ref, opt UpsertOptions)` with the rule of the repository families: read, create on not found, update only when a key of the body differs, `Meta["created"]` and `Meta["updated"]`.
- `Users.GetOrCreate` and `UserGroups.GetOrCreate` with the round 8 rule (only a not found result creates).
- No breaking change.

## Capabilities

### New Capabilities

- `identity-bodies`: typed write bodies and Upsert for users, user groups and inventory roles.

### Modified Capabilities

<!-- none -->

## Impact

- go-c8y: package model (three types), users, usergroups (Upsert, GetOrCreate), docs and examples (tenant-as-code shape).
- Compile cost: the types are plain structs; `Upsert` and `GetOrCreate` use the existing non-generic helpers of the repository families (`op.GetOrCreateR`), one instantiation per service. Measured against `TestCompiledFunctionBudget` when it is scheduled.
- go-c8y-cli: none. Its user and group commands build bodies from flags and templates and do not use these APIs; it may use `Upsert` later.

## Decision (answered 2026-12-10)

### Q5. Which after-v2 items get an openspec change now?

- (a) Recommended: typed identity bodies with Upsert (this change) and `measurements.CreateManyStream` (change measurement-create-stream) are openspec changes now, because each has shape decisions; typed series reads and an `Operations.CreateUnlessOpen` method stay roadmap entries, because series reads wait for the generated accessors and the create-unless-open recipe ships in round 9 (9f) with a method only if users ask.
- (b) All four as openspec changes now.
- (c) None: all four as roadmap entries, designed when they are scheduled.

Answer (2026-12-10): (a) Recommended.

No round 9 task depends on the answer. With (b), two more changes are written in the next design round; with (c), this change and measurement-create-stream are removed and their text moves to docs/ROADMAP_AFTER_V2.md.
