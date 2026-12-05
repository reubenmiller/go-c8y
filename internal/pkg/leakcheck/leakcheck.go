// Package leakcheck counts the goroutines which the SDK packages started, so a
// test can prove that Close stops them all. It uses the standard library only.
package leakcheck

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

// sdkMarker identifies a goroutine started by the SDK packages (pkg/...). The
// fake server and the tests are not counted.
const sdkMarker = "go-c8y/v2/pkg/"

// Goroutines returns the stacks of the goroutines which run code of this
// module's pkg directory, without the goroutines of tests.
func Goroutines() []string {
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
	for _, g := range strings.Split(string(buf), "\n\n") {
		if !strings.Contains(g, sdkMarker) || strings.Contains(g, "testing.tRunner") || strings.Contains(g, "testing.(*M)") {
			continue
		}
		out = append(out, g)
	}
	return out
}

// Count returns the number of goroutines of Goroutines.
func Count() int { return len(Goroutines()) }

// WaitFor polls until the number of SDK goroutines is at most baseline, and
// fails the test with the stacks of the remaining ones when it is not within
// timeout.
func WaitFor(t testing.TB, baseline int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		gs := Goroutines()
		if len(gs) <= baseline {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines of the SDK are running, the baseline is %d:\n%s", len(gs), baseline, strings.Join(gs, fmt.Sprintf("\n%s\n", strings.Repeat("-", 20))))
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
