package api

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	notification2api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAPISurfaceRules checks the parts of the shape rule which reflection
// cannot see, by reading the source of pkg/c8y/api/... with go/ast: type
// aliases, unexported constructors, option field names, parameter names, the
// context helpers and where types live (docs/API_DESIGN.md, R2 to R9;
// openspec/changes/archive/2026-12-04-one-crud-shape). What may differ is listed in
// surfaceExceptions (api_surface_exceptions_test.go) with a reason; an entry
// which matches nothing fails the test.
//
// Keys are <package below pkg/c8y/api>.<Type>.<Name>, <package>.<Name> or
// <package>.<Type>.<Method>, "api" for the api package itself, as in the
// inventory of the change.

type surfaceFunc struct {
	pkg, recv, name string
	file            string
	decl            *ast.FuncDecl
}

type surfaceType struct {
	pkg, name, file string
	spec            *ast.TypeSpec
}

type surfaceSource struct {
	fset  *token.FileSet
	funcs []surfaceFunc
	types []surfaceType
	// uses of model.<Name> outside package model, by name
	modelUses map[string]int
	// names of the types of package jsonmodels
	jsonmodels map[string]bool
	// packages with at least one non-test file
	packages map[string]bool
}

func (f surfaceFunc) key() string {
	if f.recv != "" {
		return f.pkg + "." + f.recv + "." + f.name
	}
	return f.pkg + "." + f.name
}

func exprString(e ast.Expr) string {
	switch x := e.(type) {
	case nil:
		return ""
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprString(x.X) + "." + x.Sel.Name
	case *ast.StarExpr:
		return "*" + exprString(x.X)
	case *ast.ArrayType:
		return "[]" + exprString(x.Elt)
	case *ast.MapType:
		return "map[" + exprString(x.Key) + "]" + exprString(x.Value)
	case *ast.IndexExpr:
		return exprString(x.X) + "[" + exprString(x.Index) + "]"
	case *ast.IndexListExpr:
		parts := make([]string, 0, len(x.Indices))
		for _, i := range x.Indices {
			parts = append(parts, exprString(i))
		}
		return exprString(x.X) + "[" + strings.Join(parts, ",") + "]"
	case *ast.Ellipsis:
		return "..." + exprString(x.Elt)
	case *ast.InterfaceType:
		return "interface{}"
	case *ast.FuncType:
		return "func"
	case *ast.ChanType:
		return "chan " + exprString(x.Value)
	}
	return "?"
}

// receiverName returns the type name of a method receiver, without * and type parameters.
func receiverName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return receiverName(x.X)
	case *ast.IndexExpr:
		return receiverName(x.X)
	case *ast.IndexListExpr:
		return receiverName(x.X)
	case *ast.Ident:
		return x.Name
	}
	return ""
}

func loadSurface(t *testing.T) *surfaceSource {
	t.Helper()
	root := "." // the test runs in pkg/c8y/api
	src := &surfaceSource{
		fset: token.NewFileSet(), modelUses: map[string]int{}, jsonmodels: map[string]bool{}, packages: map[string]bool{},
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(src.fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		pkg := filepath.ToSlash(filepath.Dir(path))
		if pkg == "." {
			pkg = "api"
		}
		src.packages[pkg] = true
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				fn := surfaceFunc{pkg: pkg, name: x.Name.Name, file: filepath.Base(path), decl: x}
				if x.Recv != nil && len(x.Recv.List) == 1 {
					fn.recv = receiverName(x.Recv.List[0].Type)
				}
				src.funcs = append(src.funcs, fn)
			case *ast.GenDecl:
				for _, s := range x.Specs {
					if ts, ok := s.(*ast.TypeSpec); ok {
						src.types = append(src.types, surfaceType{pkg: pkg, name: ts.Name.Name, file: filepath.Base(path), spec: ts})
					}
				}
			}
		}
		return nil
	})
	require.NoError(t, err)

	// uses of model.X outside package model, in the whole pkg tree
	err = filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		slash := filepath.ToSlash(path)
		inModel := strings.Contains(slash, "/c8y/api/model/") || strings.HasPrefix(slash, "../model/")
		inJSONModels := strings.HasSuffix(filepath.ToSlash(filepath.Dir(path)), "/jsonmodels")
		f, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		if inJSONModels {
			for _, d := range f.Decls {
				if g, ok := d.(*ast.GenDecl); ok {
					for _, s := range g.Specs {
						if ts, ok := s.(*ast.TypeSpec); ok {
							src.jsonmodels[ts.Name.Name] = true
						}
					}
				}
			}
		}
		if !inModel {
			ast.Inspect(f, func(n ast.Node) bool {
				if se, ok := n.(*ast.SelectorExpr); ok {
					if id, ok := se.X.(*ast.Ident); ok && id.Name == "model" {
						src.modelUses[se.Sel.Name]++
					}
				}
				return true
			})
		}
		return nil
	})
	require.NoError(t, err)
	require.NotEmpty(t, src.jsonmodels, "jsonmodels types should be found")
	return src
}

