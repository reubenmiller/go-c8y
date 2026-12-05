package api_test

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	"github.com/stretchr/testify/assert"
)

// The Example functions of this package have no // Output: comment, so go test
// compiles but does not run them. These tests run them against the in-process
// fake server and check what they print.

func TestExampleIsNotFound(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, ExampleIsNotFound)
	assert.Equal(t, `status: 404
true true
code: 404
true
`, got)
}

func TestExampleWithDryRun(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, ExampleWithDryRun)
	assert.Equal(t, `POST /inventory/managedObjects
{"name":"sensor-01"}
error: <nil> request: POST
`, got)
}

func TestExampleWithRequestHook(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, ExampleWithRequestHook)
	assert.Equal(t, `sending POST /inventory/managedObjects
201 sensor-01
`, got)
}

func TestExampleClient_Request_uploadProgress(t *testing.T) {
	examplesetup.Env(t)
	got := examplesetup.CaptureStdout(t, ExampleClient_Request_uploadProgress)
	assert.Equal(t, `<nil> 1000 1000
`, got)
}

func TestExample_newClient(t *testing.T) {
	examplesetup.Env(t)
	examplesetup.CaptureStdout(t, Example_newClient)
}
