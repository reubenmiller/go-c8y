package api_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_CreateEventBinary(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	tempDir := t.TempDir()
	tempFile := filepath.Join(tempDir, "myfile.txt")
	err := os.WriteFile(tempFile, []byte(`foo`), 0644)
	assert.NoError(t, err)

	mo := testcore.CreateManagedObject(t, client)
	assert.NoError(t, mo.Err)

	event := testcore.CreateEvent(t, client, &mo.Data)
	assert.NoError(t, event.Err)
	assert.NotEmpty(t, event.Data.ID())

	binary := client.Events.Binaries.Upsert(context.Background(), event.Data.ID(), eventbinaries.CreateOptions{
		FilePath: tempFile,
	})
	assert.NoError(t, binary.Err)
	assert.NotEmpty(t, binary.Data.Name())
}

// plainReader hides the io.Seeker of the reader which it wraps.
type plainReader struct{ io.Reader }

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

// seekFailsFrom fails the seek from the given call on.
type seekFailsFrom struct {
	*strings.Reader
	calls, failFrom int
}

func (s *seekFailsFrom) Seek(offset int64, whence int) (int64, error) {
	s.calls++
	if s.calls >= s.failFrom {
		return 0, errors.New("seek failed")
	}
	return s.Reader.Seek(offset, whence)
}

// binaryConflictServer stores the binary of an event like the platform: a POST
// of an existing binary is a 409, a PUT replaces the content.
func binaryConflictServer(t *testing.T) (*httptest.Server, func() string) {
	t.Helper()
	var mu sync.Mutex
	var content *string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && content != nil:
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"general/conflict","message":"exists"}`))
		case r.Method == http.MethodPost:
			c := string(body)
			content = &c
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"b1"}`))
		case r.Method == http.MethodPut:
			c := string(body)
			content = &c
			_, _ = w.Write([]byte(`{"id":"b1"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() string {
		mu.Lock()
		defer mu.Unlock()
		if content == nil {
			return ""
		}
		return *content
	}
}

// Test_UpsertEventBinaryReplacesWithReader verifies that the upsert of an
// existing binary with a reader (which the first POST consumes) replaces the
// content with the content of the reader.
func Test_UpsertEventBinaryReplacesWithReader(t *testing.T) {
	testcore.SkipLive(t)
	srv, stored := binaryConflictServer(t)
	client, err := api.NewClient(api.ClientOptions{BaseURL: srv.URL})
	require.NoError(t, err)
	ctx := context.Background()

	first := client.Events.Binaries.Upsert(ctx, "1", eventbinaries.CreateOptions{Reader: strings.NewReader("one")})
	require.NoError(t, first.Err)
	assert.Contains(t, stored(), "one")

	for name, reader := range map[string]io.Reader{
		"seekable":     strings.NewReader("two"),
		"not seekable": plainReader{strings.NewReader("two")},
		// A Seek which fails (a pipe such as os.Stdin) falls back to the buffer.
		"seek fails": &seekFailsFrom{Reader: strings.NewReader("two"), failFrom: 1},
	} {
		replaced := client.Events.Binaries.Upsert(ctx, "1", eventbinaries.CreateOptions{Reader: reader})
		assert.NoError(t, replaced.Err, name)
		assert.Equal(t, "two", stored(), name)
	}
}

// Test_UpsertEventBinaryReaderErrors verifies that a reader which cannot be
// read or rewound fails the upsert instead of sending an empty content.
func Test_UpsertEventBinaryReaderErrors(t *testing.T) {
	testcore.SkipLive(t)
	srv, stored := binaryConflictServer(t)
	client, err := api.NewClient(api.ClientOptions{BaseURL: srv.URL})
	require.NoError(t, err)
	ctx := context.Background()

	first := client.Events.Binaries.Upsert(ctx, "1", eventbinaries.CreateOptions{Reader: strings.NewReader("one")})
	require.NoError(t, first.Err)

	readers := map[string]io.Reader{
		"read fails":   failingReader{},
		"rewind fails": &seekFailsFrom{Reader: strings.NewReader("two"), failFrom: 2},
	}
	for name, reader := range readers {
		res := client.Events.Binaries.Upsert(ctx, "1", eventbinaries.CreateOptions{Reader: reader})
		assert.Error(t, res.Err, name)
	}
	assert.Contains(t, stored(), "one", "the content is not replaced")
}