func isRefTypeName(name string) bool { return ast.IsExported(name) && strings.HasSuffix(name, "Ref") }

// surfaceViolations applies the rules and returns key -> violations.
func surfaceViolations(src *surfaceSource) map[string][]string {
	out := map[string][]string{}
	add := func(key, msg string) { out[key] = append(out[key], msg) }

	// functions with a given name per package, for the context helpers
	apiFuncs := map[string]surfaceFunc{}
	for _, f := range src.funcs {
		if f.pkg == "api" && f.recv == "" && f.file == "context_options.go" {
			apiFuncs[f.name] = f
		}
	}

	fragmentKeys := map[string]bool{}
	for _, f := range src.funcs {
		if f.name == "FragmentKey" && f.recv != "" {
			fragmentKeys[f.pkg+"."+f.recv] = true
		}
	}
	// named string types per package, for the enum homes
	enumHomes := map[string][]string{}
	for _, ty := range src.types {
		if id, ok := ty.spec.Type.(*ast.Ident); ok && id.Name == "string" && (ty.pkg == "spec" || ty.pkg == "types" || ty.pkg == "model") {
			enumHomes[ty.name] = append(enumHomes[ty.name], ty.pkg)
		}
	}

	for _, ty := range src.types {
		key := ty.pkg + "." + ty.name
		if !ast.IsExported(ty.name) {
			continue
		}
		// R4: no iterator aliases
		if ty.spec.Assign.IsValid() {
			if ix := exprString(ty.spec.Type); strings.HasPrefix(ix, "pagination.Iterator[") {
				add(key, "no alias of pagination.Iterator: return *pagination.Iterator[T]")
			}
		}
		// R2: no Ref types
		if isRefTypeName(ty.name) {
			add(key, "no exported Ref type: a reference is a string")
		}
		// R3: the repository resolvers are not exported
		if ty.name == "Resolver" && ty.pkg != "source" {
			add(key, "no exported Resolver type: use the ResolveID method of the service")
		}
		st, isStruct := ty.spec.Type.(*ast.StructType)
		// R2: no field typed as a Ref
		if isStruct {
			for _, fl := range st.Fields.List {
				ft := strings.TrimLeft(exprString(fl.Type), "*[]")
				if len(fl.Names) > 0 && isRefTypeName(ft[strings.LastIndex(ft, ".")+1:]) {
					for _, n := range fl.Names {
						add(key+"."+n.Name, "a field that refers to a resource is a string")
					}
				}
			}
			if ty.pkg == "api" && ty.name == "Client" {
				for _, fl := range st.Fields.List {
					if strings.Contains(exprString(fl.Type), "configuration.") {
						for _, n := range fl.Names {
							add(key+"."+n.Name, "one configuration service: Client.Repository.Configuration")
						}
					}
				}
			}
		}
		// R5: option fields
		if isStruct && strings.HasSuffix(ty.name, "Options") {
			for _, fl := range st.Fields.List {
				for _, n := range fl.Names {
					fk := key + "." + n.Name
					typ := exprString(fl.Type)
					switch {
					case n.Name == "TenantID":
						add(fk, "the tenant is Tenant")
					case n.Name == "SkipCascade":
						add(fk, "the cascade flag is ForceCascade *bool")
					case n.Name == "ForceCascade" && typ != "*bool":
						add(fk, "ForceCascade is *bool (nil keeps the default)")
					case n.Name == "Status" && typ == "string":
						add(fk, "a status filter has the typed enum of package types")
					}
				}
			}
		}
		// R6: one model, one enum home
		if ty.pkg == "model" {
			if isStruct && src.jsonmodels[ty.name] && !strings.HasPrefix(ty.file, "zz_generated_") && !fragmentKeys["model."+ty.name] && src.modelUses[ty.name] == 0 {
				add(key, "a copy of the jsonmodels type with no use: delete it")
			}
			if homes := enumHomes[ty.name]; len(homes) > 1 {
				add(key, "typed enums live in package types")
			}
		}
		// R6: no api/configuration
		if ty.pkg == "configuration" {
			add(key, "package configuration is deleted: use Client.Repository.Configuration")
		}
	}

	for _, f := range src.funcs {
		if !ast.IsExported(f.name) {
			continue
		}
		key := f.key()
		if f.pkg == "configuration" && f.recv == "" {
			add(key, "package configuration is deleted: use Client.Repository.Configuration")
		}
		// R2: no NewRef
		if f.name == "NewRef" {
			add(key, "no NewRef: a reference is a string")
		}
		// R2: methods of Ref types are package functions
		if f.recv != "" && isRefTypeName(f.recv) {
			add(key, "By* are package functions that return string")
		}
		if f.recv == "" && f.pkg != "api" && f.pkg != "realtime" {
			// R2: constructors of references return string
			if r := f.decl.Type.Results; r != nil && len(r.List) == 1 {
				if rt := exprString(r.List[0].Type); isRefTypeName(rt[strings.LastIndex(rt, ".")+1:]) {
					add(key, "a reference constructor returns string")
				}
			}
			if strings.HasPrefix(f.name, "AssetBy") {
				add(key, "dtm.AssetBy* is dtm.By*")
			}
		}
		// R9: constructors which take internal types are not exported
		if f.recv == "" && (f.name == "NewService" || strings.HasPrefix(f.name, "New") && strings.HasSuffix(f.name, "Service")) {
			for _, p := range f.decl.Type.Params.List {
				if strings.Contains(exprString(p.Type), "httpcore.") {
					add(key, "an exported constructor takes httpcore: unexport it, api.NewClient is the entry point")
					break
				}
			}
		}
		// R3: ResolveID has one signature
		if f.name == "ResolveID" && f.recv != "" && ast.IsExported(f.recv) && f.pkg != "source" {
			if msg := resolveIDNames(f.decl, !strings.HasSuffix(f.recv, "Service")); msg != "" {
				add(key, msg)
			}
		}
		// R7: a method is not named ...Raw (the other name rules are checked by reflection);
		// option struct which is declared in another package
		if f.recv != "" && strings.HasSuffix(f.recv, "Service") && ast.IsExported(f.recv) {
			ps := f.decl.Type.Params.List
			if len(ps) > 0 && (f.name == "Get" || f.name == "Create" || f.name == "Update" || f.name == "Delete") {
				last := exprString(ps[len(ps)-1].Type)
				if i := strings.LastIndex(last, "."); i > 0 && strings.HasSuffix(last, "Options") && !strings.HasPrefix(last, "*") {
					add(key, "the options type is declared in the package of the service (an alias is fine)")
				}
			}
		}
	}

	// R7: collection verbs, GetBy versus ListBy, and the name of the options parameter
	for _, f := range src.funcs {
		if f.recv == "" || !strings.HasSuffix(f.recv, "Service") || !ast.IsExported(f.recv) || !ast.IsExported(f.name) || f.decl.Body == nil {
			continue
		}
		for _, msg := range serviceMethodNameViolations(f.decl) {
			add(f.key(), msg)
		}
	}

	// R10: a service method does not turn a 404, a 409 or another status into
	// a success on its own: the caller adds .IgnoreNotFound(), .IgnoreConflict()
	// or .IgnoreStatusCodes(...). An internal step of a composite method may
	// (it assigns the result instead of returning it).
	for _, f := range src.funcs {
		if f.recv == "" || !ast.IsExported(f.recv) || !ast.IsExported(f.name) || f.decl.Body == nil {
			continue
		}
		for _, msg := range swallowedStatus(f.decl) {
			add(f.key(), msg)
		}
	}

	// Only tagged fields reach the query string: every exported field of an
	// options type which a function passes to httpcore.QueryParameters has a
	// url tag ("-" for a path segment or a body value).
	structs := map[string]*ast.StructType{}
	for _, ty := range src.types {
		if st, ok := ty.spec.Type.(*ast.StructType); ok {
			structs[ty.pkg+"."+ty.name] = st
		}
	}
	for _, f := range src.funcs {
		if f.decl.Body == nil {
			continue
		}
		for _, field := range untaggedQueryFields(f.decl, f.pkg, structs) {
			add(field, "an exported field of a type passed to httpcore.QueryParameters needs a url tag (url:\"-\" for a path segment or a body value)")
		}
	}

	// A query next to a filter: the platform ignores type, fragmentType, owner,
	// ids and the child filters when q or query is sent (the live matrix
	// TestLive_InventoryQueryMatrix), so a package whose options type has both
	// handles them with inventoryfold.
	for _, ty := range queryWithFilterTypes(structs) {
		if !surfaceUsesInventoryfold(src.funcs, ty) {
			add(ty, "an options type with a query field and a filter field needs a function of its package which refers to inventoryfold (the platform ignores the filter next to a query: fold it, or reject it)")
		}
	}

	// R8: context helpers
	for name, f := range apiFuncs {
		ps := f.decl.Type.Params.List
		switch {
		case strings.HasPrefix(name, "With") && len(ps) == 1 && !strings.HasPrefix(name, "WithProcessingMode"):
			add("api."+name, "a boolean switch is WithX(ctx, enabled bool)")
			fallthrough
		case strings.HasPrefix(name, "With") && len(ps) == 2 && exprString(ps[1].Type) == "bool":
			if _, ok := apiFuncs["Is"+strings.TrimPrefix(name, "With")]; !ok {
				add("api.Is"+strings.TrimPrefix(name, "With"), "every boolean switch has a getter IsX(ctx) bool")
			}
		}
		if !strings.HasPrefix(name, "With") && len(ps) == 1 && exprString(ps[0].Type) == "context.Context" {
			res := f.decl.Type.Results
			if res != nil && len(res.List) == 1 && exprString(res.List[0].Type) != "context.Context" &&
				!strings.HasPrefix(name, "Is") && !strings.HasSuffix(name, "FromContext") {
				add("api."+name, "a getter is IsX(ctx) bool or XFromContext(ctx) (T, bool)")
			}
		}
	}

	// R3: the ambiguity error exists, the dtm one does not
	have := map[string]bool{}
	for _, ty := range src.types {
		have[ty.pkg+"."+ty.name] = true
	}
	for _, f := range src.funcs {
		have[f.key()] = true
	}
	varNames := surfaceVarNames(src)
	// http-client-contract: no exported variable (an error value) is a resty value
	for _, name := range surfaceRestyVars(src) {
		add(name, "an exported variable must not be, or be built from, a resty value (wrap it in an SDK error)")
	}
	if !have["core.AmbiguousError"] {
		add("core.AmbiguousError", "ambiguous references return *core.AmbiguousError")
	}
	if !varNames["core.ErrAmbiguous"] {
		add("core.ErrAmbiguous", "core.ErrAmbiguous is matched with errors.Is")
	}
	if varNames["dtm.ErrAmbiguousAssetRef"] {
		add("dtm.ErrAmbiguousAssetRef", "dtm returns core.AmbiguousError")
	}
	return out
}

