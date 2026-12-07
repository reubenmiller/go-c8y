package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The doc rules of the public surface (openspec/changes/archive/2026-12-07-followup-fixes, B4):
// every public package has a package comment, and every exported type,
// function, method, variable and constant of every public package has a doc
// comment. There is no allow-list and no exception table: a declaration which
// has nothing to say for a caller is not exported. Both rules read the source
// with go/ast, like the other rules of TestAPISurfaceRules, so no linter is
// needed in CI.

// docViolations returns the public packages under root which have no package
// comment (key <dir below root>) and the exported types, functions, methods,
// variables and constants of every public package which have no doc comment
// (key <dir>.<Name>).
func docViolations(t *testing.T, root string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	fset := token.NewFileSet()
	for dir, files := range publicSourceFiles(t, root) {
		rel, err := filepath.Rel(root, dir)
		require.NoError(t, err)
		rel = filepath.ToSlash(rel)
		hasPackageDoc := false
		sort.Strings(files)
		for _, path := range files {
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			require.NoError(t, err, path)
			if f.Doc != nil && strings.TrimSpace(f.Doc.Text()) != "" {
				hasPackageDoc = true
			}
			for _, d := range f.Decls {
				for _, name := range undocumentedDecls(d) {
					key := rel + "." + name
					out[key] = append(out[key], "has no doc comment")
				}
			}
		}
		if !hasPackageDoc {
			out[rel] = append(out[rel], "has no package comment")
		}
	}
	return out
}

// undocumentedDecls returns the names (Name, or Type.Method) of the exported
// types, functions, methods, variables and constants of d which have no doc
// comment. A method of an unexported type is not part of the surface. A comment
// on a type, var or const group documents every member of it.
func undocumentedDecls(d ast.Decl) []string {
	var names []string
	switch d := d.(type) {
	case *ast.FuncDecl:
		if !d.Name.IsExported() || d.Doc != nil {
			return nil
		}
		if d.Recv == nil || len(d.Recv.List) == 0 {
			return []string{d.Name.Name}
		}
		recv := receiverTypeName(d.Recv.List[0].Type)
		if ast.IsExported(recv) {
			names = append(names, recv+"."+d.Name.Name)
		}
	case *ast.GenDecl:
		for _, s := range d.Specs {
			// a member of a group is documented by its own comment or by the group's
			switch s := s.(type) {
			case *ast.TypeSpec:
				if s.Name.IsExported() && s.Doc == nil && d.Doc == nil {
					names = append(names, s.Name.Name)
				}
			case *ast.ValueSpec:
				if s.Doc != nil || d.Doc != nil {
					continue
				}
				for _, n := range s.Names {
					if n.IsExported() {
						names = append(names, n.Name)
					}
				}
			}
		}
	}
	return names
}

// receiverTypeName returns the type name of a receiver: T for T, *T and *T[P].
func receiverTypeName(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

func TestAPISurfaceRules_Docs(t *testing.T) {
	found := docViolations(t, "../..")
	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assert.Empty(t, keys, "public packages without a package comment, and exported types, functions, methods, variables and constants without a doc comment (document them: there is no exception table)")
}

// The doc rules find what they are written for, on a small tree of packages: a
// rule which sees nothing would pass for the wrong reason.
func TestAPISurfaceRules_DocsAreFound(t *testing.T) {
	root := t.TempDir()
	write := func(path, src string) {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(src), 0o644))
	}
	write("c8y/data/data.go", `package data

// Documented has a comment.
type Documented struct{}

type Missing struct{}

type (
	// Inner is documented.
	Inner int
	Bare  int
)

// A comment on the group documents every type of it.
type (
	GroupA int
	GroupB int
)

func (Documented) NoDoc() {}

// Doc has a comment.
func (Documented) Doc() {}

func (m *Missing) PtrNoDoc() {}

func (g Generic[T]) GenericNoDoc() {}

func Exported() {}

func unexported() {}

type hidden struct{}

func (hidden) Exported() {}

type Generic[T any] struct{}

const MissingConst = 1

var MissingVar, MissingVar2 = 1, 2

// Documented has a comment.
const DocumentedConst = 1

// A comment on the group documents every member of it.
const (
	GroupConstA = iota
	GroupConstB
)

var (
	// OwnVar is documented.
	OwnVar = 1
	BareVar = 2
	unexportedVar = 3
)
`)
	write("c8y/other/other.go", "package other\n\ntype Undocumented struct{}\n")
	write("c8y/documented/doc.go", "// Package documented has a comment.\npackage documented\n")
	write("c8y/spec/spec.go", "package spec\n")
	write("internal/hidden/hidden.go", "package hidden\n")

	got := docViolations(t, root)
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assert.Equal(t, []string{
		"c8y/data",
		"c8y/data.Bare",
		"c8y/data.BareVar",
		"c8y/data.Documented.NoDoc",
		"c8y/data.Exported",
		"c8y/data.Generic",
		"c8y/data.Generic.GenericNoDoc",
		"c8y/data.Missing",
		"c8y/data.Missing.PtrNoDoc",
		"c8y/data.MissingConst",
		"c8y/data.MissingVar",
		"c8y/data.MissingVar2",
		"c8y/other",
		"c8y/other.Undocumented",
	}, keys, "the package comments of data and other, every declaration of both; spec and internal are not public")
}
