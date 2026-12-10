package testcore

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/require"
)

// TestMode returns the current test mode: "offline" (default), "live", or "record".
func TestMode() string {
	if m := os.Getenv("TEST_MODE"); m != "" {
		return m
	}
	return "offline"
}

// IsOffline returns true when tests should run against the fake server.
func IsOffline() bool {
	return TestMode() == "offline"
}

// SkipOffline skips the test when running in offline mode.
// Use this for tests that require a live Cumulocity server, network access,
// pre-existing tenant data, or WebSocket support.
func SkipOffline(t *testing.T, reason string) {
	t.Helper()
	if IsOffline() {
		t.Skipf("skipping in offline mode: %s", reason)
	}
}

// SkipLive skips the test unless running in offline mode. Use this for tests
// written against the fake server's behaviour, and for any test that would
// mutate shared tenant state (users, TFA, tenants, ...) on a real server.
func SkipLive(t *testing.T) {
	t.Helper()
	if !IsOffline() {
		t.Skip("skipping against a live server: offline-only test")
	}
}

// SleepIfLive pauses execution only when running against a real server.
// The fake server processes requests synchronously, so no wait is needed
// in offline mode.  Use this wherever tests sleep to let the server catch up.
func SleepIfLive(d time.Duration) {
	if !IsOffline() {
		time.Sleep(d)
	}
}

// setupFakeServer creates a FakeServer if running in offline mode and sets the
// required environment variables so that NewClientFromEnvironment picks up the
// fake server URL.  Returns the FakeServer (or nil in live mode).
func setupFakeServer(t *testing.T) *fakeserver.FakeServer {
	if !IsOffline() {
		return nil
	}
	srv := fakeserver.New(t)
	t.Setenv("C8Y_BASEURL", srv.URL())
	t.Setenv("C8Y_TENANT", "t12345")
	t.Setenv("C8Y_USERNAME", "admin")
	t.Setenv("C8Y_PASSWORD", "admin-pass")
	return srv
}

// setupRecorder returns a RecordingTransport that should be passed as the
// client's custom transport in record mode.  It registers a cleanup function
// that saves the golden file when the test finishes.  Returns nil in non-record
// modes.
func setupRecorder(t *testing.T) *fakeserver.RecordingTransport {
	if TestMode() != "record" {
		return nil
	}
	rec := &fakeserver.RecordingTransport{
		Transport: http.DefaultTransport,
	}
	t.Cleanup(func() {
		if len(rec.Records()) == 0 {
			return
		}
		path := fakeserver.GoldenFilePath(t.Name())
		if err := rec.SaveGoldenFile(path); err != nil {
			t.Logf("WARNING: failed to save golden file %s: %v", path, err)
		}
	})
	return rec
}

func CreateTestClient(t *testing.T) *api.Client {
	t.Setenv("C8Y_TOKEN", "")
	setupFakeServer(t)
	// The mock responses list two canned devices whatever the name, so the
	// name lookups of these tests take the first match (the default is strict).
	opts := api.ClientOptions{Retry: &api.RetryOptions{Count: 1}, NameLookup: api.NameLookupFirstMatch}
	if rec := setupRecorder(t); rec != nil {
		opts.Transport = rec
	}
	client, err := api.NewClientFromEnvironment(opts)
	require.NoError(t, err)
	return client
}

// CreateTestClientBasicAuth creates a test client which authenticates every
// request with basic auth instead of exchanging the credentials for a bearer
// token. Use it for tests which create, subscribe or delete microservices, as
// the platform revokes the user's existing tokens when the roles granted via
// application subscriptions change.
func CreateTestClientBasicAuth(t *testing.T) *api.Client {
	t.Setenv("C8Y_TOKEN", "")
	setupFakeServer(t)
	opts := api.ClientOptions{
		BaseURL: authentication.HostFromEnvironment(),
		Auth:    authentication.FromEnvironment(),
		Retry:   &api.RetryOptions{Count: 1},
	}
	opts.Auth.AuthType = []authentication.AuthType{authentication.AuthTypeBasic}
	if rec := setupRecorder(t); rec != nil {
		opts.Transport = rec
	}
	client, err := api.NewClient(opts)
	require.NoError(t, err)
	return client
}

// CreateTestClientWithFakeServer creates a test client and returns the
// underlying FakeServer (or nil in non-offline modes) so the test can
// interact with the fake's WebSocket and store state directly.
func CreateTestClientWithFakeServer(t *testing.T) (*api.Client, *fakeserver.FakeServer) {
	t.Setenv("C8Y_TOKEN", "")
	srv := setupFakeServer(t)
	opts := api.ClientOptions{Retry: &api.RetryOptions{Count: 1}}
	if rec := setupRecorder(t); rec != nil {
		opts.Transport = rec
	}
	client, err := api.NewClientFromEnvironment(opts)
	require.NoError(t, err)
	return client, srv
}

func CreateTestClientNoAuth(t *testing.T) *api.Client {
	srv := setupFakeServer(t)
	if srv != nil {
		// In offline mode we still need some credentials for the client to work,
		// but the test explicitly wants "no auth".  Set the URL only.
		t.Setenv("C8Y_BASEURL", srv.URL())
	}

	// Clear auth env vars AFTER setupFakeServer (which sets them)
	envvars := []string{"C8Y_TOKEN", "C8Y_USERNAME", "C8Y_USER", "C8Y_PASSWORD"}
	for _, name := range envvars {
		t.Setenv(name, "")
	}

	opts := api.ClientOptions{}
	if rec := setupRecorder(t); rec != nil {
		opts.Transport = rec
	}
	client, err := api.NewClientFromEnvironment(opts)
	require.NoError(t, err)
	return client
}

