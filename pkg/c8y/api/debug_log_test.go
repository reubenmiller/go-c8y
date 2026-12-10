package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// logRecord is a record of recordingHandler with its attributes flattened:
// the attribute "Authorization" of the group "headers" is "headers.Authorization".
type logRecord struct {
	level slog.Level
	msg   string
	attrs map[string]slog.Value
}

type recordingHandler struct {
	mu      *sync.Mutex
	records *[]logRecord
	level   slog.Level
}

func newRecordingHandler(level slog.Level) *recordingHandler {
	return &recordingHandler{mu: &sync.Mutex{}, records: &[]logRecord{}, level: level}
}

func (h *recordingHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level }
func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler           { return h }
func (h *recordingHandler) WithGroup(string) slog.Handler                { return h }
func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	rec := logRecord{level: r.Level, msg: r.Message, attrs: map[string]slog.Value{}}
	var add func(prefix string, a slog.Attr)
	add = func(prefix string, a slog.Attr) {
		if a.Value.Kind() == slog.KindGroup {
			for _, g := range a.Value.Group() {
				add(prefix+a.Key+".", g)
			}
			return
		}
		rec.attrs[prefix+a.Key] = a.Value
	}
	r.Attrs(func(a slog.Attr) bool { add("", a); return true })
	h.mu.Lock()
	*h.records = append(*h.records, rec)
	h.mu.Unlock()
	return nil
}

func (h *recordingHandler) named(msg string) []logRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []logRecord
	for _, r := range *h.records {
		if r.msg == msg {
			out = append(out, r)
		}
	}
	return out
}

// captureStderr replaces os.Stderr for the test and returns what was written.
func captureStderr(t *testing.T) func() string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = buf.ReadFrom(r)
		close(done)
	}()
	var once sync.Once
	stop := func() string {
		once.Do(func() {
			os.Stderr = old
			_ = w.Close()
			<-done
			_ = r.Close()
		})
		return buf.String()
	}
	t.Cleanup(func() { stop() })
	return stop
}

func debugTestClient(t *testing.T, srv *httptest.Server, opts ClientOptions) *Client {
	t.Helper()
	opts.BaseURL = srv.URL
	opts.Auth = authentication.AuthOptions{Username: "u", Password: "secret-password", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}}
	return mustNewClient(opts)
}

func listServer(t *testing.T, failures int32) *httptest.Server {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", "req-1")
		if calls.Add(1) <= failures {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":5}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDebugRecordsGoToTheLogger(t *testing.T) {
	stderr := captureStderr(t)
	handler := newRecordingHandler(slog.LevelDebug)
	client := debugTestClient(t, listServer(t, 0), ClientOptions{Debug: true, Logger: slog.New(handler)})

	result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	require.NoError(t, result.Err)

	requests := handler.named("request")
	responses := handler.named("response")
	require.Len(t, requests, 1)
	require.Len(t, responses, 1)
	assert.Equal(t, slog.LevelDebug, requests[0].level)
	assert.Equal(t, "GET", requests[0].attrs["method"].String())
	assert.Contains(t, requests[0].attrs["path"].String(), "/inventory/managedObjects")
	assert.Equal(t, int64(1), requests[0].attrs["attempt"].Int64())
	assert.Equal(t, "GET", responses[0].attrs["method"].String())
	assert.Equal(t, int64(200), responses[0].attrs["status"].Int64())
	assert.Equal(t, "req-1", responses[0].attrs["request_id"].String())
	// the clock of Windows can measure a local round trip as 0
	duration, ok := responses[0].attrs["duration"]
	require.True(t, ok)
	assert.Equal(t, slog.KindString, duration.Kind(), "a duration is duration text")
	parsed, err := time.ParseDuration(duration.String())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, parsed, time.Duration(0))

	auth := requests[0].attrs["headers.Authorization"].String()
	assert.NotEmpty(t, auth)
	assert.NotContains(t, auth, "Basic ")
	assert.Contains(t, responses[0].attrs["body"].String(), "managedObjects")

	assert.Empty(t, stderr(), "nothing is written to standard error")
}

func TestDebugShowSensitiveKeepsHeaders(t *testing.T) {
	handler := newRecordingHandler(slog.LevelDebug)
	client := debugTestClient(t, listServer(t, 0), ClientOptions{Debug: true, ShowSensitive: true, Logger: slog.New(handler)})

	require.NoError(t, client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err)
	requests := handler.named("request")
	require.Len(t, requests, 1)
	assert.Contains(t, requests[0].attrs["headers.Authorization"].String(), "Basic ")
}

