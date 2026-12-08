package registration_test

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
	assert.Equal(t, `registered: c8y_Serial SENSOR-0001
found by its external id: true <nil>
requested: SENSOR-0002 <nil>
`, got)
}