// swallowedStatus returns what an exported method does to hide a status from
// its caller (rule R10): a return which ends with .IgnoreNotFound(),
// .IgnoreConflict() or .IgnoreStatusCodes(...), and a call of op.Skipped with
// the reason "not found". IgnoreStatusCodes is the function op.IgnoreStatusCodes
// (a return which calls it, however it is qualified, is caught like the methods).
func swallowedStatus(fd *ast.FuncDecl) []string {
	var msgs []string
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ReturnStmt:
			for _, r := range x.Results {
				call, ok := r.(*ast.CallExpr)
				if !ok {
					continue
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "IgnoreNotFound", "IgnoreConflict", "IgnoreStatusCodes":
						msgs = append(msgs, "returns a result of ."+sel.Sel.Name+"(): leave it to the caller (rule R10)")
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Skipped" && len(x.Args) == 2 {
				if lit, ok := x.Args[1].(*ast.BasicLit); ok && lit.Value == `"not found"` {
					msgs = append(msgs, `calls op.Skipped(..., "not found"): a missing resource is a not-found error (rule R10)`)
				}
			}
		}
		return true
	})
	return msgs
}

func TestAPISurfaceRules_FindsSwallowedStatus(t *testing.T) {
	parse := func(body string) *ast.FuncDecl {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\nfunc (s *Service) Delete() {\n"+body+"\n}", 0)
		require.NoError(t, err)
		return f.Decls[0].(*ast.FuncDecl)
	}
	assert.NotEmpty(t, swallowedStatus(parse(`return httpcore.ExecuteNoContent(ctx, req).IgnoreNotFound()`)))
	assert.NotEmpty(t, swallowedStatus(parse(`return httpcore.Execute(ctx, req, f).IgnoreConflict()`)))
	assert.NotEmpty(t, swallowedStatus(parse(`return op.IgnoreStatusCodes(httpcore.Execute(ctx, req, f), 404, 409)`)))
	assert.NotEmpty(t, swallowedStatus(parse(`return op.Skipped(core.NoContent{}, "not found")`)))
	assert.NotEmpty(t, swallowedStatus(parse(`return func() op.Result { return exec().IgnoreNotFound() }()`)), "a call whose result is returned from a function literal")
	assert.Empty(t, swallowedStatus(parse(`return httpcore.ExecuteNoContent(ctx, req)`)))
	assert.Empty(t, swallowedStatus(parse(`result := s.Update(ctx).IgnoreConflict(); return result`)), "an internal step assigns the result")
	assert.Empty(t, swallowedStatus(parse(`result := op.IgnoreStatusCodes(s.Update(ctx), 409); return result`)), "an internal step assigns the result of op.IgnoreStatusCodes")
	assert.Empty(t, swallowedStatus(parse(`return op.Skipped(data, "no changes detected")`)))
}

