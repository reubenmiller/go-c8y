package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// untaggedQueryFields returns <pkg>.<Type>.<Field> for each exported field
// without a url tag of the struct types which fd passes to
// httpcore.QueryParameters. The type is the one of a parameter, or the one of a
// conversion (QueryParameters(ListOptions(opt))), declared in the package of
// fd. The embedded PaginationOptions and GetOptions carry their own tags.
func untaggedQueryFields(fd *ast.FuncDecl, pkg string, structs map[string]*ast.StructType) []string {
	paramTypes := map[string]string{}
	if fd.Type.Params != nil {
		for _, p := range fd.Type.Params.List {
			for _, n := range p.Names {
				paramTypes[n.Name] = typeIdent(p.Type)
			}
		}
	}
	var out []string
	seen := map[string]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || exprString(call.Fun) != "httpcore.QueryParameters" {
			return true
		}
		arg := call.Args[0]
		if u, ok := arg.(*ast.UnaryExpr); ok {
			arg = u.X
		}
		typeName := ""
		switch x := arg.(type) {
		case *ast.Ident:
			typeName = paramTypes[x.Name]
		case *ast.CallExpr: // a conversion: T(opt)
			typeName = typeIdent(x.Fun)
		case *ast.CompositeLit:
			typeName = typeIdent(x.Type)
		}
		st, ok := structs[pkg+"."+typeName]
		if typeName == "" || !ok || seen[typeName] {
			return true
		}
		seen[typeName] = true
		for _, f := range st.Fields.List {
			if len(f.Names) == 0 { // embedded
				continue
			}
			tag := ""
			if f.Tag != nil {
				tag, _ = strconv.Unquote(f.Tag.Value)
			}
			if _, has := reflect.StructTag(tag).Lookup("url"); has {
				continue
			}
			for _, name := range f.Names {
				if name.IsExported() {
					out = append(out, pkg+"."+typeName+"."+name.Name)
				}
			}
		}
		return true
	})
	return out
}

// typeIdent returns the name of a local type, without * and package.
func typeIdent(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return typeIdent(x.X)
	case *ast.Ident:
		return x.Name
	}
	return ""
}

// The rule finds an untagged field, and accepts tagged ones, "-" included, and
// the embedded options: a rule which sees nothing would pass for the wrong
// reason.
func TestAPISurfaceRules_UntaggedQueryFieldsAreFound(t *testing.T) {
	const src = `package x

type ListOptions struct {
	Owner string
	Name  string ` + "`url:\"name,omitempty\"`" + `
	Path  string ` + "`url:\"-\"`" + `
	pagination.PaginationOptions
}

type Other struct{ Hidden string }

func (s *Service) list(opt ListOptions) { httpcore.QueryParameters(opt) }
func (s *Service) conv(opt Other)       { httpcore.QueryParameters(ListOptions(opt)) }
func (s *Service) ptr(opt *Other)       { httpcore.QueryParameters(opt) }
func (s *Service) none(opt Other)       { other.QueryParameters(opt) }
`
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
	require.NoError(t, err)
	structs := map[string]*ast.StructType{}
	funcs := map[string]*ast.FuncDecl{}
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.GenDecl:
			for _, s := range x.Specs {
				ts := s.(*ast.TypeSpec)
				structs["x."+ts.Name.Name] = ts.Type.(*ast.StructType)
			}
		case *ast.FuncDecl:
			funcs[x.Name.Name] = x
		}
	}
	assert.Equal(t, []string{"x.ListOptions.Owner"}, untaggedQueryFields(funcs["list"], "x", structs))
	assert.Equal(t, []string{"x.ListOptions.Owner"}, untaggedQueryFields(funcs["conv"], "x", structs), "a conversion names the type")
	assert.Equal(t, []string{"x.Other.Hidden"}, untaggedQueryFields(funcs["ptr"], "x", structs), "a pointer")
	assert.Empty(t, untaggedQueryFields(funcs["none"], "x", structs), "another QueryParameters")
}
