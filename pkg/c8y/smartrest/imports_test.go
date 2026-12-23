package smartrest_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const module = "github.com/reubenmiller/go-c8y/v2/"

func dependencies(t *testing.T, pkg string) []string {
	t.Helper()
	if testing.Short() {
		t.Skip("runs go list")
	}
	out, err := exec.Command("go", "list", "-deps", module+pkg).Output()
	require.NoError(t, err)
	return strings.Fields(string(out))
}

// SmartREST must stay light: no MQTT library and no API client.
func TestImports(t *testing.T) {
	for _, dep := range dependencies(t, "pkg/c8y/smartrest") {
		assert.NotContains(t, dep, "eclipse/paho")
		if strings.HasPrefix(dep, module+"pkg/c8y/api") {
			assert.Equal(t, module+"pkg/c8y/api/types", dep)
		}
	}
	for _, dep := range dependencies(t, "pkg/c8y/api") {
		assert.NotEqual(t, module+"pkg/c8y/smartrest", dep)
		assert.NotEqual(t, module+"pkg/c8y/mqttmsg", dep)
	}
}