// surfaceVarNames returns the package-level var and const names, as pkg.Name.
func surfaceVarNames(src *surfaceSource) map[string]bool {
	out := map[string]bool{}
	for pkg := range src.packages {
		dir := pkg
		if pkg == "api" {
			dir = "."
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			for _, d := range f.Decls {
				if g, ok := d.(*ast.GenDecl); ok && (g.Tok == token.VAR || g.Tok == token.CONST) {
					for _, s := range g.Specs {
						for _, n := range s.(*ast.ValueSpec).Names {
							out[pkg+"."+n.Name] = true
						}
					}
				}
			}
		}
	}
	return out
}

// surfaceRestyVars returns the exported package-level variables (pkg.Name)
// whose type or value names the resty package, for example
// `var ErrX = resty.ErrX`. An SDK sentinel which wraps a resty one is built
// with errors.New and does not name it.
func surfaceRestyVars(src *surfaceSource) []string {
	var out []string
	for pkg := range src.packages {
		dir := pkg
		if pkg == "api" {
			dir = "."
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			for _, d := range f.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.VAR {
					continue
				}
				for _, sp := range g.Specs {
					vs := sp.(*ast.ValueSpec)
					if !namesResty(vs) {
						continue
					}
					for _, n := range vs.Names {
						if ast.IsExported(n.Name) {
							out = append(out, pkg+"."+n.Name)
						}
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// namesResty reports whether a var spec mentions resty.<Name>.
func namesResty(vs *ast.ValueSpec) bool {
	found := false
	check := func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "resty" {
				found = true
			}
		}
		return !found
	}
	if vs.Type != nil {
		ast.Inspect(vs.Type, check)
	}
	for _, v := range vs.Values {
		ast.Inspect(v, check)
	}
	return found
}

func TestAPISurfaceRules_RestyVarsAreFound(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\nvar ErrA = resty.ErrCircuitBreakerOpen\nvar ErrB = errors.New(\"x\")\nvar C *resty.Client", 0)
	require.NoError(t, err)
	var got []bool
	for _, d := range f.Decls {
		got = append(got, namesResty(d.(*ast.GenDecl).Specs[0].(*ast.ValueSpec)))
	}
	assert.Equal(t, []bool{true, false, true}, got)
}

// resolveIDNames checks the parts of ResolveID(ctx, <parent string>..., ref string,
// meta map[string]any) (string, error) which reflection cannot see: the
// parameters are named ref and meta and the results are not named. For a
// service, a signature with other types is reported by TestServiceShape and
// returns ""; for any other type (a resolver helper, which TestServiceShape
// does not walk) structure is true and the types are checked too.
func resolveIDNames(d *ast.FuncDecl, structure bool) string {
	const want = "ResolveID names its parameters ref and meta and returns unnamed results (string, error)"
	var types, names []string
	for _, p := range d.Type.Params.List {
		if len(p.Names) == 0 {
			types = append(types, exprString(p.Type))
			names = append(names, "")
		}
		for _, n := range p.Names {
			types = append(types, exprString(p.Type))
			names = append(names, n.Name)
		}
	}
	n := len(types)
	if n < 3 || types[0] != "context.Context" || types[n-2] != "string" || (types[n-1] != "map[string]any" && types[n-1] != "map[string]interface{}") {
		if structure {
			return want
		}
		return ""
	}
	res := d.Type.Results
	if res == nil || len(res.List) != 2 {
		return ""
	}
	if names[n-1] != "meta" || names[n-2] != "ref" || len(res.List[0].Names) != 0 || len(res.List[1].Names) != 0 {
		return want
	}
	return ""
}

func TestAPISurfaceRules(t *testing.T) {
	src := loadSurface(t)
	found := surfaceViolations(src)

	if path := os.Getenv("SURFACE_DUMP"); path != "" {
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

	t.Run("no signal handling", func(t *testing.T) {
		assert.Empty(t, signalImports(t, "../.."), "non-test files under pkg/ which import os/signal: the SDK never takes over the signals of the process; the caller's context or Close ends a stream")
	})

	unlisted, stale, bad := checkExceptions(surfaceExceptions, found)
	assert.Empty(t, unlisted, "identifiers which break the surface rules (fix them or add an entry to surfaceExceptions with a reason)")
	assert.Empty(t, stale, "surfaceExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "surfaceExceptions entries with a reason which is not allowed")
}

// signalImports returns the non-test Go files under root which import os/signal.
func signalImports(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			if imp.Path.Value == `"os/signal"` {
				found = append(found, filepath.ToSlash(path))
			}
		}
		return nil
	})
	require.NoError(t, err)
	return found
}

func TestAPISurfaceRules_SignalImportIsFound(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nimport _ \"os/signal\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b_test.go"), []byte("package a\n\nimport _ \"os/signal\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "c.go"), []byte("package a\n\nimport _ \"os\"\n"), 0o644))
	assert.Len(t, signalImports(t, dir), 1, "only the non-test file which imports os/signal")
}

