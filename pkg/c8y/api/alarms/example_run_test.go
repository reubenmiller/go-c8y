package alarms_test

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	"github.com/stretchr/testify/assert"
)

// The Example functions of this package have no // Output: comment, so go test
// compiles but does not run them. These tests run them against the in-process
// fake server and check what they print.

func TestExample(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, Example)
	assert.Equal(t, `created: Temperature is too high MAJOR ACTIVE
major alarm: Temperature is too high <nil>
updated: CLEARED <nil>
`, got)
}
