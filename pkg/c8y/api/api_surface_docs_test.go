package api

import (
	"fmt"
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
				for _, msg := range misnamedDocs(fset, d) {
					out[msg] = append(out[msg], "doc comment does not start with the name")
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

// firstWord returns the identifier at the start of text, "" when text starts
// with anything else.
func firstWord(text string) string {
	end := 0
	for end < len(text) {
		c := text[end]
		if c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			end++
			continue
		}
		break
	}
	return text[:end]
}

// misnamedDoc returns a message when the doc comment does not start with one
// of names, and "" when it does (or when there is no comment: that is the other
// rule). A type may have the article A, An or The first.
func misnamedDoc(fset *token.FileSet, doc *ast.CommentGroup, label string, names []string, isType bool) string {
	if doc == nil || len(names) == 0 {
		return ""
	}
	text := strings.TrimSpace(doc.Text())
	first := firstWord(text)
	if isType && (first == "A" || first == "An" || first == "The") {
		first = firstWord(strings.TrimSpace(text[len(first):]))
	}
	for _, n := range names {
		if first == n {
			return ""
		}
	}
	pos := fset.Position(doc.Pos())
	return fmt.Sprintf("%s:%d: the doc comment of %s starts with %q, want %q", filepath.ToSlash(pos.Filename), pos.Line, label, first, names[0])
}

// misnamedDocs returns the doc comments of the exported declarations of d which
// do not start with the name of the declaration. A comment on a group (a type,
// var or const with parentheses) documents its members and is exempt, as in
// undocumentedDecls; a member of a group with its own comment is checked.
func misnamedDocs(fset *token.FileSet, d ast.Decl) []string {
	var out []string
	add := func(msg string) {
		if msg != "" {
			out = append(out, msg)
		}
	}
	switch d := d.(type) {
	case *ast.FuncDecl:
		if !d.Name.IsExported() {
			return nil
		}
		label := d.Name.Name
		if d.Recv != nil && len(d.Recv.List) > 0 {
			recv := receiverTypeName(d.Recv.List[0].Type)
			if !ast.IsExported(recv) {
				return nil
			}
			label = recv + "." + d.Name.Name
		}
		add(misnamedDoc(fset, d.Doc, label, []string{d.Name.Name}, false))
	case *ast.GenDecl:
		for _, s := range d.Specs {
			switch s := s.(type) {
			case *ast.TypeSpec:
				if !s.Name.IsExported() {
					continue
				}
				c := s.Doc
				if !d.Lparen.IsValid() {
					c = d.Doc
				}
				add(misnamedDoc(fset, c, s.Name.Name, []string{s.Name.Name}, true))
			case *ast.ValueSpec:
				var names []string
				for _, n := range s.Names {
					if n.IsExported() {
						names = append(names, n.Name)
					}
				}
				c := s.Doc
				if !d.Lparen.IsValid() {
					c = d.Doc
				}
				add(misnamedDoc(fset, c, strings.Join(names, ", "), names, false))
			}
		}
	}
	return out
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

// DocumentedConst has a comment.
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

// A doc comment starts with the name of the declaration (a type may have an
// article first), and the finding names the file, the line and the expected
// first word. A group comment and an unexported name are exempt.
func TestAPISurfaceRules_DocsStartWithTheName(t *testing.T) {
	root := t.TempDir()
	src := `package data

// Remove things.
func Wrong() {}

// Wrong is right.
func Right() {}

// A Good is a type.
type Good struct{}

// A Bad is a type.
type Fine struct{}

// The Fine type.
type Other struct{}

// Remove removes a thing.
func (Good) Remove() {}

// Delete a thing.
func (Good) Del() {}

// Comment of the group.
var (
	// Own is documented.
	Own = 1
	// Mine, but with a wrong name.
	Yours = 2
	Bare  = 3
)

// ConstA and ConstB share the comment.
const ConstA, ConstB = 1, 2

// Group comment.
const (
	GroupA = iota
	GroupB
)

// 404: a status.
var ErrNotThere = 1

// helper is unexported.
func Helper2() {}

// lower case first word.
func unexported() {}
`
	full := filepath.Join(root, "c8y", "data", "data.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(src), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "c8y", "data", "doc.go"), []byte("// Package data is a fixture.\npackage data\n"), 0o644))

	got := docViolations(t, root)
	var msgs []string
	for k := range got {
		msgs = append(msgs, strings.TrimPrefix(filepath.ToSlash(k), filepath.ToSlash(root)+"/"))
	}
	sort.Strings(msgs)
	want := []string{
		`c8y/data/data.go:3: the doc comment of Wrong starts with "Remove", want "Wrong"`,
		`c8y/data/data.go:6: the doc comment of Right starts with "Wrong", want "Right"`,
		`c8y/data/data.go:12: the doc comment of Fine starts with "Bad", want "Fine"`,
		`c8y/data/data.go:15: the doc comment of Other starts with "Fine", want "Other"`,
		`c8y/data/data.go:21: the doc comment of Good.Del starts with "Delete", want "Del"`,
		`c8y/data/data.go:28: the doc comment of Yours starts with "Mine", want "Yours"`,
		`c8y/data/data.go:42: the doc comment of ErrNotThere starts with "404", want "ErrNotThere"`,
		`c8y/data/data.go:45: the doc comment of Helper2 starts with "helper", want "Helper2"`,
	}
	sort.Strings(want)
	assert.Equal(t, want, msgs, "a function, a method, a type with and without an article, a member of a group, a comment which starts with a number; the group comment, ConstA and ConstB and the unexported name pass")
}

// Every exported service field of Client has its own doc comment, and the
// struct holds no commented-out field.
func TestClientFieldsAreDocumented(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "client.go", nil, parser.ParseComments)
	require.NoError(t, err)
	var fields *ast.FieldList
	var structEnd token.Pos
	var structStart token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok && ts.Name.Name == "Client" {
			if st, ok := ts.Type.(*ast.StructType); ok {
				fields, structStart, structEnd = st.Fields, st.Pos(), st.End()
			}
		}
		return true
	})
	require.NotNil(t, fields, "type Client")
	services := 0
	for _, field := range fields.List {
		for _, name := range field.Names {
			if !name.IsExported() {
				continue
			}
			services++
			assert.NotNil(t, field.Doc, "Client.%s has no doc comment", name.Name)
		}
	}
	assert.Greater(t, services, 30, "the service fields were found")
	for _, cg := range f.Comments {
		if cg.Pos() < structStart || cg.End() > structEnd {
			continue
		}
		for _, c := range cg.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			fieldsOfText := strings.Fields(text)
			if len(fieldsOfText) == 2 && strings.HasPrefix(fieldsOfText[1], "*") && strings.HasSuffix(fieldsOfText[1], "Service") {
				t.Errorf("client.go:%d: a commented-out field in Client: %s", fset.Position(c.Pos()).Line, text)
			}
		}
	}
}