// Streams have one way to read (Items), and the options are given when
// subscribing: Seq, Next, Value and WithOptions are gone (a call of one of them
// does not compile).
func TestAPISurfaceRules_StreamsHaveNoRemovedMethods(t *testing.T) {
	removed := []string{"Seq", "Next", "Value", "WithOptions"}
	streams := map[string]reflect.Type{
		"stream.Stream":      reflect.TypeOf(&stream.Stream[string]{}),
		"alarms.AlarmStream": reflect.TypeOf(&alarms.AlarmStream{}),
		"MessageStream":      reflect.TypeOf(&notification2api.MessageStream{}),
	}
	for name, typ := range streams {
		for _, m := range removed {
			_, has := typ.MethodByName(m)
			assert.False(t, has, "%s has no %s method", name, m)
		}
		for _, m := range []string{"Items", "Err", "Close", "Documents"} {
			_, has := typ.MethodByName(m)
			assert.True(t, has, "%s has %s", name, m)
		}
	}
	_, ok := streams["MessageStream"].MethodByName("AcknowledgeMessage")
	assert.True(t, ok, "the Notification 2.0 stream adds AcknowledgeMessage")
	_, ok = reflect.TypeOf(&realtime.StreamData[string]{}).MethodByName("RealtimeAction")
	assert.True(t, ok)
}

