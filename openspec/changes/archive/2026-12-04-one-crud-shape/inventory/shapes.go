//go:build ignore

// shapes lists the exported identifiers of pkg/c8y/api which the change
// one-crud-shape renames, retypes or deletes. It reads the source with go/ast
// only (no type checking, no dependencies), so it runs on any checkout:
//
//	go run ./openspec/changes/archive/2026-12-04-one-crud-shape/inventory/shapes.go \
//	    -sdk . -uses openspec/changes/archive/2026-12-04-one-crud-shape/inventory/cli-uses.tsv \
//	    -out openspec/changes/archive/2026-12-04-one-crud-shape/inventory
//
// It writes changes.tsv (item, key, old, new) and report.md. Keys have the
// form <package>.<Receiver>.<Name>, <package>.<Type>.<Field> or
// <package>.<Name>, where <package> is the path below pkg/c8y/api ("api" for
// the api package itself); callsites.go prints the same keys for the uses in
// go-c8y-cli, and -uses joins the two.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type param struct {
	name, typ string
	variadic  bool
}

type fn struct {
	pkg, recv, name string
	params          []param
	results         []string
	namedResults    bool
}

type field struct {
	name, typ string
	embedded  bool
}

type typ struct {
	pkg, name, kind, target string // kind: struct, alias, named
	fields                  []field
	generated               bool // declared in a zz_generated_*.go file
}

type change struct {
	item, key, old, new string
}

var (
	funcs   []fn
	typesBy = map[string]*typ{} // pkg.Name
	tlist   []*typ
	changes []change
	// selector uses inside the SDK (outside _test.go): "pkgalias.Name" -> count, per importing package
	modelUses = map[string]int{}
)

// sourceHas reports whether a non-test file of the package below pkg/c8y/api
// contains needle. It finds package-level vars, which the type list does not
// hold.
func sourceHas(pkgDir, needle string) bool {
	files, _ := filepath.Glob(filepath.Join(rootDir(), pkgDir, "*.go"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		if b, err := os.ReadFile(f); err == nil && strings.Contains(string(b), needle) {
			return true
		}
	}
	return false
}

func main() {
	sdk := flag.String("sdk", ".", "go-c8y checkout")
	uses := flag.String("uses", "", "cli-uses.tsv written by callsites.go (optional)")
	out := flag.String("out", ".", "output directory")
	flag.Parse()

	root := filepath.Join(*sdk, "pkg", "c8y", "api")
	load(root)
	scanModelUses(filepath.Join(*sdk, "pkg"))

	api04()
	api06()
	api07()
	api08()
	api10()
	api11()
	api15()
	api18()
	api20()
	api21()

	cli := map[string]int{}
	if *uses != "" {
		cli = readUses(*uses)
	}
	exc := readExceptions(filepath.Join(root, "service_shape_exceptions_test.go"))
	writeTSV(filepath.Join(*out, "changes.tsv"))
	open := writeReport(filepath.Join(*out, "report.md"), cli, *uses != "", exc)
	if open > 0 {
		fmt.Fprintf(os.Stderr, "%d row(s) are neither done nor a permanent exception\n", open)
		os.Exit(1)
	}
}

// ---------------------------------------------------------------- loading

func load(root string) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "internal" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, filepath.Dir(p))
		pkg := filepath.ToSlash(rel)
		if pkg == "." {
			pkg = "api"
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				x := fn{pkg: pkg, name: d.Name.Name}
				if d.Recv != nil {
					x.recv = strings.TrimPrefix(types.ExprString(d.Recv.List[0].Type), "*")
					if !ast.IsExported(x.recv) {
						continue
					}
				}
				for _, f := range d.Type.Params.List {
					t := types.ExprString(f.Type)
					_, variadic := f.Type.(*ast.Ellipsis)
					if len(f.Names) == 0 {
						x.params = append(x.params, param{"", t, variadic})
					}
					for _, n := range f.Names {
						x.params = append(x.params, param{n.Name, t, variadic})
					}
				}
				if d.Type.Results != nil {
					for _, f := range d.Type.Results.List {
						if len(f.Names) > 0 {
							x.namedResults = true
						}
						n := len(f.Names)
						if n == 0 {
							n = 1
						}
						for i := 0; i < n; i++ {
							x.results = append(x.results, types.ExprString(f.Type))
						}
					}
				}
				funcs = append(funcs, x)
			case *ast.GenDecl:
				for _, s := range d.Specs {
					ts, ok := s.(*ast.TypeSpec)
					if !ok || !ts.Name.IsExported() {
						continue
					}
					t := &typ{pkg: pkg, name: ts.Name.Name, kind: "named", target: types.ExprString(ts.Type), generated: strings.HasPrefix(filepath.Base(p), "zz_generated")}
					if ts.Assign.IsValid() {
						t.kind = "alias"
					}
					if st, ok := ts.Type.(*ast.StructType); ok && !ts.Assign.IsValid() {
						t.kind = "struct"
						for _, f := range st.Fields.List {
							ft := types.ExprString(f.Type)
							if len(f.Names) == 0 {
								// An embedded field is named after its type.
								en := strings.TrimPrefix(ft, "*")
								en = en[strings.LastIndex(en, ".")+1:]
								t.fields = append(t.fields, field{en, ft, true})
							}
							for _, n := range f.Names {
								t.fields = append(t.fields, field{n.Name, ft, false})
							}
						}
					}
					typesBy[pkg+"."+t.name] = t
					tlist = append(tlist, t)
				}
			}
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	sort.SliceStable(funcs, func(i, j int) bool { return key(funcs[i]) < key(funcs[j]) })
	sort.SliceStable(tlist, func(i, j int) bool { return tlist[i].pkg+"."+tlist[i].name < tlist[j].pkg+"."+tlist[j].name })
}

