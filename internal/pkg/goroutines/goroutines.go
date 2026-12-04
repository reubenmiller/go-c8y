// Package goroutines is a small, stdlib-only goroutine leak check for tests:
// it counts the goroutines which run code of this module and waits for the
// count to come back to a baseline.
package goroutines

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// modulePath marks a stack frame of this module.
const modulePath = "github.com/reubenmiller/go-c8y/v2/pkg/"

// Of returns the stacks of the goroutines which run code of this module,
// without the goroutines of the test runner itself (they have testing.tRunner
// at the bottom of their stack).
func Of() []string {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	var out []string
	for _, stack := range strings.Split(string(buf), "\n\n") {
		if !strings.Contains(stack, modulePath) || strings.Contains(stack, "testing.tRunner") ||
			strings.Contains(stack, "testing.(*M)") || strings.Contains(stack, "internal/pkg/goroutines.") {
			continue
		}
		out = append(out, stack)
	}
	return out
}

// Count returns the number of goroutines of this module, see [Of].
func Count() int { return len(Of()) }

// WaitForBaseline fails the test when more than baseline goroutines of this
// module are still running after timeout. It polls, because a goroutine which
// was told to stop needs a moment to return.
func WaitForBaseline(t testing.TB, baseline int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		stacks := Of()
		if len(stacks) <= baseline {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines of the module are running, want at most %d:\n\n%s",
				len(stacks), baseline, strings.Join(stacks, "\n\n"))
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}