// compile-cost: every method of op.Result is compiled for each of its over a
// hundred instantiations in every package that imports the SDK, so the method
// set is fixed; the rest are package functions of op (see the package
// documentation of op). The generic methods (Map, FlatMap, Decode, IterAs) are
// not part of a type's method set and cost nothing until they are called.
func TestAPISurfaceRules_ResultMethodSet(t *testing.T) {
	want := []string{"Collect", "Documents", "Execute", "First", "IgnoreConflict", "IgnoreNotFound", "Items", "RawBody", "Unwrap"}
	typ := reflect.TypeOf(op.Result[int]{})
	var got []string
	for i := range typ.NumMethod() {
		got = append(got, typ.Method(i).Name)
	}
	sort.Strings(got)
	assert.Equal(t, want, got, "the method set of op.Result is fixed: a new method costs about 130 functions in every package that imports the SDK, so add a function to package op instead (see the op package documentation, and go test ./pkg/c8y/internal/compilecost)")

	// the package functions which replace the removed methods
	r := op.Result[int]{Status: op.StatusOK}
	assert.True(t, op.IsSuccess(r))
	assert.False(t, op.IsDeferred(r))
	assert.Equal(t, 404, op.IgnoreStatusCodes(op.FailedWithStatus[int](errors.New("x"), 404, false), 404).HTTPStatus)
	assert.NotNil(t, op.Seq(r))
}

