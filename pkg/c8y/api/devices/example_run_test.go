package devices_test

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	"github.com/stretchr/testify/assert"
)

// The Example of this package has no // Output: comment, so go test compiles but
// does not run it. This test runs it against the in-process fake server and
// checks what it prints.

func TestExample(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, Example)
	assert.Equal(t, `device: boiler-01 201
same device: true <nil>
updated: boiler-01-renamed <nil>
found: boiler-01-renamed
listed: boiler-01-renamed
`, got)
}
