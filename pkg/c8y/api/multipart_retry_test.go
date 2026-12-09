package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/versions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificaterevocationlist"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// uploadedPart is one part of a multipart request body.
type uploadedPart struct {
	Name, FileName, ContentType, Content string
}

// uploadServer answers the first request with a 429 and the next ones with a
// 201. It records the parts of every request.
type uploadServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests [][]uploadedPart
}

func newUploadServer(t *testing.T) *uploadServer {
	s := &uploadServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		var parts []uploadedPart
		if err == nil {
			mr := multipart.NewReader(r.Body, params["boundary"])
			for {
				p, err := mr.NextPart()
				if err != nil {
					break
				}
				b, _ := io.ReadAll(p)
				parts = append(parts, uploadedPart{p.FormName(), p.FileName(), p.Header.Get("Content-Type"), string(b)})
			}
		}
		s.mu.Lock()
		s.requests = append(s.requests, parts)
		n := len(s.requests)
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"general/tooManyRequests","message":"slow down"}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1","name":"f.txt"}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *uploadServer) sent() [][]uploadedPart {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]uploadedPart(nil), s.requests...)
}

// onlyReader hides every method of a reader but Read.
type onlyReader struct{ io.Reader }

// bigContent is longer than the 512 bytes the HTTP client reads to detect the
// content type.
var bigContent = strings.Repeat("0123456789abcdef", 200)

func uploadClient(t *testing.T, srv *uploadServer, debug bool) *Client {
	client := batchTestClient(srv.URL, &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond})
	if debug {
		client.SetDebug(true)
	}
	return client
}

func writeUploadFile(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "f.txt")
	require.NoError(t, os.WriteFile(path, []byte(bigContent), 0o600))
	return path
}

// assertSameParts checks that the first and the second request carry the same
// parts, the file content included.
func assertSameParts(t *testing.T, requests [][]uploadedPart, wantFileContent string) {
	t.Helper()
	require.Len(t, requests, 2)
	assert.Equal(t, requests[0], requests[1])
	var found bool
	for _, p := range requests[1] {
		if p.FileName != "" {
			found = true
			assert.Equal(t, wantFileContent, p.Content)
		}
	}
	assert.True(t, found, "no file part: %v", requests[1])
}

// A binary upload which got a 429 is sent again: the parts are read again
// (the file is opened again, a reader is rewound), also with debug logging.
func TestUploadRetry_BinariesCreate(t *testing.T) {
	sources := map[string]func(t *testing.T) core.UploadFileOptions{
		"file path": func(t *testing.T) core.UploadFileOptions {
			return core.UploadFileOptions{FilePath: writeUploadFile(t)}
		},
		"bytes reader": func(t *testing.T) core.UploadFileOptions {
			return core.UploadFileOptions{Reader: bytes.NewReader([]byte(bigContent)), Name: "f.txt"}
		},
		"open file": func(t *testing.T) core.UploadFileOptions {
			f, err := os.Open(writeUploadFile(t))
			require.NoError(t, err)
			t.Cleanup(func() { _ = f.Close() })
			return core.UploadFileOptions{Reader: f}
		},
		"file path and progress": func(t *testing.T) core.UploadFileOptions {
			return core.UploadFileOptions{FilePath: writeUploadFile(t), Progress: func(int64, int64) {}}
		},
	}
	for name, source := range sources {
		for _, debug := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "", true: " with debug"}[debug], func(t *testing.T) {
				srv := newUploadServer(t)
				client := uploadClient(t, srv, debug)
				result := client.Binaries.Create(context.Background(), binaries.CreateOptions(source(t)))
				require.NoError(t, result.Err)
				assert.Equal(t, 2, result.Attempts)
				assertSameParts(t, srv.sent(), bigContent)
			})
		}
	}
}

// A reader which cannot seek cannot be read again: the request is sent once and
// the result is the 429, not a seek error. It is not Retryable.
func TestUploadRetry_BinariesCreateNonSeekable(t *testing.T) {
	srv := newUploadServer(t)
	client := uploadClient(t, srv, false)
	result := client.Binaries.Create(context.Background(), binaries.CreateOptions{
		Reader: onlyReader{strings.NewReader(bigContent)}, Name: "f.txt",
	})
	require.Error(t, result.Err)
	assert.True(t, core.IsRateLimited(result.Err), "error: %v", result.Err)
	assert.False(t, errors.Is(result.Err, io.ErrUnexpectedEOF))
	assert.NotContains(t, result.Err.Error(), "seekable")
	assert.Equal(t, http.StatusTooManyRequests, result.HTTPStatus)
	assert.False(t, result.Retryable)
	assert.Equal(t, 1, result.Attempts)
	assert.Len(t, srv.sent(), 1)
}