func CreateTestClientWithToken(t *testing.T) *api.Client {
	setupFakeServer(t)
	opts := api.ClientOptions{}
	if rec := setupRecorder(t); rec != nil {
		opts.Transport = rec
	}
	client, err := api.NewClientFromEnvironment(opts)
	require.NoError(t, err)
	return client
}

func CreateManagedObject(t *testing.T, client *api.Client) op.Result[jsonmodels.ManagedObject] {
	mo := client.ManagedObjects.Create(context.TODO(), managedobjects.CreateOptions{Body: map[string]any{
		"name": "ci_" + testingutils.RandomString(16),
	}})
	if mo.Err == nil {
		t.Cleanup(func() {
			client.ManagedObjects.Delete(context.TODO(), mo.Data.ID(), managedobjects.DeleteOptions{})
		})
	}
	require.NoError(t, mo.Err)
	return mo
}

// CreateDevice creates a new test device in Cumulocity IoT and registers a cleanup function
// to delete the device after the test completes.
func CreateDevice(t *testing.T, client *api.Client) op.Result[jsonmodels.ManagedObject] {
	mo := client.Devices.Create(context.TODO(), managedobjects.CreateOptions{Body: jsonmodels.NewDevice("ci_" + testingutils.RandomString(16))})
	if mo.Err == nil {
		t.Cleanup(func() {
			client.ManagedObjects.Delete(context.TODO(), mo.Data.ID(), managedobjects.DeleteOptions{
				Cascade: true,
			})
		})
	}
	require.NoError(t, mo.Err)
	return mo
}

// CreateDeviceAgent creates a new test agent in Cumulocity IoT and registers a cleanup function
// to delete the agent after the test completes.
func CreateDeviceAgent(t *testing.T, client *api.Client) op.Result[jsonmodels.ManagedObject] {
	mo := client.ManagedObjects.Create(context.TODO(), managedobjects.CreateOptions{Body: map[string]any{
		"name":                       "ci_" + testingutils.RandomString(16),
		"com_cumulocity_model_Agent": map[string]any{},
	}})
	if mo.Err == nil {
		t.Cleanup(func() {
			client.ManagedObjects.Delete(context.TODO(), mo.Data.ID(), managedobjects.DeleteOptions{
				Cascade: true,
			})
		})
	}
	require.NoError(t, mo.Err)
	return mo
}

func CreateEvent(t *testing.T, client *api.Client, mo *jsonmodels.ManagedObject) op.Result[jsonmodels.Event] {
	return client.Events.Create(context.TODO(), events.CreateOptions{Body: map[string]any{
		"source": model.NewSource(mo.ID()),
		"type":   "ci_" + testingutils.RandomString(10),
		"text":   "Test event",
		"time":   time.Now(),
	}})
}

// NewDummyFile creates a temporary test file with the given name and contents.
// The file will be created in the current directory and it's the caller's
// responsibility to clean it up.
func NewDummyFile(t *testing.T, name string, contents string) (createFilePath string) {
	if name == "" {
		name = "test-dummy-dummy"
	}
	fullPath := filepath.Join(t.TempDir(), name)
	f, err := os.Create(fullPath)
	if err != nil {
		panic(fmt.Errorf("error creating dummy file. %w", err))
	}

	defer f.Close()

	f.WriteString(contents)

	if err := f.Sync(); err != nil {
		panic(fmt.Errorf("failed to fill file with dummy information. %w", err))
	}

	createFilePath = f.Name()
	return
}

// NewDummyFileWithSize creates a temporary test file with the given name and size.
// The file will be created in t.TempDir() and automatically cleaned up when the test finishes.
func NewDummyFileWithSize(t *testing.T, name string, size int64) (createFilePath string) {
	if name == "" {
		name = "test-dummy-dummy"
	}

	if size < 0 {
		size = 10_000_000
	}

	fullPath := filepath.Join(t.TempDir(), name)
	f, err := os.Create(fullPath)
	if err != nil {
		panic(fmt.Errorf("error creating dummy file. %w", err))
	}

	defer f.Close()

	if err := f.Truncate(size); err != nil {
		panic(fmt.Errorf("failed to fill file with dummy information. %w", err))
	}

	if err := f.Sync(); err != nil {
		panic(fmt.Errorf("failed to sync file with dummy information. %w", err))
	}

	createFilePath = f.Name()
	return
}

func MustReadAll(t *testing.T, r io.Reader) []byte {
	out, err := io.ReadAll(r)
	require.NoError(t, err)
	return out
}

func DecodeAnsi(v []byte) []byte {
	ansi_escape := regexp.MustCompile("\x1B(?:[@-Z\\-_]|[[0-?]*[ -/]*[@-~])")
	return ansi_escape.ReplaceAll(v, []byte{})
}

// StepSummary appends markdown to the GitHub Actions step summary, the file
// named by GITHUB_STEP_SUMMARY. It does nothing when the variable is empty, so
// local runs write nothing. A write error is logged, not a failure, because the
// summary is a convenience for reading the run.
func StepSummary(t testing.TB, markdown string) {
	t.Helper()
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Logf("step summary not written: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.WriteString(markdown); err != nil {
		t.Logf("step summary not written: %v", err)
	}
}
