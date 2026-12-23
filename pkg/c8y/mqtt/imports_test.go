package mqtt_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The API client must not pay for MQTT: only a program which imports this
// package links the MQTT libraries.
func TestAPIClientDoesNotImportMQTT(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	const module = "github.com/reubenmiller/go-c8y/v2/"
	out, err := exec.Command("go", "list", "-deps", module+"pkg/c8y/api").Output()
	require.NoError(t, err)
	for _, dep := range strings.Fields(string(out)) {
		assert.NotContains(t, dep, "eclipse/paho")
		assert.NotEqual(t, module+"pkg/c8y/mqtt", dep)
	}
}
