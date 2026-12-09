// Package docgate tests tools/scripts/check-doc-snippets.sh with fixture files:
// a block which does not compile fails the gate, in a Markdown file and in the
// doc comment of an exported function.
package docgate

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func runGate(t *testing.T, files ...string) (string, error) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	abs := make([]string, len(files))
	for i, f := range files {
		abs[i] = filepath.Join(root, "internal", "pkg", "docgate", "testdata", f)
	}
	cmd := exec.Command("bash", filepath.Join(root, "tools", "scripts", "check-doc-snippets.sh"))
	cmd.Env = append(os.Environ(), "DOC_SNIPPETS_FILES="+strings.Join(abs, " "))
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestDocGate(t *testing.T) {
	if testing.Short() {
		t.Skip("the gate installs goimports and builds each block")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the gate is a bash script for Linux and macOS (the docs job)")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}

	t.Run("good blocks pass", func(t *testing.T) {
		if out, err := runGate(t, "good.md", "good.go"); err != nil {
			t.Fatalf("the gate failed on good blocks: %v\n%s", err, out)
		}
	})

	t.Run("a Markdown block which does not compile fails", func(t *testing.T) {
		out, err := runGate(t, "bad.md")
		if err == nil {
			t.Fatalf("the gate passed a block with slices.Values:\n%s", out)
		}
		if !strings.Contains(out, "bad.md:") || !strings.Contains(out, "does not compile") {
			t.Fatalf("the failure does not name the file and line:\n%s", out)
		}
	})

	t.Run("a doc comment of an exported function which does not compile fails", func(t *testing.T) {
		out, err := runGate(t, "bad.go")
		if err == nil {
			t.Fatalf("the gate passed a doc comment with a method which does not exist:\n%s", out)
		}
		if !strings.Contains(out, "bad.go:") || strings.Contains(out, "this is not Go") {
			t.Fatalf("unexpected output (the doc comment of an unexported function is not checked):\n%s", out)
		}
	})
}
