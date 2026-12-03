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
D=openspec/changes/one-crud-shape/inventory
(cd "$CLI" && GOWORK=off GOFLAGS=-mod=mod go run "$OLDPWD/$D/callsites.go" ./...) > $D/cli-uses.tsv
GOWORK=off go run $D/shapes.go -sdk . -uses $D/cli-uses.tsv -out $D
```

`-mod=mod` is needed because go-c8y-cli requires golang.org/x/tools only indirectly; the run does not change its go.mod.

The current files were generated after round 3 part c (the last part of round 3) from go-c8y origin/v2 plus that PR, and go-c8y-cli origin/v3 plus its PR. api-06, api-07, api-08, api-18, api-20 and api-21 have no rows left. The three rows of api-04 are the permanent entries `dtm.DefinitionService.Get`, `Update` and `Delete` (the options of the assets in the same package have the plain names). The rows of api-10 which remain are the `ManagedObjectID` fields of the remote access configurations kept on purpose (resolved like `Source`, no edit), and those of api-11 the five request types of `model` which are kept. The rows of api-15 are not changed in round 3 (the open decision `alarms.Upsert` without a reference is one of them).
