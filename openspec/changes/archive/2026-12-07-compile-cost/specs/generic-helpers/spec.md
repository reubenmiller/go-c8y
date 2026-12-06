## MODIFIED Requirements

### Requirement: Typed decoding
`op.Result[T]` SHALL provide `Decode[U any]() (U, error)`, `IterAs[U any]() iter.Seq2[U, error]`, and `Collect() ([]T, error)`. Package `op` SHALL provide `Seq[T any](r Result[T]) iter.Seq[T]` (the non-panicking replacement for `op.Iter`), a package function and not a method, so that it is only compiled where it is called (see the `compile-cost` capability). `jsondoc.JSONDoc` SHALL provide `Decode[U any]() (U, error)`, `GetAs[U any](key string) (U, error)`, and `Fragment[U interface{ FragmentKey() string }]() (U, error)`, available on every `jsonmodels` type through embedding. The constraint is written structurally so `jsondoc` does not import `model`; every `model.Fragment` satisfies it.

#### Scenario: Decode a managed object into a user struct
- **WHEN** `client.ManagedObjects.Get(ctx, id, opts).Decode[MyDevice]()` is called
- **THEN** it returns a `MyDevice` filled from the response JSON

#### Scenario: Iterate a collection as user structs
- **WHEN** `r.IterAs[MyDevice]()` is ranged over for a list result with 3 items
- **THEN** it yields 3 `MyDevice` values and nil errors

#### Scenario: Field access on a model
- **WHEN** `mo.GetAs[int]("c8y_Battery.level")` is called on a managed object whose `c8y_Battery.level` is `87`
- **THEN** it returns `87` and a nil error

#### Scenario: Result without raw JSON
- **WHEN** `Decode[MyDevice]()` is called on a `Result[int64]`
- **THEN** it returns an error saying the result data has no JSON document

#### Scenario: Items of a result as a plain sequence
- **WHEN** `op.Seq(r)` is ranged over for a list result with 3 items
- **THEN** it yields the 3 items, and `r.Seq()` does not compile