// scanModelUses counts the selector expressions model.X in the SDK (outside
// the model package and outside tests), for api-11.
func scanModelUses(root string) {
	fset := token.NewFileSet()
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		if strings.Contains(filepath.ToSlash(p), "/api/model/") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if se, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := se.X.(*ast.Ident); ok && id.Name == "model" {
					modelUses[se.Sel.Name]++
				}
			}
			return true
		})
		return nil
	})
}

func key(f fn) string {
	if f.recv == "" {
		return f.pkg + "." + f.name
	}
	return f.pkg + "." + f.recv + "." + f.name
}

func sig(f fn) string {
	var ps []string
	for _, p := range f.params {
		t := p.typ
		if p.variadic {
			t = "..." + strings.TrimPrefix(t, "...")
		}
		if p.name == "" {
			ps = append(ps, t)
		} else {
			ps = append(ps, p.name+" "+t)
		}
	}
	r := strings.Join(f.results, ", ")
	if len(f.results) > 1 {
		r = "(" + r + ")"
	}
	return f.name + "(" + strings.Join(ps, ", ") + ") " + r
}

func add(item, k, old, new string) { changes = append(changes, change{item, k, old, new}) }

// ---------------------------------------------------------------- api-21

// coreVerbs are the exact method names that api-04 (Get, Create, Update,
// Delete) and api-15 (the rest) cover; api-21 lists every other request method,
// including the <Verb><Noun> forms (ListByTag, GetOrCreateByName is api-15).
var coreVerbs = map[string]bool{"Get": true, "Create": true, "Update": true, "Delete": true, "List": true, "ListAll": true, "Count": true, "Download": true, "GetOrCreate": true, "Upsert": true}

func isCoreVerb(name string) bool {
	return coreVerbs[name] || strings.HasPrefix(name, "GetOrCreate") || strings.HasPrefix(name, "Upsert") || strings.HasSuffix(name, "Raw")
}

// api21 lists the request methods (they return op.Result or an iterator)
// which are not core verbs and do not have the general shape
// (ctx, <identity string>..., opt <Name>Options). Round 3 gives them that shape.
func api21() {
	for _, f := range funcs {
		if !isService(f.recv) || isCoreVerb(f.name) || f.name == "ResolveID" || strings.HasPrefix(f.name, "Subscribe") {
			continue
		}
		if len(f.results) != 1 || !(strings.HasPrefix(f.results[0], "op.Result[") || strings.HasPrefix(f.results[0], "*pagination.Iterator[") || isIteratorAlias(f.pkg, f.results[0])) {
			continue
		}
		reasons, target := requestShape(f)
		if len(reasons) > 0 {
			add("api-21", key(f), sig(f), target+"  ["+strings.Join(reasons, ",")+"]")
		}
	}
}

// isIteratorAlias reports whether the result type is *<Name> and Name is an
// alias of pagination.Iterator[T] declared in the package (api-08 removes them).
func isIteratorAlias(pkg, result string) bool {
	if !strings.HasPrefix(result, "*") {
		return false
	}
	t := typesBy[pkg+"."+strings.TrimPrefix(result, "*")]
	return t != nil && t.kind == "alias" && strings.HasPrefix(t.target, "pagination.Iterator[")
}

// requestShape is crudShape for a method with an arbitrary name: the options
// type is named <Method>Options.
func requestShape(f fn) ([]string, string) {
	reasons, target := crudShape(f)
	return reasons, target
}

// ---------------------------------------------------------------- api-04

// crudVerbs are the method names whose signature the shape rule fixes:
// (ctx, <identity string>..., opt <X>Options) op.Result[T].
var crudVerbs = map[string]bool{"Get": true, "Create": true, "Update": true, "Delete": true}

