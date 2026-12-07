package testcore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStepSummary_AppendsWhenVariableIsSet(t *testing.T) {
	file := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", file)

	StepSummary(t, "first\n")
	StepSummary(t, "second\n")

	got, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "first\nsecond\n", string(got))
}

func TestStepSummary_DoesNothingWithoutVariable(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GITHUB_STEP_SUMMARY", "")
	t.Chdir(dir)

	StepSummary(t, "ignored\n")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
