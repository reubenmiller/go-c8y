package users_test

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
	assert.Equal(t, `alice.smith <nil>
true
`, got)
}

func TestExampleUpsert(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, ExampleService_Upsert)
	assert.Equal(t, `Created
Skipped
`, got)
}
