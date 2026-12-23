package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Go name rules of TestAPISurfaceRules (openspec/changes/shape-residue-and-docs,
// design D4 and D6): exported names use the Go initialisms, package names are
// lower case without an underscore, and typed enums of the platform live in
// package types. They read the source of every public package under pkg/ (not
// only pkg/c8y/api), so the keys are <package>.<Name> as in the other surface
// rules for the packages below pkg/c8y/api and with the path below pkg for the
// others, for example oauth/api.JWKSURI.

// badNameWords are the words of an exported identifier which break the rule:
// the identifier spells an initialism like a word. The two words User and Name
// in a row are rejected too: they are not a broken initialism, but the
// platform field is userName and Go code says Username
// (authentication.BasicAuth.Username does).
var badNameWords = map[string]string{
	"Id": "ID", "Ids": "IDs", "Url": "URL", "Urls": "URLs", "Uri": "URI", "Json": "JSON",
	"Http": "HTTP", "Api": "API", "Apis": "APIs",
}

// nameWords splits an identifier into its words: a run of upper-case letters
// is one word (an initialism, ID or JWKSURI), a word which starts with an
// upper-case letter takes the lower-case letters and digits behind it.
func nameWords(name string) []string {
	var words []string
	rs := []rune(name)
	for i := 0; i < len(rs); {
		j := i + 1
		switch {
		case unicode.IsUpper(rs[i]):
			// an initialism: stop before the upper-case letter which starts the next word
			for j < len(rs) && unicode.IsUpper(rs[j]) && (j+1 >= len(rs) || !unicode.IsLower(rs[j+1])) {
				j++
			}
			for j < len(rs) && !unicode.IsUpper(rs[j]) && rs[j] != '_' {
				j++
			}
		default:
			for j < len(rs) && !unicode.IsUpper(rs[j]) {
				j++
			}
		}
		words = append(words, string(rs[i:j]))
		i = j
	}
	return words
}

// badNameWordsOf returns the words of name which break the rule, with the form
// that is expected.
func badNameWordsOf(name string) []string {
	var msgs []string
	words := nameWords(name)
	for i, w := range words {
		if w == "User" && i+1 < len(words) && words[i+1] == "Name" {
			msgs = append(msgs, "UserName is Username")
			continue
		}
		if good, ok := badNameWords[w]; ok {
			msgs = append(msgs, w+" is "+good)
		}
	}
	return msgs
}

// publicSourceFiles returns the non-test Go files of the public packages under
// root (the directories which are not internal), by directory.
func publicSourceFiles(t *testing.T, root string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "internal" || d.Name() == "spec") {
			// internal packages are not public; package spec is generated from
			// the OpenAPI document and keeps the names of its schemas
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		dir := filepath.ToSlash(filepath.Dir(path))
		out[dir] = append(out[dir], path)
		return nil
	})
	require.NoError(t, err)
	return out
}

