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

// The doc rules of the public surface (openspec/changes/shape-residue-and-docs,
// design D8): every public package has a package comment, and every exported
// type, function and method of the data layer (model, jsonmodels and jsondoc)
// has a doc comment. Both read the source with go/ast, like the other rules of
// TestAPISurfaceRules, so no linter is needed in CI.

// docRequiredDirs are the packages (the directory below pkg) whose exported
// declarations all need a doc comment: every result goes through them, and
// they are the part of the surface which a reader meets first.
var docRequiredDirs = map[string]bool{
	"c8y/api/model":  true,
	"c8y/jsonmodels": true,
	"c8y/jsondoc":    true,
}

// docExceptions lists the declarations which TestAPISurfaceRules_Docs accepts
// without a doc comment, as <dir below pkg>.<Name> (or <dir>.<Type>.<Method>).
// It is empty for model, jsonmodels and jsondoc, and stays empty.
var docExceptions = map[string]string{}

// docViolations returns the public packages under root which have no package
// comment (key <dir below root>) and the exported types, functions and methods
// of the packages in required which have no doc comment (key <dir>.<Name>).
func docViolations(t *testing.T, root string, required map[string]bool) map[string][]string {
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
			if !required[rel] {
				continue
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
// types, functions and methods of d which have no doc comment. A method of an
// unexported type is not part of the surface.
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
		if d.Tok != token.TYPE {
			return nil
		}
		for _, s := range d.Specs {
			ts := s.(*ast.TypeSpec)
			// a type of a group is documented by its own comment or by the group's
			if ts.Name.IsExported() && ts.Doc == nil && d.Doc == nil {
				names = append(names, ts.Name.Name)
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
	found := docViolations(t, "../..", docRequiredDirs)
	unlisted, stale, bad := checkExceptions(docExceptions, found)
	assert.Empty(t, unlisted, "public packages without a package comment, and exported types, functions and methods of model, jsonmodels and jsondoc without a doc comment (document them: docExceptions stays empty)")
	assert.Empty(t, stale, "docExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "docExceptions entries with a reason which is not allowed")
	for k := range docExceptions {
		// the directory ends at the first dot after the last slash, so that a
		// method entry (<dir>.<Type>.<Method>) is checked like a type entry
		dir := k
		if i := strings.Index(k[strings.LastIndex(k, "/")+1:], "."); i >= 0 {
			dir = k[:strings.LastIndex(k, "/")+1+i]
		}
		assert.False(t, docRequiredDirs[dir], "%s: model, jsonmodels and jsondoc take no exception", k)
	}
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
`)
	write("c8y/other/other.go", "package other\n\ntype Undocumented struct{}\n")
	write("c8y/documented/doc.go", "// Package documented has a comment.\npackage documented\n")
	write("c8y/spec/spec.go", "package spec\n")
	write("internal/hidden/hidden.go", "package hidden\n")

	got := docViolations(t, root, map[string]bool{"c8y/data": true})
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assert.Equal(t, []string{
		"c8y/data",
		"c8y/data.Bare",
		"c8y/data.Documented.NoDoc",
		"c8y/data.Exported",
		"c8y/data.Generic",
		"c8y/data.Generic.GenericNoDoc",
		"c8y/data.Missing",
		"c8y/data.Missing.PtrNoDoc",
		"c8y/other",
	}, keys, "the package comments of data and other, the declarations of data only; spec and internal are not public")
}
