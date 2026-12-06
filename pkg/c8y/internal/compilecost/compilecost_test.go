// Package compilecost guards how much code the SDK forces into the packages
// that use it.
//
// Go compiles every method of a generic type for each of its instantiations,
// in every package that refers to them. The SDK has over a hundred
// op.Result[T] instantiations reachable from api.Client, so one more method on
// Result adds over a hundred functions to every importing package, and the
// build time of large programs (go-c8y-cli has hundreds of packages) grows
// with it. A method cannot be removed after the v2.0.0 release without a
// breaking change, so this test catches the growth before it is merged.
package compilecost

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The budgets of the probe package (one function that reads c.BaseURL() from
// an *api.Client). Raise them only for a deliberate API addition, and say why
// in the pull request and in the line below.
//
// History: with Go 1.27.0 the probe compiled 3,940 functions and 1.0 MB of
// text. The closure-returning methods of op.Result, pagination.Iterator and
// stream.Stream, and every Result method with a body, are one-line calls into
// //go:noinline functions (see the op package documentation): 2,870 functions
// and 411 KB on arm64, 517 KB on amd64 (round 5, PR 5a). Six methods of
// op.Result became package functions or were removed (IsError, IsNotFound,
// IsSuccess, IsDeferred, IgnoreStatusCodes, Seq): 2,081 functions and 315 KB
// on arm64 (round 5, PR 5b). The cold build of go-c8y-cli went from 454 to
// about 205 CPU-s.
const (
	// budget is the most functions the probe may contain. The count does not
	// depend on the architecture.
	budget = 2150
	// textBudgetArm64 and textBudgetAmd64 are the most bytes of code (the T and
	// t symbols of go tool nm -size) the probe may contain. The same functions
	// are about 26% larger on amd64 (measured 410,720 and 517,454 bytes before PR 5b, 314,592 bytes on arm64 after it).
	textBudgetArm64 = 330_000
	textBudgetAmd64 = 420_000
)

// textBudget returns the text budget of the architecture of the test.
func textBudget() int {
	if runtime.GOARCH == "arm64" {
		return textBudgetArm64
	}
	return textBudgetAmd64
}

// The generic types whose closures are checked, as they appear in a symbol:
// the package path and the type name.
var checkedTypes = []string{
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op.Result",
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination.Iterator",
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream.Stream",
}

func TestCompiledFunctionBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the api package")
	}
	nm := nmSizes(t, "./probe")
	count, text := 0, 0
	for _, s := range nm {
		count++
		text += s.size
	}
	maxText := textBudget()
	t.Logf("functions compiled into a package that uses api.Client: %d (budget %d), text %d bytes (budget %d on %s)", count, budget, text, maxText, runtime.GOARCH)
	if count > budget {
		t.Errorf("a package that uses api.Client now compiles %d functions, over the budget of %d.\n"+
			"Each method on a generic type such as op.Result costs every importing package one function per instantiation.\n"+
			"Prefer a package function (see the op package documentation), or raise the budget if the addition is deliberate.", count, budget)
	}
	if text > maxText {
		t.Errorf("a package that uses api.Client now compiles %d bytes of code, over the budget of %d.\n"+
			"A method with a body, or a closure which is not //go:noinline, is compiled for every instantiation of its type.\n"+
			"See the op package documentation.", text, maxText)
	}
	for _, msg := range closureCopies(nm, checkedTypes) {
		t.Error(msg)
	}
}

// TestClosureCheckFindsMissingDirective runs the closure check on a fixture
// whose generic types, one with value and one with pointer receivers, each
// have a closure-returning method with the directive (Good) and one without
// (Bad), instantiated for eight types of one shape.
func TestClosureCheckFindsMissingDirective(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the fixture package")
	}
	const lib = "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/compilecost/testdata/fixture/lib."
	msgs := closureCopies(nmSizes(t, "./testdata/fixture/use"), []string{lib + "Box", lib + "PtrBox"})
	if len(msgs) != 2 {
		t.Fatalf("want two messages, for Box.Bad and PtrBox.Bad only, got %d: %q", len(msgs), msgs)
	}
	for i, method := range []string{"lib.Box.Bad:", "lib.PtrBox.Bad:"} {
		for _, want := range []string{method, "closure copies for 1 shapes", "go:noinline"} {
			if !strings.Contains(msgs[i], want) {
				t.Errorf("message %q does not contain %q", msgs[i], want)
			}
		}
	}
}

type symbol struct {
	name string
	size int
}

// nmSizes returns the text symbols (T and t) of the package's export file.
func nmSizes(t *testing.T, pkg string) []symbol {
	t.Helper()
	statModule(t)
	out, err := exec.Command("go", "list", "-export", "-f", "{{.Export}}", pkg).Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	export := strings.TrimSpace(string(out))
	nm, err := exec.Command("go", "tool", "nm", "-size", export).Output()
	if err != nil {
		t.Fatalf("go tool nm: %v", err)
	}
	return parseNM(string(nm))
}

