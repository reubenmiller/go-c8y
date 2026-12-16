package microservice

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A missing application.properties is normal for a microservice: nothing is
// logged at Info, the defaults apply, and Debug names the directory searched.
func TestInitConfigurationMissingFileIsNotAWarning(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("SERVER_PORT", "")

	var info bytes.Buffer
	cfg := NewConfiguration()
	cfg.Logger = slog.New(slog.NewTextHandler(&info, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg.InitConfiguration()
	assert.Empty(t, info.String(), "no record at Info")
	assert.Equal(t, "80", cfg.GetString("server.port"))

	var debug bytes.Buffer
	cfg = NewConfiguration()
	cfg.Logger = slog.New(slog.NewTextHandler(&debug, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cfg.InitConfiguration()
	assert.Contains(t, debug.String(), "level=DEBUG")
	assert.Contains(t, debug.String(), "No application.properties file")
	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	assert.Contains(t, debug.String(), filepath.Base(resolved), "the record names the directory searched")
}

// A file which exists but cannot be parsed is a mistake: one Warn record names
// the file and the error, and the defaults still apply.
func TestInitConfigurationBrokenFileIsAWarning(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("SERVER_PORT", "")
	require.NoError(t, os.WriteFile("application.properties", []byte("this is = not = valid\n[broken"), 0o600))

	var buf bytes.Buffer
	cfg := NewConfiguration()
	cfg.Logger = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg.InitConfiguration()

	assert.Contains(t, buf.String(), "level=WARN")
	assert.Contains(t, buf.String(), "Could not read application.properties file")
	assert.Contains(t, buf.String(), "application.properties")
	assert.Contains(t, buf.String(), "err=")
	assert.Equal(t, 1, bytes.Count(buf.Bytes(), []byte("\n")), "exactly one record")
	assert.Equal(t, "80", cfg.GetString("server.port"))
}
