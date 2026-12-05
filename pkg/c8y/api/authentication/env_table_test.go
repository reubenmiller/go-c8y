package authentication

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The README "Configuration" table lists the variables of the lists which
// NewClientFromEnvironment reads, in the order of precedence. The test fails
// when a variable is added to only one side.
func TestReadmeConfigurationTableMatchesEnvironmentLists(t *testing.T) {
	readme, err := os.ReadFile("../../../../README.md")
	require.NoError(t, err)

	_, section, found := strings.Cut(string(readme), "\n## Configuration\n")
	require.True(t, found, "README.md has a Configuration section")
	if i := strings.Index(section, "\n## "); i >= 0 {
		section = section[:i]
	}

	code := regexp.MustCompile("`([A-Z0-9_]+)`")
	table := map[string][]string{}
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "| "), "|")
		if len(cells) != 3 || !strings.Contains(cells[2], "NewClientFromEnvironment") {
			continue
		}
		var names []string
		for _, m := range code.FindAllStringSubmatch(cells[1], -1) {
			names = append(names, m[1])
		}
		table[strings.TrimSpace(cells[0])] = names
	}

	want := map[string][]string{
		"Host":            environmentHost,
		"Tenant":          environmentTenant,
		"Username":        environmentUsername,
		"Password":        environmentPassword,
		"Token":           environmentToken,
		"Certificate":     environmentCertificateFile,
		"Certificate key": environmentCertificateKeyFile,
	}
	assert.Equal(t, want, table)
}