// readVerbs are the other core verbs; they are listed only when they lack an options struct.
var readVerbs = map[string]bool{"List": true, "ListAll": true, "Count": true, "Download": true}

// singletons address one resource without an identity (the current user, ...).
var singletons = map[string]bool{
	"applications/currentapplication": true, "microservices/currentmicroservice": true,
	"tenants/currenttenant": true, "users/currentuser": true, "users/currentuser/totp": true,
	"trustedcertificates/certificateauthority": true, // one CA certificate per tenant
}

func isService(recv string) bool { return strings.HasSuffix(recv, "Service") }

func optionsType(t string) bool {
	t = t[strings.LastIndex(t, ".")+1:]
	return strings.HasSuffix(t, "Options")
}

func api04() {
	for _, f := range funcs {
		if !isService(f.recv) {
			continue
		}
		if strings.HasSuffix(f.name, "Raw") {
			base := strings.TrimSuffix(f.name, "Raw")
			add("api-04", key(f), sig(f), "deleted: "+base+"(ctx, ..., opt "+base+"Options{Body: body})")
			continue
		}
		if readVerbs[f.name] {
			// List, ListAll, Count and Download have the options struct too; they
			// are only listed when it is missing (the options type may be shared).
			if reasons, target := crudShape(f); has(reasons, "no-options") {
				if f.name == "ListAll" {
					target = strings.Replace(target, "ListAllOptions", "ListOptions", 1)
				}
				add("api-04", key(f), sig(f), target+"  [no-options]")
			}
			continue
		}
		if !crudVerbs[f.name] {
			continue
		}
		if reasons, target := crudShape(f); len(reasons) > 0 {
			add("api-04", key(f), sig(f), target+"  ["+strings.Join(reasons, ",")+"]")
		}
	}
}

// crudShape returns the reasons a CRUD method breaks the rule and its target signature.
func crudShape(f fn) ([]string, string) {
	var reasons []string
	ps := f.params
	if len(ps) == 0 || ps[0].typ != "context.Context" {
		return []string{"no-ctx"}, "?"
	}
	ps = ps[1:]
	var ids []string
	opt := ""
	body := false
	for i, p := range ps {
		last := i == len(ps)-1
		switch {
		case last && optionsType(p.typ) && !p.variadic && !strings.HasPrefix(p.typ, "*"):
			opt = p.typ
			if strings.Contains(p.typ, ".") {
				reasons = append(reasons, "foreign-options")
			}
		case p.typ == "any" || strings.HasPrefix(p.typ, "map[") || strings.HasPrefix(p.typ, "*"):
			body = true
			reasons = append(reasons, "body-param")
		case p.typ == "string":
			ids = append(ids, idName(p.name))
		case strings.HasSuffix(p.typ, "Ref"):
			ids = append(ids, idName(p.name))
			reasons = append(reasons, "typed-ref")
		case optionsType(p.typ):
			reasons = append(reasons, "options-not-last")
			opt = p.typ
		default:
			reasons = append(reasons, "extra-param:"+p.name)
		}
	}
	verb := f.name
	want := verb + "Options"
	if noun, ok := strings.CutPrefix(verb, "ListAll"); ok && noun != "" {
		want = "List" + noun + "Options" // ListAll<Noun> shares the options of List<Noun>
	}
	if opt == "" || has(reasons, "options-not-last") {
		if opt == "" {
			reasons = append(reasons, "no-options")
		}
	} else if !strings.Contains(opt, ".") && opt != want {
		reasons = append(reasons, "options-name")
	}
	if len(ids) == 0 && verb != "Create" && !singletons[f.pkg] {
		if moved := identityInOptions(f.pkg, opt); len(moved) > 0 {
			reasons = append(reasons, "identity-in-options")
			ids = moved
		}
	}
	var tp []string
	tp = append(tp, "ctx")
	for _, id := range ids {
		tp = append(tp, id+" string")
	}
	tp = append(tp, "opt "+want)
	target := verb + "(" + strings.Join(tp, ", ") + ")"
	if body {
		target += " with opt.Body"
	}
	sort.Strings(reasons)
	return reasons, target
}

// identityOrder is the order of the identity fields which move out of an
// options struct: parent scope first, the resource last.
var identityOrder = []string{"ManagedObjectID", "Category", "Type", "ExternalID", "ConfigurationID", "Fingerprint", "ID", "Key", "Name"}