// nameViolations applies the name rules and the enum rule to the public
// packages under root (pkg). The key of a finding is <dir below root>.<Name>,
// or <dir below root> for a package name.
func nameViolations(t *testing.T, root string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	add := func(key, msg string) { out[key] = append(out[key], msg) }
	fset := token.NewFileSet()

	type enumType struct{ key, pkg string }
	enums := map[string]enumType{} // key -> declaration, for named string types
	enumConsts := map[string]bool{}

	for dir, files := range publicSourceFiles(t, root) {
		rel := strings.TrimPrefix(strings.TrimPrefix(dir, filepath.ToSlash(root)), "/")
		// the keys of the other surface rules: the package below pkg/c8y/api,
		// "api" for the api package, the path below pkg for the others
		switch {
		case rel == "c8y/api":
			rel = "api"
		case strings.HasPrefix(rel, "c8y/api/"):
			rel = strings.TrimPrefix(rel, "c8y/api/")
		case rel == "":
			rel = "."
		}
		// package names: lower case, no underscore
		for _, path := range files {
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			require.NoError(t, err)
			pkgName := f.Name.Name
			if strings.Contains(pkgName, "_") || pkgName != strings.ToLower(pkgName) {
				add(rel, "package name "+pkgName+" has an underscore or an upper-case letter: use lower case letters")
			}
			check := func(id *ast.Ident, kind string) {
				if id == nil || !ast.IsExported(id.Name) {
					return
				}
				for _, msg := range badNameWordsOf(id.Name) {
					add(rel+"."+id.Name, kind+" "+id.Name+": "+msg)
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncDecl:
					// parameter names are lower case (ID string is id string)
					if ast.IsExported(x.Name.Name) && x.Type.Params != nil {
						key := rel + "." + x.Name.Name
						if x.Recv != nil && len(x.Recv.List) == 1 {
							key = rel + "." + receiverName(x.Recv.List[0].Type) + "." + x.Name.Name
						}
						for _, fl := range x.Type.Params.List {
							for _, name := range fl.Names {
								if ast.IsExported(name.Name) {
									add(key, "parameter "+name.Name+" starts with an upper-case letter: parameter names are lower case")
								}
							}
						}
					}
					if x.Recv != nil && len(x.Recv.List) == 1 {
						recv := receiverName(x.Recv.List[0].Type)
						if !ast.IsExported(recv) {
							return true
						}
						if ast.IsExported(x.Name.Name) {
							for _, msg := range badNameWordsOf(x.Name.Name) {
								add(rel+"."+recv+"."+x.Name.Name, "method "+x.Name.Name+": "+msg)
							}
						}
					} else {
						check(x.Name, "func")
					}
				case *ast.TypeSpec:
					check(x.Name, "type")
					switch tt := x.Type.(type) {
					case *ast.StructType:
						if !ast.IsExported(x.Name.Name) {
							return true
						}
						for _, fl := range tt.Fields.List {
							for _, name := range fl.Names {
								if ast.IsExported(name.Name) {
									for _, msg := range badNameWordsOf(name.Name) {
										add(rel+"."+x.Name.Name+"."+name.Name, "field "+name.Name+": "+msg)
									}
								}
							}
						}
					case *ast.InterfaceType:
						if !ast.IsExported(x.Name.Name) {
							return true
						}
						for _, m := range tt.Methods.List {
							for _, name := range m.Names {
								if ast.IsExported(name.Name) {
									for _, msg := range badNameWordsOf(name.Name) {
										add(rel+"."+x.Name.Name+"."+name.Name, "method "+name.Name+": "+msg)
									}
								}
							}
						}
					case *ast.Ident:
						if tt.Name == "string" && ast.IsExported(x.Name.Name) {
							enums[rel+"."+x.Name.Name] = enumType{key: rel + "." + x.Name.Name, pkg: rel}
						}
					}
				case *ast.ValueSpec:
					for _, name := range x.Names {
						check(name, "name")
					}
					// a constant of a named string type, in a block or alone
					if id, ok := x.Type.(*ast.Ident); ok && ast.IsExported(id.Name) {
						enumConsts[rel+"."+id.Name] = true
					}
				}
				return true
			})
		}
	}

	// the enum rule: a named string type with constants, declared outside types
	for key, e := range enums {
		if e.pkg == "types" || !enumConsts[key] {
			continue
		}
		add(key, "typed enum of the platform: declare it in package types")
	}
	return out
}

// surfaceNameExceptions lists the SDK concepts which are named string types
// with constants, and stay outside package types: they are not values of the
// platform. Every entry has a reason; an entry which matches nothing fails the
// test (the same table rules as surfaceExceptions).
var surfaceNameExceptions = map[string]string{
	"authentication.CertificateTransport": "permanent: how the client presents its certificate (mutual TLS or a header), a choice of the SDK, not a value of the platform",
	"authentication.LoginMethod":          "permanent: how the client logs in (basic, OAuth, device flow, ...), a choice of the SDK, not a value of the platform",
	"pagination.StrategyKind":             "permanent: how the client walks the pages of a collection, a choice of the SDK, not a value of the platform",
	"dtm.Action":                          "permanent: what Apply or Plan does to an item of an asset model, a result of the SDK, not a value of the platform",
	"dtm.DefinitionKind":                  "permanent: the path segment of a definition type of the Digital Twin Manager client, a name of the SDK, not a value of a REST field",
	"c8y/smartrest.Direction":             "permanent: who sends a template, metadata of the catalog of the SDK, not a value of a REST field",
	"c8y/smartrest.FieldType":             "permanent: how the catalog of the SDK types a value of a row, not a value of the platform",
	"c8y/op.Status":                       "permanent: the outcome of a call of the SDK (created, duplicate, skipped, ...), not a value of the platform",
}

func TestAPISurfaceRules_GoNames(t *testing.T) {
	found := nameViolations(t, "../..")
	if path := os.Getenv("SURFACE_NAMES_DUMP"); path != "" {
		keys := make([]string, 0, len(found))
		for k := range found {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			b.WriteString(k + "\t" + strings.Join(found[k], "; ") + "\n")
		}
		require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o644))
	}
	unlisted, stale, bad := checkExceptions(surfaceNameExceptions, found)
	assert.Empty(t, unlisted, "exported names or package names which break the Go rules, and enums outside package types (fix them or add an entry to surfaceNameExceptions with a reason)")
	assert.Empty(t, stale, "surfaceNameExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "surfaceNameExceptions entries with a reason which is not allowed")
}