// statModule stats every Go file, go.mod and go.sum of the module. go test
// caches a result as long as the test binary and the files the test process
// opens or stats are unchanged, and it does not see what the go commands run
// by the test read. The test binary does not depend on the SDK, so without
// this a cached pass would hide a change of the SDK, also in CI, which
// restores the build cache.
func statModule(t *testing.T) {
	t.Helper()
	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatalf("go env GOMOD: %v", err)
	}
	root := filepath.Dir(strings.TrimSpace(string(gomod)))
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && path != root && strings.HasPrefix(d.Name(), "."):
			return filepath.SkipDir
		case d.IsDir():
			return nil
		case strings.HasSuffix(path, ".go"), d.Name() == "go.mod", d.Name() == "go.sum":
			_, err = os.Stat(path)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("stat the module files: %v", err)
	}
}

// parseNM reads the lines "address size type name" of go tool nm -size.
func parseNM(nm string) []symbol {
	var out []symbol
	for line := range strings.Lines(nm) {
		fields := strings.Fields(line)
		if len(fields) < 4 || (fields[2] != "T" && fields[2] != "t") {
			continue
		}
		size, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		out = append(out, symbol{name: strings.Join(fields[3:], " "), size: size})
	}
	return out
}

// closureCopies checks, for each method of the generic types, that the number
// of closure symbols (name.funcN) is at most the number of distinct shapes
// (go.shape.* type arguments) of the type: a closure is compiled once per
// shape, not once per instantiation. Copies have the same symbol name, so the
// symbols are counted, not the names. It returns one message per method over
// the limit.
func closureCopies(syms []symbol, types []string) []string {
	c := closureCount{shapes: map[string]map[string]bool{}, copies: map[closureKey]int{}}
	for _, s := range syms {
		for _, typ := range types {
			c.add(s.name, typ)
		}
	}
	var msgs []string
	for k, n := range c.copies {
		if limit := len(c.shapes[k.typ]); n > limit {
			msgs = append(msgs, shortName(k.typ)+"."+k.method+": "+strconv.Itoa(n)+" closure copies for "+
				strconv.Itoa(limit)+" shapes; is //go:noinline missing? See the op package documentation.")
		}
	}
	slices.Sort(msgs)
	return msgs
}

// closureKey names a closure of a method of a generic type.
type closureKey struct{ typ, method, closure string }

// closureCount holds the shapes of each type and the symbols of each closure.
type closureCount struct {
	shapes map[string]map[string]bool // type -> shape type arguments
	copies map[closureKey]int         // closure -> number of symbols
}

// add counts the symbol if it belongs to an instantiation of typ.
func (c closureCount) add(name, typ string) {
	args, rest, ok := splitInstance(name, typ)
	if !ok {
		return
	}
	if strings.Contains(args, "go.shape.") {
		if c.shapes[typ] == nil {
			c.shapes[typ] = map[string]bool{}
		}
		c.shapes[typ][args] = true
	}
	if method, closure, ok := closureOf(rest); ok {
		c.copies[closureKey{typ, method, closure}]++
	}
}

// closureOf splits the text after the type of a method symbol, such as
// ".Items.func1", into the method and the closure ("func1"). It reports false
// for a symbol which is not a closure, and for the body of a range-over-func
// loop in a closure (".Items.func1-range1"), which is not a copy of it.
func closureOf(rest string) (method, closure string, ok bool) {
	method, closure, ok = strings.Cut(strings.TrimPrefix(rest, "."), ".func")
	if !ok || strings.Contains(closure, "-range") {
		return "", "", false
	}
	return method, "func" + closure, true
}

// splitInstance splits the symbol of a method of an instantiation of typ,
// such as "pkg.Result[args].Items.func1" or "pkg.(*Iterator[args]).Seq", into
// the type arguments and the text after the closing bracket (and parenthesis).
// The symbol of a pointer method puts "(*" after the package path, not before
// it. A symbol which only names typ in its type arguments does not match.
func splitInstance(name, typ string) (args, rest string, ok bool) {
	start := -1
	if strings.HasPrefix(name, typ+"[") {
		start = len(typ) + 1
	} else if dot := strings.LastIndex(typ, "."); dot >= 0 {
		if ptr := typ[:dot] + ".(*" + typ[dot+1:] + "["; strings.HasPrefix(name, ptr) {
			start = len(ptr)
		}
	}
	if start < 0 {
		return "", "", false
	}
	depth := 1
	for j := start; j < len(name); j++ {
		switch name[j] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return name[start:j], strings.TrimPrefix(name[j+1:], ")"), true
			}
		}
	}
	return "", "", false
}

// shortName is the type name with its package's last path element: op.Result.
func shortName(typ string) string {
	if i := strings.LastIndex(typ, "/"); i >= 0 {
		return typ[i+1:]
	}
	return typ
}