func identityInOptions(pkg, opt string) []string {
	t := typesBy[pkg+"."+opt]
	if t == nil {
		return nil
	}
	present := map[string]bool{}
	for _, fl := range t.fields {
		present[fl.name] = true
	}
	var out []string
	for _, n := range identityOrder {
		if !present[n] || (n == "Type" && !present["ExternalID"]) {
			continue
		}
		if n == "Type" {
			out = append(out, "externalType")
			continue
		}
		out = append(out, idName(n))
	}
	return out
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func idName(n string) string {
	switch n {
	case "", "ID", "Id":
		return "id"
	case "identifier", "ref":
		return "ref"
	case "ManagedObjectID":
		return "managedObjectID"
	case "ExternalID":
		return "externalID"
	case "ConfigurationID":
		return "configurationID"
	}
	return strings.ToLower(n[:1]) + n[1:]
}

// ---------------------------------------------------------------- api-06

func api06() {
	for _, f := range funcs {
		if f.name != "ResolveID" || len(f.params) < 2 {
			continue
		}
		var reasons []string
		ps := f.params[1:]
		last := ps[len(ps)-1]
		if last.typ != "map[string]any" {
			reasons = append(reasons, "no-meta")
		} else {
			ps = ps[:len(ps)-1]
		}
		ref := ps[len(ps)-1]
		if ref.name != "ref" {
			reasons = append(reasons, "param-name:"+ref.name)
		}
		if ref.typ != "string" {
			reasons = append(reasons, "typed-ref")
		}
		scope := []string{}
		for _, p := range ps[:len(ps)-1] {
			if p.name == "tenant" {
				reasons = append(reasons, "tenant-param")
			} else {
				scope = append(scope, idName(p.name)+" string")
			}
		}
		if f.namedResults {
			reasons = append(reasons, "named-results")
		}
		// DeviceResolver stays exported: the services of other packages hold it
		if !isService(f.recv) && f.recv != "DeviceResolver" {
			reasons = append(reasons, "exported-resolver-type")
		}
		if len(reasons) == 0 {
			continue
		}
		target := "ResolveID(ctx, " + strings.Join(append(scope, "ref string"), ", ") + ", meta map[string]any) (string, error)"
		if !isService(f.recv) && f.recv != "DeviceResolver" {
			target = "unexported (use the service's ResolveID)"
		}
		sort.Strings(reasons)
		add("api-06", key(f), sig(f), target+"  ["+strings.Join(reasons, ",")+"]")
	}
	for _, t := range tlist {
		if t.name == "Resolver" && t.kind == "struct" && t.pkg != "source" {
			add("api-06", t.pkg+"."+t.name, "type Resolver struct", "unexported")
		}
		for _, fl := range t.fields {
			if fl.name == "Resolver" && fl.typ == "*Resolver" {
				add("api-06", t.pkg+"."+t.name+"."+fl.name, "field Resolver *Resolver", "unexported")
			}
		}
		if strings.HasPrefix(t.name, "ErrAmbiguous") {
			add("api-06", t.pkg+"."+t.name, t.name, "deleted: core.ErrAmbiguous / *core.AmbiguousError")
		}
	}
	// Package-level vars are not types; dtm.ErrAmbiguousAssetRef is a var. The
	// rows disappear when the change is done.
	if sourceHas("dtm", "ErrAmbiguousAssetRef =") {
		add("api-06", "dtm.ErrAmbiguousAssetRef", "var ErrAmbiguousAssetRef", "deleted: errors.Is(err, core.ErrAmbiguous)")
	}
	if !sourceHas("core", "ErrAmbiguous =") {
		add("api-06", "core.ErrAmbiguous", "-", "new: var ErrAmbiguous")
	}
	if !sourceHas("core", "type AmbiguousError struct") {
		add("api-06", "core.AmbiguousError", "-", "new: type AmbiguousError struct{Resource, Reference string; Matches []string}")
	}
}

// ---------------------------------------------------------------- api-07

func isRefType(pkg, name string) bool {
	t := typesBy[pkg+"."+name]
	return t != nil && strings.HasSuffix(name, "Ref") && (t.target == "string" || t.target == "struct{}")
}

func refTypeOf(pkg, typ string) bool {
	typ = strings.TrimPrefix(typ, "...")
	typ = strings.TrimPrefix(typ, "*")
	if i := strings.Index(typ, "."); i >= 0 {
		alias, name := typ[:i], typ[i+1:]
		for _, t := range tlist {
			if t.name == name && strings.HasSuffix(t.pkg, alias) {
				return isRefType(t.pkg, name)
			}
		}
		return false
	}
	return isRefType(pkg, typ)
}

func api07() {
	for _, t := range tlist {
		if isRefType(t.pkg, t.name) {
			add("api-07", t.pkg+"."+t.name, "type "+t.name+" "+t.target, "deleted: references are plain strings")
		}
	}
	for _, f := range funcs {
		if f.recv != "" && isRefType(f.pkg, f.recv) {
			add("api-07", key(f), "("+f.recv+") "+sig(f), "package func "+f.name+"(...) string")
			continue
		}
		if f.recv == "" && f.name == "NewRef" {
			add("api-07", key(f), sig(f), "deleted")
			continue
		}
		if f.recv == "" && len(f.results) == 1 && refTypeOf(f.pkg, f.results[0]) {
			name := f.name
			if strings.HasPrefix(name, "AssetBy") {
				name = strings.TrimPrefix(name, "Asset")
			}
			add("api-07", key(f), sig(f), name+"(...) string")
			continue
		}
		if f.name == "ResolveID" {
			continue // api-06
		}
		for _, p := range f.params {
			if refTypeOf(f.pkg, p.typ) && !crudVerbs[f.name] {
				add("api-07", key(f), sig(f), "parameter "+p.name+" becomes string")
				break
			}
		}
	}
	for _, t := range tlist {
		for _, fl := range t.fields {
			if !fl.embedded && refTypeOf(t.pkg, fl.typ) {
				add("api-07", t.pkg+"."+t.name+"."+fl.name, fl.name+" "+fl.typ, fl.name+" string")
			}
		}
	}
}

// ---------------------------------------------------------------- api-08

func api08() {
	aliases := map[string]string{}
	for _, t := range tlist {
		if t.kind == "alias" && strings.HasPrefix(t.target, "pagination.Iterator[") {
			add("api-08", t.pkg+"."+t.name, "type "+t.name+" = "+t.target, "deleted: use *"+t.target)
			aliases[t.pkg+"."+t.name] = t.target
		}
	}
	for _, f := range funcs {
		if len(f.results) != 1 || !strings.HasPrefix(f.results[0], "*") {
			continue
		}
		r := strings.TrimPrefix(f.results[0], "*")
		if target, ok := aliases[f.pkg+"."+r]; ok {
			add("api-08", key(f), sig(f), "returns *"+target)
		}
	}
}

// ---------------------------------------------------------------- api-10

func api10() {
	for _, t := range tlist {
		if t.kind != "struct" || !strings.HasSuffix(t.name, "Options") {
			continue
		}
		for _, fl := range t.fields {
			k := t.pkg + "." + t.name + "." + fl.name
			switch {
			case fl.name == "TenantID":
				add("api-10", k, "TenantID "+fl.typ, "Tenant string")
			case fl.name == "SkipCascade":
				add("api-10", k, "SkipCascade "+fl.typ, "ForceCascade *bool (nil keeps the default forceCascade=true)")
			case fl.name == "ForceCascade" && fl.typ != "*bool":
				add("api-10", k, "ForceCascade "+fl.typ, "ForceCascade *bool")
			case fl.name == "Status" && fl.typ == "string":
				add("api-10", k, "Status string", "Status <typed enum>")
			case fl.name == "ManagedObjectID" && fl.typ == "string":
				add("api-10", k, "ManagedObjectID string", "unchanged type; resolved like Source (name:, ext:, query:)")
			}
		}
	}
}

// ---------------------------------------------------------------- api-11

func api11() {
	for _, f := range funcs {
		if f.pkg == "configuration" {
			add("api-11", key(f), sig(f), "deleted: package configuration; use Client.Repository.Configuration")
		}
	}
	for _, t := range tlist {
		if t.pkg == "configuration" {
			add("api-11", t.pkg+"."+t.name, "type "+t.name, "deleted: package configuration")
		}
		for _, fl := range t.fields {
			if t.pkg == "api" && t.name == "Client" && fl.name == "Configuration" {
				add("api-11", "api.Client.Configuration", "Configuration *configuration.Service", "deleted: use Client.Repository.Configuration")
			}
		}
	}
	fragmentKeys := map[string]bool{}
	for _, f := range funcs {
		if f.name == "FragmentKey" && f.recv != "" {
			fragmentKeys[f.pkg+"."+f.recv] = true
		}
	}
	// model types which jsonmodels also defines.
	jm := jsonmodelTypes()
	for _, t := range tlist {
		// Generated types and types with a FragmentKey method are fragments
		// (c8y_Firmware, ...), not request copies of a jsonmodels type.
		if t.pkg != "model" || t.kind != "struct" || !jm[t.name] || t.generated || fragmentKeys["model."+t.name] {
			continue
		}
		if n := modelUses[t.name]; n == 0 {
			add("api-11", "model."+t.name, "type "+t.name+" struct (0 uses outside model)", "deleted")
		} else {
			add("api-11", "model."+t.name, fmt.Sprintf("type %s struct (%d uses outside model)", t.name, n), "kept as request type, documented; or replaced by jsonmodels."+t.name)
		}
	}
	// enums declared in more than one of spec, types, model.
	homes := map[string][]string{}
	for _, t := range tlist {
		if (t.pkg == "spec" || t.pkg == "types" || t.pkg == "model") && (t.kind == "named" || t.kind == "alias") && t.target == "string" {
			homes[t.name] = append(homes[t.name], t.pkg)
		}
	}
	for name, h := range homes {
		if len(h) < 2 {
			continue
		}
		sort.Strings(h)
		for _, p := range h {
			if p == "model" {
				add("api-11", p+"."+name, "enum "+name+" in "+strings.Join(h, ", "), "moved: types."+name+" (spec keeps its generated untyped alias)")
			}
		}
	}
}

func jsonmodelTypes() map[string]bool {
	out := map[string]bool{}
	dir := filepath.Join(filepath.Dir(rootDir()), "jsonmodels")
	entries, _ := os.ReadDir(dir)
	fset := token.NewFileSet()
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok {
				for _, s := range g.Specs {
					if ts, ok := s.(*ast.TypeSpec); ok {
						out[ts.Name.Name] = true
					}
				}
			}
		}
	}
	return out
}