// A handler which does not accept debug records gets nothing, and the debug
// option is not a reason to write to standard error.
func TestDebugNeedsADebugHandler(t *testing.T) {
	stderr := captureStderr(t)
	handler := newRecordingHandler(slog.LevelInfo)
	client := debugTestClient(t, listServer(t, 0), ClientOptions{Debug: true, Logger: slog.New(handler)})

	require.NoError(t, client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err)
	assert.Empty(t, handler.named("request"))
	assert.Empty(t, handler.named("response"))
	assert.Empty(t, stderr())
}

func TestNoDebugNoRecords(t *testing.T) {
	handler := newRecordingHandler(slog.LevelDebug)
	client := debugTestClient(t, listServer(t, 0), ClientOptions{Logger: slog.New(handler)})

	require.NoError(t, client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err)
	assert.Empty(t, handler.named("request"))
}

func TestDebugRetryRecord(t *testing.T) {
	handler := newRecordingHandler(slog.LevelDebug)
	client := debugTestClient(t, listServer(t, 1), ClientOptions{
		Debug:  true,
		Logger: slog.New(handler),
		Retry:  &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: 2 * time.Millisecond},
	})

	result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	require.NoError(t, result.Err)
	assert.Equal(t, 2, result.Attempts)

	retries := handler.named("retry")
	require.Len(t, retries, 1)
	assert.Equal(t, int64(1), retries[0].attrs["attempt"].Int64())
	assert.Equal(t, int64(http.StatusBadGateway), retries[0].attrs["status"].Int64())
	assert.Equal(t, "GET", retries[0].attrs["method"].String())
	wait, ok := retries[0].attrs["wait"]
	require.True(t, ok)
	assert.Positive(t, durationText(t, wait))
}

func TestDebugRetryRecordOfRetryAfter(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":5}}`))
	}))
	t.Cleanup(srv.Close)
	handler := newRecordingHandler(slog.LevelDebug)
	client := debugTestClient(t, srv, ClientOptions{Debug: true, Logger: slog.New(handler), Retry: &RetryOptions{Count: 2}})

	require.NoError(t, client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err)
	retries := handler.named("retry")
	require.Len(t, retries, 1)
	assert.Equal(t, int64(429), retries[0].attrs["status"].Int64())
	assert.Equal(t, time.Duration(0), durationText(t, retries[0].attrs["wait"]))
}

// With Debug and no Logger the records go to standard error as text.
func TestDebugWithoutLoggerWritesToStderr(t *testing.T) {
	stderr := captureStderr(t)
	client := debugTestClient(t, listServer(t, 0), ClientOptions{Debug: true})

	require.NoError(t, client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err)
	out := stderr()
	assert.Contains(t, out, "level=DEBUG")
	assert.Contains(t, out, "msg=request")
	assert.Contains(t, out, "msg=response")
	assert.NotContains(t, out, "secret-password")
	assert.False(t, strings.Contains(out, "Basic "), "the Authorization header is redacted: %s", out)
}

// durationText reads a duration attribute, which is written as duration text.
func durationText(t *testing.T, v slog.Value) time.Duration {
	t.Helper()
	require.Equal(t, slog.KindString, v.Kind(), "a duration is duration text")
	d, err := time.ParseDuration(v.String())
	require.NoError(t, err)
	return d
}

// A JSON handler writes the duration of a response and the wait of a retry as
// duration text, not as nanoseconds.
func TestDebugRecordsWriteDurationsAsText(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":5}}`))
	}))
	t.Cleanup(srv.Close)
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	client := debugTestClient(t, srv, ClientOptions{Debug: true, Logger: slog.New(handler), Retry: &RetryOptions{Count: 2, WaitMin: 5 * time.Millisecond, WaitMax: 5 * time.Millisecond}})

	require.NoError(t, client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err)
	for line := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
		var rec map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &rec))
		for _, key := range []string{"duration", "wait"} {
			if v, ok := rec[key]; ok {
				text, isString := v.(string)
				require.True(t, isString, "%s of %q is %v", key, rec["msg"], v)
				_, err := time.ParseDuration(text)
				require.NoError(t, err)
			}
		}
	}
	assert.Contains(t, buf.String(), `"wait":"`)
	assert.Contains(t, buf.String(), `"duration":"`)
}
