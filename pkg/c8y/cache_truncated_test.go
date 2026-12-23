package c8y_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A response which was cut off is not cached, and its error is not hidden.
func TestCachedTransport_TruncatedResponse(t *testing.T) {
	const half = `{"managedObjects":[{"id":"1"},{"i`
	for name, tc := range map[string]struct {
		header  string
		wantErr error
	}{
		"with a length":    {"Content-Length: 500\r\n", io.ErrUnexpectedEOF},
		"without a length": {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			hits := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				conn, buf, err := w.(http.Hijacker).Hijack()
				if err != nil {
					return
				}
				defer conn.Close()
				_, _ = io.WriteString(buf, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n"+tc.header+"Connection: close\r\n\r\n"+half)
				_ = buf.Flush()
			}))
			defer srv.Close()

			client := &http.Client{Transport: c8y.NewCachedTransport(nil, time.Minute, t.TempDir(), nil, c8y.CacheOptions{})}
			for range 2 {
				res, err := client.Get(srv.URL + "/inventory/managedObjects")
				require.NoError(t, err)
				body, err := io.ReadAll(res.Body)
				_ = res.Body.Close()
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Equal(t, half, string(body))
			}
			assert.Equal(t, 2, hits, "the response must not come from the cache")
		})
	}
}