var sdkRoot string

func rootDir() string {
	if sdkRoot == "" {
		sdkRoot = filepath.Join(flag.Lookup("sdk").Value.String(), "pkg", "c8y", "api")
	}
	return sdkRoot
}

// ---------------------------------------------------------------- api-15

var getOrCreateRe = regexp.MustCompile(`^(GetOrCreate|Upsert)(.+)$`)

func api15() {
	for _, f := range funcs {
		if !isService(f.recv) {
			continue
		}
		res := strings.Join(f.results, ",")
		switch {
		case strings.Contains(res, "core.BinaryResponse") && !strings.HasPrefix(f.name, "Download") && f.name != "Export":
			add("api-15", key(f), sig(f), "Download(...) (returns raw bytes)")
		case strings.HasPrefix(f.name, "List") && strings.HasSuffix(f.name, "All") && f.name != "ListAll":
			add("api-15", key(f), sig(f), "ListAll"+strings.TrimSuffix(strings.TrimPrefix(f.name, "List"), "All"))
		case strings.HasPrefix(f.name, "List") && !strings.HasPrefix(f.name, "ListAll") && strings.Contains(f.name, "All"):
			add("api-15", key(f), sig(f), "rename without All (All is reserved for the ListAll iterators)")
		case getOrCreateRe.MatchString(f.name) && !strings.HasSuffix(f.name, "Raw"):
			m := getOrCreateRe.FindStringSubmatch(f.name)
			add("api-15", key(f), sig(f), m[1]+"(ctx, [parent string,] ref string, opt CreateOptions)")
		case (f.name == "GetOrCreate" || f.name == "Upsert") && !getOrCreateShape(f):
			add("api-15", key(f), sig(f), f.name+"(ctx, [parent string,] ref string, opt CreateOptions)")
		case f.name == "Subscribe" && f.pkg == "alarms":
			add("api-15", key(f), sig(f), "deleted: use SubscribeStream (as events, measurements, operations)")
		}
	}
}

