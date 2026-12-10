//go:build unix

package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A pipe cannot be read again, from a file path or as an open file (which has
// a Seek method that fails): the upload is sent once and the result is the
// 429, not a seek error. It is not Retryable.
func TestUploadRetry_BinariesCreatePipe(t *testing.T) {
	sources := map[string]func(t *testing.T, path string) binaries.CreateOptions{
		"file path": func(t *testing.T, path string) binaries.CreateOptions {
			return binaries.CreateOptions{FilePath: path, Name: "f.txt"}
		},
		"open file": func(t *testing.T, path string) binaries.CreateOptions {
			f, err := os.Open(path)
			require.NoError(t, err)
			t.Cleanup(func() { _ = f.Close() })
			return binaries.CreateOptions{Reader: f, Name: "f.txt"}
		},
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			testUploadPipe(t, source)
		})
	}
}

func testUploadPipe(t *testing.T, source func(t *testing.T, path string) binaries.CreateOptions) {
	path := filepath.Join(t.TempDir(), "pipe")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	go func() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		_, _ = f.WriteString(bigContent)
		_ = f.Close()
	}()

	srv := newUploadServer(t)
	client := uploadClient(t, srv, false)
	result := client.Binaries.Create(context.Background(), source(t, path))
	require.Error(t, result.Err)
	assert.True(t, core.IsRateLimited(result.Err), "error: %v", result.Err)
	assert.Equal(t, http.StatusTooManyRequests, result.HTTPStatus)
	assert.False(t, result.Retryable)
	assert.Equal(t, 1, result.Attempts)
	require.Len(t, srv.sent(), 1)
	assert.Equal(t, bigContent, srv.sent()[0][0].Content)
}
