package usergroups_test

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
	assert.Equal(t, `created: operators 201
by name: true <nil>
resolved to the same id: true <nil>
listed: admins
listed: devices
listed: operators
`, got)
}

func TestExampleUpsert(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, ExampleService_Upsert)
	assert.Equal(t, `Created
Skipped
`, got)
}
