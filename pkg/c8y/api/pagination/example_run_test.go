package pagination_test

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	"github.com/stretchr/testify/assert"
)

// The Example functions of this package have no // Output: comment, so go test
// compiles but does not run them. These tests run them against the in-process
// fake server and check what they print.

func TestExampleIterator(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, ExampleIterator)
	assert.Equal(t, `all: 7
limited: 3
`, got)
}
