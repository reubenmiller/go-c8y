# Inventory of the one-crud-shape change

`report.md` lists every exported identifier of `pkg/c8y/api` that this change renames, retypes or deletes (item api-21: every request method outside the core verbs which does not have the general shape), with its target shape and how often go-c8y-cli v3 uses it. It is generated; do not edit it.

| File | What |
|---|---|
| `shapes.go` | Reads the SDK source with go/ast (no type checking, no dependencies) and applies the rules of design.md. Writes `changes.tsv` and `report.md`. |
| `callsites.go` | Type-checks go-c8y-cli with golang.org/x/tools/go/packages and counts the uses of each SDK identifier in non-test files. Writes `cli-uses.tsv`. |
| `changes.tsv` | item, key, current signature, target. |
| `cli-uses.tsv` | key, number of uses, up to three locations. |
| `report.md` | Both joined. `Edit` says whether a use stops compiling. |

Keys are `<package>.<Receiver>.<Method>`, `<package>.<Type>.<Field>` or `<package>.<Name>`, where `<package>` is the path below `pkg/c8y/api` (`api` for the package itself).

Both programs have the `ignore` build tag, so `go build ./...`, `go vet ./...` and the linters skip them.

## Regenerate

From the go-c8y checkout (CLI is a go-c8y-cli checkout that pins the SDK version you want to measure):

```sh
D=openspec/changes/archive/2026-12-04-one-crud-shape/inventory
(cd "$CLI" && GOWORK=off GOFLAGS=-mod=mod go run "$OLDPWD/$D/callsites.go" ./...) > $D/cli-uses.tsv
GOWORK=off go run $D/shapes.go -sdk . -uses $D/cli-uses.tsv -out $D
```

`-mod=mod` is needed because go-c8y-cli requires golang.org/x/tools only indirectly; the run does not change its go.mod.

The current files were generated at the close of the change, from go-c8y origin/v2 (all of rounds 1 to 3 merged) and go-c8y-cli origin/v3. Every row is done or a permanent exception (the `Status` column; the generator exits with status 1 while a row is open): the three `dtm.DefinitionService` rows keep their `<Verb>DefinitionOptions` (the assets of the package declare the plain names), the four api-15 rows are the `Upsert` and `GetOrCreate` methods which have no reference to look up by (`alarms.Upsert`, the two of the digital twin definitions, `smartresttemplates.Upsert`), the three api-10 rows are the `ManagedObjectID` fields of the remote access configurations (resolved like `Source`, no edit), and the five api-11 rows are request types of `model` which a service uses. The reasons are read from `shapeExceptions` in `pkg/c8y/api/service_shape_exceptions_test.go`.
