//go:build ignore

// callsites counts how often a module (go-c8y-cli) uses each exported
// identifier of github.com/reubenmiller/go-c8y/v2/pkg/c8y/api, in non-test
// files. It type-checks the module, so a use through a variable, a promoted
// method or a struct literal key counts. Run it from the root of the
// go-c8y-cli checkout (it needs golang.org/x/tools, which go-c8y-cli requires):
//
//	GOWORK=off GOFLAGS=-mod=mod go run <go-c8y>/openspec/changes/archive/2026-12-04-one-crud-shape/inventory/callsites.go ./... \
//	    > <go-c8y>/openspec/changes/archive/2026-12-04-one-crud-shape/inventory/cli-uses.tsv
//
// Each output line is: key, count, first locations. Keys use the format of
// shapes.go: <package>.<Receiver>.<Name>, <package>.<Type>.<Field> or
// <package>.<Name>, where <package> is the path below pkg/c8y/api.
package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const apiPath = "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"

func rel(p *types.Package) (string, bool) {
	if p == nil {
		return "", false
	}
	path := p.Path()
	if path == apiPath {
		return "api", true
	}
	if strings.HasPrefix(path, apiPath+"/") {
		r := strings.TrimPrefix(path, apiPath+"/")
		if strings.Contains(r, "/internal") || strings.HasPrefix(r, "internal") {
			return "", false
		}
		return r, true
	}
	return "", false
}

func main() {
	patterns := os.Args[1:]
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if packages.PrintErrors(pkgs) > 0 {
		os.Exit(1)
	}

	// Field owners: every exported struct type of the SDK packages.
	owners := map[*types.Var]string{}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		r, ok := rel(p.Types)
		if !ok {
			return
		}
		scope := p.Types.Scope()
		for _, name := range scope.Names() {
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || !tn.Exported() {
				continue
			}
			st, ok := tn.Type().Underlying().(*types.Struct)
			if !ok {
				continue
			}
			for i := 0; i < st.NumFields(); i++ {
				owners[st.Field(i)] = r + "." + name + "." + st.Field(i).Name()
			}
		}
	})

	counts := map[string]int{}
	where := map[string][]string{}
	note := func(k string, pos string) {
		counts[k]++
		if len(where[k]) < 3 {
			where[k] = append(where[k], pos)
		}
	}
	cwd, _ := os.Getwd()
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		for _, f := range p.Syntax {
			fname := p.Fset.File(f.Pos()).Name()
			if strings.HasSuffix(fname, "_test.go") {
				continue
			}
			short, _ := filepath.Rel(cwd, fname)
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.Ident:
					obj := p.TypesInfo.Uses[x]
					if obj == nil {
						return true
					}
					k := keyOf(obj, owners)
					if k != "" {
						pos := p.Fset.Position(x.Pos())
						note(k, fmt.Sprintf("%s:%d", short, pos.Line))
					}
				case *ast.SelectorExpr:
					// Promoted fields and methods: count the embedded fields passed through.
					sel := p.TypesInfo.Selections[x]
					if sel == nil || len(sel.Index()) < 2 {
						return true
					}
					t := sel.Recv()
					for _, idx := range sel.Index()[:len(sel.Index())-1] {
						if ptr, ok := t.Underlying().(*types.Pointer); ok {
							t = ptr.Elem()
						}
						if ptr, ok := t.(*types.Pointer); ok {
							t = ptr.Elem()
						}
						st, ok := t.Underlying().(*types.Struct)
						if !ok {
							break
						}
						fv := st.Field(idx)
						if k, ok := owners[fv]; ok {
							pos := p.Fset.Position(x.Pos())
							note(k, fmt.Sprintf("%s:%d", short, pos.Line))
						}
						t = fv.Type()
					}
				}
				return true
			})
		}
	}

	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%s\t%d\t%s\n", k, counts[k], strings.Join(where[k], " "))
	}
}

func keyOf(obj types.Object, owners map[*types.Var]string) string {
	r, ok := rel(obj.Pkg())
	if !ok || !obj.Exported() {
		return ""
	}
	switch o := obj.(type) {
	case *types.Func:
		sig, _ := o.Type().(*types.Signature)
		if sig != nil && sig.Recv() != nil {
			t := sig.Recv().Type()
			if ptr, ok := t.(*types.Pointer); ok {
				t = ptr.Elem()
			}
			if named, ok := t.(*types.Named); ok {
				return r + "." + named.Obj().Name() + "." + o.Name()
			}
			return "" // interface method
		}
		return r + "." + o.Name()
	case *types.Var:
		if o.IsField() {
			return owners[o]
		}
		if o.Parent() == o.Pkg().Scope() {
			return r + "." + o.Name()
		}
		return ""
	case *types.TypeName, *types.Const:
		if o.Parent() == o.Pkg().Scope() {
			return r + "." + o.Name()
		}
	}
	return ""
}