// getOrCreateShape reports whether GetOrCreate or Upsert has the shape
// (ctx, [parent string,] ref string, opt Create<Noun>Options); a package of a
// single resource has no ref.
func getOrCreateShape(f fn) bool {
	ps := f.params
	min := 3
	if singletons[f.pkg] {
		min = 2
	}
	if len(ps) < min || ps[0].typ != "context.Context" {
		return false
	}
	last := ps[len(ps)-1]
	if !strings.HasPrefix(last.typ, "Create") || !strings.HasSuffix(last.typ, "Options") || last.variadic {
		return false
	}
	for _, p := range ps[1 : len(ps)-1] {
		if p.typ != "string" {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- api-18

// valueGetters are the request values a wrapper library needs to read back.
var valueGetters = map[string]bool{"Tenant": true, "ProcessingMode": true, "ExtraHeaders": true, "ExtraQueryParams": true}

var boolSwitches = map[string]bool{"WithNoAuth": true, "WithConflictAsError": true, "WithNotFoundAsError": true, "WithApprovalScope": true}

func api18() {
	have := map[string]bool{}
	for _, f := range funcs {
		if f.pkg == "api" && f.recv == "" {
			have[f.name] = true
		}
	}
	for _, f := range funcs {
		if f.pkg != "api" || f.recv != "" || !strings.HasPrefix(f.name, "With") || len(f.params) == 0 || f.params[0].typ != "context.Context" {
			continue
		}
		if len(f.results) != 1 || f.results[0] != "context.Context" {
			continue
		}
		base := strings.TrimPrefix(f.name, "With")
		if strings.HasPrefix(base, "ProcessingMode") && base != "ProcessingMode" {
			continue // documented shortcuts of WithProcessingMode
		}
		if boolSwitches[f.name] && len(f.params) == 1 {
			add("api-18", key(f), sig(f), f.name+"(ctx context.Context, enabled bool) context.Context")
		}
		isBool := boolSwitches[f.name] || (len(f.params) == 2 && f.params[1].typ == "bool")
		if isBool {
			if !have["Is"+base] {
				add("api-18", "api.Is"+base, "-", "new: Is"+base+"(ctx) bool")
			}
			continue
		}
		if !valueGetters[base] {
			continue // hooks and handlers have no public getter
		}
		if !have[base+"FromContext"] && !have[base] {
			add("api-18", "api."+base+"FromContext", "-", "new or renamed getter: "+base+"FromContext(ctx) ("+strings.TrimPrefix(f.params[len(f.params)-1].typ, "...")+", bool)")
		}
	}
	for name := range have {
		if strings.HasPrefix(name, "Should") {
			add("api-18", "api."+name, name+"(ctx) bool", "Is"+strings.TrimPrefix(name, "Should")+"(ctx) bool")
		}
	}
	for _, name := range []string{"ProcessingMode", "ExtraHeaders", "ExtraQueryParams"} {
		if have[name] {
			add("api-18", "api."+name, name+"(ctx)", name+"FromContext(ctx)")
		}
	}
}

// ---------------------------------------------------------------- api-20

func api20() {
	for _, t := range tlist {
		if t.kind != "struct" || !isService(t.name) {
			continue
		}
		for _, fl := range t.fields {
			k := t.pkg + "." + t.name + "." + fl.name
			switch {
			case fl.embedded && strings.HasSuffix(fl.typ, ".Service"):
				add("api-20", k, "embedded "+fl.typ, "named field Items *"+fl.typ)
			case !fl.embedded && ast.IsExported(fl.name) && strings.HasSuffix(fl.typ, "Service") && !strings.HasPrefix(fl.typ, "*"):
				add("api-20", k, fl.name+" "+fl.typ, fl.name+" *"+fl.typ)
			case fl.name == "DeviceResolver":
				add("api-20", k, fl.name+" "+fl.typ, "unexported")
			}
		}
	}
	for _, f := range funcs {
		if f.recv == "" && strings.HasPrefix(f.name, "New") && strings.HasSuffix(f.name, "Service") {
			for _, p := range f.params {
				if strings.Contains(p.typ, "httpcore.") {
					add("api-20", key(f), sig(f), "unexported (newService); the Client is the only entry point")
					break
				}
			}
		}
	}
}

// ---------------------------------------------------------------- output

func readUses(path string) map[string]int {
	out := map[string]int{}
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\t")
		if len(parts) < 2 {
			continue
		}
		n, _ := strconv.Atoi(parts[1])
		out[parts[0]] = n
	}
	return out
}

func writeTSV(path string) {
	var b strings.Builder
	b.WriteString("# item\tkey\told\tnew\n")
	for _, c := range changes {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", c.item, c.key, c.old, c.new)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
}

var titles = map[string]string{
	"api-04": "CRUD shape (Get, Create, Update, Delete; Raw variants; List and Download without options)",
	"api-06": "ResolveID signature and ambiguity error",
	"api-07": "References are strings",
	"api-08": "Iterator aliases",
	"api-10": "Same concept, same option field",
	"api-11": "One Configuration service, one model type, one enum home",
	"api-15": "Method names",
	"api-18": "Context option helpers",
	"api-20": "Sub-service shape and constructors",
	"api-21": "Request methods outside the core verbs (round 3)",
}

// readExceptions returns shapeExceptions of the drift test (key -> reason),
// read from the source of service_shape_exceptions_test.go.
func readExceptions(path string) map[string]string {
	out := map[string]string{}
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		panic(err)
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, sp := range g.Specs {
			vs, ok := sp.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "shapeExceptions" || len(vs.Values) != 1 {
				continue
			}
			lit, ok := vs.Values[0].(*ast.CompositeLit)
			if !ok {
				continue
			}
			for _, e := range lit.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				k, err1 := strconv.Unquote(kv.Key.(*ast.BasicLit).Value)
				v, err2 := strconv.Unquote(kv.Value.(*ast.BasicLit).Value)
				if err1 == nil && err2 == nil {
					out[k] = v
				}
			}
		}
	}
	return out
}

// status says what became of a row: "done" (the target is met), "permanent:
// <reason>" (an entry of shapeExceptions, or a kept request type) or "open".
func status(c change, exc map[string]string) string {
	if r, ok := exc[c.key]; ok {
		return r
	}
	switch {
	case strings.HasPrefix(c.new, "unchanged type"):
		return "done: the type is kept, the fields are resolved like Source"
	case strings.HasPrefix(c.new, "kept as request type"):
		return "permanent: a request type which a service uses (R6)"
	}
	return "open"
}

// writeReport writes report.md and returns the number of open rows.
func writeReport(path string, cli map[string]int, haveCLI bool, exc map[string]string) int {
	var b strings.Builder
	b.WriteString("<!-- Generated by inventory/shapes.go; do not edit. -->\n# Inventory\n\n")
	b.WriteString("One row per exported identifier that changes. `CLI uses` counts the uses in go-c8y-cli v3 (non-test files, from callsites.go); `CLI edits` counts only the uses which stop compiling, so they must be edited (`edit` column below). A use can be counted under two items (a Raw method is api-04 and api-11).\n\n")
	b.WriteString("`Status` says what became of each row: `done`, a `permanent` exception with its reason (an entry of `shapeExceptions` in `pkg/c8y/api/service_shape_exceptions_test.go`, read by the generator), or `open`. The generator fails while a row is open.\n\n")
	b.WriteString("| Item | Changes | Open | CLI uses | CLI edits |\n|---|---:|---:|---:|---:|\n")
	totalOpen := 0
	items := []string{"api-04", "api-06", "api-07", "api-08", "api-10", "api-11", "api-15", "api-18", "api-20", "api-21"}
	for _, it := range items {
		n, u, e, o := 0, 0, 0, 0
		for _, c := range changes {
			if c.item == it {
				n++
				if status(c, exc) == "open" {
					o++
				}
				u += cli[c.key]
				if editNeeded(c) {
					e += cli[c.key]
				}
			}
		}
		us, es := strconv.Itoa(u), strconv.Itoa(e)
		if !haveCLI {
			us, es = "-", "-"
		}
		totalOpen += o
		fmt.Fprintf(&b, "| %s %s | %d | %d | %s | %s |\n", it, titles[it], n, o, us, es)
	}
	seen := map[string]bool{}
	tu, te := 0, 0
	for _, c := range changes {
		if seen[c.key] {
			continue
		}
		seen[c.key] = true
		tu += cli[c.key]
		if editNeeded(c) {
			te += cli[c.key]
		}
	}
	fmt.Fprintf(&b, "| All items (each key once) | %d | %d | %d | %d |\n", len(seen), totalOpen, tu, te)
	for _, it := range items {
		fmt.Fprintf(&b, "\n## %s %s\n\n| Key | Now | Target | Edit | CLI | Status |\n|---|---|---|---|---:|---|\n", it, titles[it])
		for _, c := range changes {
			if c.item != it {
				continue
			}
			us := strconv.Itoa(cli[c.key])
			if !haveCLI {
				us = "-"
			}
			ed := "no"
			if editNeeded(c) {
				ed = "yes"
			}
			fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s | %s | %s |\n", c.key, esc(c.old), esc(c.new), ed, us, esc(status(c, exc)))
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
	return totalOpen
}

// editNeeded reports whether a use of the key in a consumer has to be edited
// (a compile error after the change), as opposed to a change which keeps every
// call compiling (a renamed parameter, an alias which goes away behind an
// unchanged type, a value field which becomes a pointer, a new getter).
func editNeeded(c change) bool {
	reasons := ""
	if i := strings.LastIndex(c.new, "["); i >= 0 {
		reasons = c.new[i:]
	}
	has := func(rs ...string) bool {
		for _, r := range rs {
			if strings.Contains(reasons, r) {
				return true
			}
		}
		return false
	}
	switch c.item {
	case "api-04":
		if reasons == "" {
			return true
		}
		return has("no-options", "body-param", "typed-ref", "identity-in-options", "extra-param", "options-not-last")
	case "api-06":
		if strings.HasPrefix(c.new, "new:") {
			return false
		}
		if reasons == "" {
			return true
		}
		return has("no-meta", "tenant-param", "typed-ref", "exported-resolver-type")
	case "api-07":
		parts := strings.Split(c.key, ".")
		return !(len(parts) == 3 && strings.HasSuffix(c.new, " string") && !strings.Contains(c.old, "("))
	case "api-08":
		return !strings.HasPrefix(c.new, "returns ")
	case "api-10":
		return !strings.HasPrefix(c.new, "unchanged")
	case "api-18":
		return !strings.HasPrefix(c.new, "new:")
	case "api-20":
		return !(strings.Contains(c.new, " *") && !strings.Contains(c.old, "embedded") && !strings.Contains(c.old, "("))
	}
	return true
}

func esc(s string) string { return strings.ReplaceAll(s, "|", "\\|") }
