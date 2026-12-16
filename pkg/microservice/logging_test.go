package microservice

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// globalLog redirects the default slog logger to a buffer for the test, to
// check that nothing is logged through it when a logger was given.
func globalLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestConfigurationLogsToItsLogger(t *testing.T) {
	// no application.properties in the working directory, and a proxy
	t.Chdir(t.TempDir())
	t.Setenv("HTTP_PROXYHOST", "proxy.example")
	t.Setenv("HTTP_PROXYPORT", "3128")
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	global := globalLog(t)

	var buf bytes.Buffer
	cfg := NewConfiguration()
	cfg.Logger = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cfg.InitConfiguration()

	assert.Contains(t, buf.String(), "No application.properties file")
	assert.Contains(t, buf.String(), "Setting proxy")
	assert.Empty(t, global.String(), "nothing is logged through the global logger")
	assert.Equal(t, "http://proxy.example:3128", os.Getenv("HTTP_PROXY"))
}

func TestWriteJSONLogsEncodeErrorsToTheGivenLogger(t *testing.T) {
	global := globalLog(t)
	var buf bytes.Buffer
	rec := httptest.NewRecorder()

	writeJSON(slog.New(slog.NewTextHandler(&buf, nil)), rec, 200, map[string]any{"bad": make(chan int)})

	assert.True(t, strings.Contains(buf.String(), "Failed to encode response"), buf.String())
	assert.Empty(t, global.String())
}

func TestNewPassesItsLoggerToTheConfiguration(t *testing.T) {
	// no application.properties in the working directory
	t.Chdir(t.TempDir())
	t.Setenv("C8Y_BASEURL", "http://127.0.0.1:1")
	global := globalLog(t)

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ms, err := New(Options{Logger: logger})
	require.NoError(t, err)

	assert.Same(t, logger, ms.Config.Logger)
	assert.Contains(t, buf.String(), "No application.properties file")
	assert.Empty(t, global.String(), "nothing is logged through the global logger")
}

func TestNewWithAHostPassesItsLoggerToTheConfiguration(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	ms, err := New(Options{Host: "http://127.0.0.1:1", Logger: logger})
	require.NoError(t, err)
	assert.Same(t, logger, ms.Config.Logger)
	assert.Equal(t, "http://127.0.0.1:1", ms.Config.GetHost(), "Options.Host is the host of the configuration")
	assert.Equal(t, "http://127.0.0.1:1/", ms.Client.BaseURL().String())
}
