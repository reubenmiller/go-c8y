package main

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The catalog in the package is what the data generates.
func TestCatalogIsGenerated(t *testing.T) {
	want, err := render(data)
	require.NoError(t, err)
	got, err := os.ReadFile("../../zz_generated_catalog.go")
	require.NoError(t, err)
	// a Windows checkout has CR LF
	assert.Equal(t, string(want), strings.ReplaceAll(string(got), "\r\n", "\n"), "run go generate in pkg/c8y/smartrest")
}

func TestRenderRefusesUnknownKeys(t *testing.T) {
	_, err := render([]byte(`[{"id":"1","label":"x"}]`))
	assert.ErrorContains(t, err, "label")
}
