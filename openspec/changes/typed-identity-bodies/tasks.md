**After v2.0.0. Not scheduled.** These tasks are planned for a v2 minor release after v2.0.0 and are not part of round 9 (openspec/config.yaml). Each part is additive. When scheduled: one SDK PR, no CLI PR.

## 1. Typed identity bodies and Upsert (SDK PR, size M)

- [ ] 1.1 `model.User`, `model.UserGroup`, `model.InventoryRole`, `model.InventoryPermission` (design.md D1)
- [ ] 1.2 `Users.Upsert`, `UserGroups.Upsert` (design.md D2), `Users.GetOrCreate`, `UserGroups.GetOrCreate` (design.md D3)
- [ ] 1.3 Docs: the godoc of `Create`, `Update`, `Upsert` and `GetOrCreate` with the typed form; README; an example program in the shape of tenant-as-code; CHANGELOG
- [ ] 1.4 Offline tests for each scenario of the identity-bodies spec
- [ ] 1.5 `TestCompiledFunctionBudget` does not rise above its budget
- [ ] 1.6 Merged; archive this change