// The other upload paths are sent again as well.
func TestUploadRetry_OtherUploads(t *testing.T) {
	uploads := map[string]func(c *Client, path string) error{
		"event binary": func(c *Client, path string) error {
			return c.Events.Binaries.Create(context.Background(), "1", eventbinaries.CreateOptions{FilePath: path}).Err
		},
		"microservice binary": func(c *Client, path string) error {
			return c.Microservices.Upload(context.Background(), "1", microservices.UploadOptions{FilePath: path}).Err
		},
		"application binary": func(c *Client, path string) error {
			return c.Applications.Upload(context.Background(), "1", applications.UploadOptions{FilePath: path}).Err
		},
		"certificate revocation list": func(c *Client, path string) error {
			return c.TrustedCertificates.RevocationList.AddFile(context.Background(), certificaterevocationlist.AddFileOptions{FilePath: path}).Err
		},
		"application version": func(c *Client, path string) error {
			return c.Applications.Versions.Create(context.Background(), "1", versions.CreateOptions{
				File: core.UploadFileOptions{FilePath: path},
			}).Err
		},
	}
	for name, upload := range uploads {
		t.Run(name, func(t *testing.T) {
			srv := newUploadServer(t)
			client := uploadClient(t, srv, false)
			require.NoError(t, upload(client, writeUploadFile(t)))
			assertSameParts(t, srv.sent(), bigContent)
		})
	}
}

// The certificate chain of a verification is sent again.
func TestUploadRetry_VerifyChain(t *testing.T) {
	srv := newUploadServer(t)
	client := uploadClient(t, srv, false)
	result := client.TrustedCertificates.VerifyChain(context.Background(), trustedcertificates.VerifyChainOptions{
		Chain: []byte(bigContent), Tenant: "t1",
	})
	require.NoError(t, result.Err)
	assertSameParts(t, srv.sent(), bigContent)
}

// A raw request with form data is sent again, and a form reader which cannot
// seek is not.
func TestUploadRetry_RawRequestFormData(t *testing.T) {
	t.Run("seekable", func(t *testing.T) {
		srv := newUploadServer(t)
		client := uploadClient(t, srv, false)
		result := client.Request(context.Background(), RequestOptions{
			Method: http.MethodPost, Path: "/inventory/binaries",
			FormData: map[string]io.Reader{
				"object": strings.NewReader(`{"name":"f.txt"}`),
				"file":   &FormFile{Reader: bytes.NewReader([]byte(bigContent)), FileName: "f.txt"},
			},
		})
		require.NoError(t, result.Err)
		assertSameParts(t, srv.sent(), bigContent)
	})
	t.Run("not seekable", func(t *testing.T) {
		srv := newUploadServer(t)
		client := uploadClient(t, srv, false)
		result := client.Request(context.Background(), RequestOptions{
			Method: http.MethodPost, Path: "/inventory/binaries",
			FormData: map[string]io.Reader{
				"file": &FormFile{Reader: onlyReader{strings.NewReader(bigContent)}, FileName: "f.txt"},
			},
		})
		require.Error(t, result.Err)
		assert.True(t, core.IsRateLimited(result.Err), "error: %v", result.Err)
		assert.False(t, result.Retryable)
		assert.Len(t, srv.sent(), 1)
	})
}

// The new content of a binary or of an event binary (a PUT with the file as
// the body) is sent again after a 429, also when progress is reported. A
// *bytes.Reader body keeps its Content-Length on both attempts.
func TestUploadRetry_BinariesUpdate(t *testing.T) {
	updates := map[string]func(c *Client, path string) error{
		"file path": func(c *Client, path string) error {
			return c.Binaries.Update(context.Background(), "1", binaries.UpdateOptions{FilePath: path}).Err
		},
		"file path and progress": func(c *Client, path string) error {
			return c.Binaries.Update(context.Background(), "1", binaries.UpdateOptions{FilePath: path, Progress: func(int64, int64) {}}).Err
		},
		"bytes reader": func(c *Client, _ string) error {
			return c.Binaries.Update(context.Background(), "1", binaries.UpdateOptions{Reader: bytes.NewReader([]byte(bigContent))}).Err
		},
		"event binary file path": func(c *Client, path string) error {
			return c.Events.Binaries.Update(context.Background(), "1", eventbinaries.UpdateOptions{FilePath: path}).Err
		},
	}
	for name, update := range updates {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			var bodies []string
			var lengths []int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				mu.Lock()
				bodies = append(bodies, string(b))
				lengths = append(lengths, r.ContentLength)
				n := len(bodies)
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if n == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte(`{"error":"general/tooManyRequests","message":"slow down"}`))
					return
				}
				_, _ = w.Write([]byte(`{"id":"1"}`))
			}))
			t.Cleanup(srv.Close)
			client := batchTestClient(srv.URL, &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond})
			require.NoError(t, update(client, writeUploadFile(t)))
			require.Len(t, bodies, 2)
			assert.Equal(t, bigContent, bodies[0])
			assert.Equal(t, bigContent, bodies[1])
			if name == "bytes reader" {
				// The HTTP client sets the length of a *bytes.Reader body
				assert.Equal(t, []int64{int64(len(bigContent)), int64(len(bigContent))}, lengths)
			}
		})
	}
}

// The new content from a reader which cannot seek is sent once: the result is
// the 429, not a seek error.
func TestUploadRetry_BinariesUpdateNonSeekable(t *testing.T) {
	var hits int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		hits++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"general/tooManyRequests","message":"slow down"}`))
	}))
	t.Cleanup(srv.Close)
	client := batchTestClient(srv.URL, &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond})
	result := client.Binaries.Update(context.Background(), "1", binaries.UpdateOptions{Reader: onlyReader{strings.NewReader(bigContent)}})
	require.Error(t, result.Err)
	assert.True(t, core.IsRateLimited(result.Err), "error: %v", result.Err)
	assert.False(t, result.Retryable)
	assert.Equal(t, 1, hits)
}