func TestAPISurfaceRules_NameWords(t *testing.T) {
	assert.Equal(t, []string{"Get", "Endpoint", "Url"}, nameWords("GetEndpointUrl"))
	assert.Equal(t, []string{"JWKSURI"}, nameWords("JWKSURI"))
	assert.Equal(t, []string{"With", "URL", "Compatible", "Symbols"}, nameWords("WithURLCompatibleSymbols"))
	assert.Equal(t, []string{"Tenant", "Id"}, nameWords("TenantId"))
	assert.Equal(t, []string{"HTTP", "Client"}, nameWords("HTTPClient"))
	assert.Equal(t, []string{"Ids"}, nameWords("Ids"))
	assert.Equal(t, []string{"Tenant", "ID"}, nameWords("TenantID"))

	assert.Equal(t, []string{"Id is ID"}, badNameWordsOf("TenantId"))
	assert.Equal(t, []string{"Ids is IDs"}, badNameWordsOf("Ids"))
	assert.Equal(t, []string{"Ids is IDs"}, badNameWordsOf("ExternalIds"))
	assert.Equal(t, []string{"Uri is URI"}, badNameWordsOf("JwksUri"))
	assert.Equal(t, []string{"Url is URL"}, badNameWordsOf("GetEndpointUrl"))
	assert.Equal(t, []string{"UserName is Username"}, badNameWordsOf("UserName"))
	assert.Equal(t, []string{"Json is JSON"}, badNameWordsOf("ToJson"))
	assert.Equal(t, []string{"Http is HTTP"}, badNameWordsOf("HttpClient"))
	assert.Equal(t, []string{"Api is API"}, badNameWordsOf("ApiVersion"))
	assert.Equal(t, []string{"Apis is APIs"}, badNameWordsOf("SubscriptionFilterApis"))
	for _, ok := range []string{"TenantID", "IDs", "ExternalIDs", "JWKSURI", "GetEndpointURL", "Username", "Identity", "Idle", "Valid", "URLs", "JSONMessage", "Apiary", "SubscriptionFilterAPIs"} {
		assert.Empty(t, badNameWordsOf(ok), ok)
	}
}

// Each rule finds what it is written for, on a small tree of packages: a rule
// which sees nothing would pass for the wrong reason.
func TestAPISurfaceRules_GoNamesAreFound(t *testing.T) {
	root := t.TempDir()
	write := func(path, src string) {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(src), 0o644))
	}
	write("c8y/api/widgets/widgets.go", `package widgets

type Options struct {
	Ids []string
	TenantID string
}

type Service struct{}

func (s *Service) TenantId() string { return "" }
func (s *Service) UserName() string { return "" }
func (s *Service) Get(ID string, other string) {}

func GetEndpointUrl() {}

type Shade string

const ShadeRed Shade = "RED"

type Plain string
`)
	write("c8y/api/types/types.go", `package types

type Status string

const StatusOK Status = "OK"
`)
	write("other/Bad_Name/bad.go", "package Bad_Name\n")
	write("other/internal/hidden/hidden.go", "package hidden\n\nfunc GetUrl() {}\n")
	write("c8y/api/spec/spec.go", "package spec\n\ntype Kind string\n\nconst KindA Kind = \"A\"\n\nfunc GetUrl() {}\n")

	got := nameViolations(t, root)
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assert.ElementsMatch(t, []string{
		"other/Bad_Name",
		"widgets.Shade",
		"widgets.GetEndpointUrl",
		"widgets.Options.Ids",
		"widgets.Service.Get",
		"widgets.Service.TenantId",
		"widgets.Service.UserName",
	}, keys)
	assert.Contains(t, got["widgets.Shade"][0], "declare it in package types", "an enum outside types")
	assert.NotContains(t, keys, "widgets.Plain", "a named string type without constants is not an enum")
	assert.NotContains(t, keys, "types.Status", "package types is the home of the enums")
	assert.Contains(t, got["widgets.Service.Get"][0], "parameter ID", "an exported parameter name")
	assert.Contains(t, got["other/Bad_Name"][0], "package name Bad_Name")
	assert.NotContains(t, keys, "other/internal/hidden.GetUrl", "internal packages are not public")
	assert.NotContains(t, keys, "spec.GetUrl", "package spec is generated")
}
