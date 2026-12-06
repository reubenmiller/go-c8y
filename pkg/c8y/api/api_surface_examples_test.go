package api

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An Example function, a program under examples/ and a Go block of README.md
// or docs/ SHALL NOT drop an op.Result: a statement which calls a method of the
// client that returns op.Result and ignores the value is a violation, with no
// allow-list (openspec/specs/public-surface, "Examples can be copied").
//
// The calls are found by their selector chain, rooted at the variable which
// holds the client (assigned from api.NewClient or api.NewClientFromEnvironment,
// or named client), and resolved against the type of Client with reflection, so
// that a statement such as client.Close() is not a violation.

var clientType = reflect.TypeOf((*Client)(nil))

// returnsResult reports whether the method named by the chain (the selectors
// after the client variable) returns an op.Result.
func returnsResult(chain []string) bool {
	if len(chain) < 2 {
		return false
	}
	t := clientType
	for _, name := range chain[:len(chain)-1] {
		st := t
		for st.Kind() == reflect.Pointer {
			st = st.Elem()
		}
		if st.Kind() != reflect.Struct {
			return false
		}
		f, ok := st.FieldByName(name)
		if !ok {
			return false
		}
		t = f.Type
	}
	m, ok := t.MethodByName(chain[len(chain)-1])
	if !ok {
		return false
	}
	for i := 0; i < m.Type.NumOut(); i++ {
		out := m.Type.Out(i)
		if strings.HasSuffix(out.PkgPath(), "/pkg/c8y/op") && strings.HasPrefix(out.Name(), "Result[") {
			return true
		}
	}
	return false
}

// selectorChain returns the root identifier and the selectors of a.b.c(...).
func selectorChain(call *ast.CallExpr) (root string, chain []string) {
	e := call.Fun
	for {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			chain = append([]string{x.Sel.Name}, chain...)
			e = x.X
		case *ast.Ident:
			return x.Name, chain
		default:
			return "", nil
		}
	}
}

// clientVars returns the names of the variables assigned from api.NewClient*.
func clientVars(n ast.Node) map[string]bool {
	vars := map[string]bool{"client": true}
	ast.Inspect(n, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 || len(as.Lhs) == 0 {
			return true
		}
		call, ok := as.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "NewClient") {
			if id, ok := as.Lhs[0].(*ast.Ident); ok {
				vars[id.Name] = true
			}
		}
		return true
	})
	return vars
}

// droppedCall is a statement which calls a method returning op.Result and drops
// the value.
type droppedCall struct {
	file string
	line int
	call string
}

func (d droppedCall) String() string {
	return fmt.Sprintf("%s:%d: %s drops its op.Result", d.file, d.line, d.call)
}

// droppedResults returns the statements under n which drop an op.Result.
func droppedResults(fset *token.FileSet, n ast.Node) []droppedCall {
	vars := clientVars(n)
	var out []droppedCall
	ast.Inspect(n, func(n ast.Node) bool {
		es, ok := n.(*ast.ExprStmt)
		if !ok {
			return true
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			return true
		}
		if root, chain := selectorChain(call); vars[root] && returnsResult(chain) {
			pos := fset.Position(es.Pos())
			out = append(out, droppedCall{file: pos.Filename, line: pos.Line, call: root + "." + strings.Join(chain, ".")})
		}
		return true
	})
	return out
}

// exampleViolations scans the Example functions of the test files and every
// function of the other files of a Go source file.
func fileViolations(fset *token.FileSet, f *ast.File, testFile bool) []string {
	var out []string
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		if testFile && !strings.HasPrefix(fd.Name.Name, "Example") {
			continue
		}
		for _, d := range droppedResults(fset, fd) {
			out = append(out, d.String())
		}
	}
	return out
}

var goBlock = regexp.MustCompile("(?s)```go\\n(.*?)```")

// markdownViolations scans the Go blocks of a Markdown document. A block is
// parsed as a file, or as the body of a function; a block which is neither
// (a fragment) is skipped.
func markdownViolations(name, doc string) []string {
	var out []string
	for _, m := range goBlock.FindAllStringSubmatchIndex(doc, -1) {
		code := doc[m[2]:m[3]]
		line := strings.Count(doc[:m[2]], "\n") + 1
		fset := token.NewFileSet()
		var node ast.Node
		prefix := "package p\n"
		if f, err := parser.ParseFile(fset, name, prefix+code, parser.SkipObjectResolution); err == nil {
			node = f
		} else {
			prefix = "package p\nfunc _() {\n"
			f, err := parser.ParseFile(fset, name, prefix+code+"\n}", parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			node = f
		}
		// the positions are relative to the parsed text: rebase them onto the document
		first := strings.Count(prefix, "\n") + 1
		for _, d := range droppedResults(fset, node) {
			out = append(out, droppedCall{file: name, line: line + d.line - first, call: d.call}.String())
		}
	}
	return out
}

func TestAPISurfaceRules_ExamplesCheckResults(t *testing.T) {
	root := "../../.."
	var found []string

	err := filepath.WalkDir(filepath.Join(root, "pkg"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		found = append(found, fileViolations(fset, f, true)...)
		return nil
	})
	require.NoError(t, err)

	err = filepath.WalkDir(filepath.Join(root, "examples"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		found = append(found, fileViolations(fset, f, false)...)
		return nil
	})
	require.NoError(t, err)

	docs := []string{filepath.Join(root, "README.md")}
	err = filepath.WalkDir(filepath.Join(root, "docs"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".md") {
			docs = append(docs, path)
		}
		return err
	})
	require.NoError(t, err)
	for _, path := range docs {
		b, rerr := os.ReadFile(path)
		require.NoError(t, rerr)
		found = append(found, markdownViolations(path, string(b))...)
	}

	sort.Strings(found)
	assert.Empty(t, found, "statements of an Example, an example program or a documentation block which drop an op.Result: keep the value and check its Err")
}

// The rule finds what it is written for: a rule which sees nothing would pass
// for the wrong reason.
func TestAPISurfaceRules_ExamplesCheckResultsIsFound(t *testing.T) {
	const bad = `package p

func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		return
	}
	defer client.Close()
	client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{})
}
`
	const good = `package p

func Example() {
	c, err := api.NewClient(api.ClientOptions{})
	if err != nil {
		return
	}
	defer c.Close()
	res := c.ManagedObjects.Create(ctx, managedobjects.CreateOptions{})
	if res.Err != nil {
		return
	}
	c.Close()
}
`
	check := func(src string) []string {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "fixture_test.go", src, parser.SkipObjectResolution)
		require.NoError(t, err)
		return fileViolations(fset, f, true)
	}
	got := check(bad)
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "fixture_test.go:9:")
	assert.Contains(t, got[0], "client.ManagedObjects.Create")
	assert.Empty(t, check(good))

	md := "text\n\n```go\nclient.Alarms.Create(ctx, alarms.CreateOptions{})\n```\n\n```go\nres := client.Alarms.Create(ctx, alarms.CreateOptions{})\n_ = res\n```\n"
	got = markdownViolations("doc.md", md)
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "doc.md:4:")
}
