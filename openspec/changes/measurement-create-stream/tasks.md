**After v2.0.0. Not scheduled.** These tasks are planned for a v2 minor release after v2.0.0 and are not part of round 9 (openspec/config.yaml). Additive. When scheduled: one SDK PR, no CLI PR.

## 1. Measurement create stream (SDK PR, size S-M)

- [ ] 1.1 `CreateManyStreamOptions` and `CreateManyStream` (design.md D1, D2)
- [ ] 1.2 One reference cache per stream (design.md D3)
- [ ] 1.3 Docs: the godoc with an example; the chunking recipe of the measurements package doc points to it; CHANGELOG
- [ ] 1.4 Offline tests for each scenario of the batch-outcomes delta
- [ ] 1.5 `TestCompiledFunctionBudget` does not rise above its budget
- [ ] 1.6 Merged; archive this change