// ResolveID names, on small declarations.
func TestAPISurfaceRules_ResolveIDNames(t *testing.T) {
	parse := func(decl string) *ast.FuncDecl {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\n"+decl, 0)
		require.NoError(t, err)
		return f.Decls[0].(*ast.FuncDecl)
	}
	assert.Empty(t, resolveIDNames(parse("func (s *S) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) { return \"\", nil }"), false))
	assert.Empty(t, resolveIDNames(parse("func (s *S) ResolveID(ctx context.Context, device string, ref string, meta map[string]any) (string, error) { return \"\", nil }"), false))
	assert.NotEmpty(t, resolveIDNames(parse("func (s *S) ResolveID(ctx context.Context, ref string, meta map[string]any) (_ string, resolveErr error) { return \"\", nil }"), false), "named results")
	assert.NotEmpty(t, resolveIDNames(parse("func (s *S) ResolveID(ctx context.Context, identifier string, meta map[string]any) (string, error) { return \"\", nil }"), false), "parameter is ref")
	assert.Empty(t, resolveIDNames(parse("func (s *S) ResolveID(ctx context.Context, tenant string, ref string) (string, error) { return \"\", nil }"), false), "other types of a service are the business of TestServiceShape")
	assert.NotEmpty(t, resolveIDNames(parse("func (r *R) ResolveID(ctx context.Context, id DeviceRef, meta map[string]any) (string, error) { return \"\", nil }"), true), "a helper is checked fully")
}

// The model copies and enums are found as in the inventory: a rule which sees
// nothing would pass for the wrong reason.
func TestAPISurfaceRules_FindsTheSource(t *testing.T) {
	src := loadSurface(t)
	assert.Greater(t, len(src.funcs), 500)
	assert.True(t, src.packages["alarms"] && src.packages["model"] && src.packages["api"])
	assert.True(t, src.jsonmodels["ManagedObject"])
}
