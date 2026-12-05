// Package examplesetup wires tests to an in-process fake Cumulocity server, so
// the Example functions of the public packages run offline and
// deterministically. New builds a client for the server, and Env points the
// C8Y_* environment at it for code that calls api.NewClientFromEnvironment.
package examplesetup

import (
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
)

// New starts a fake server and returns a client for it. Call the returned
// function to stop the server.
func New() (*api.Client, func()) {
	fs, err := fakeserver.NewServer("")
	if err != nil {
		panic(err)
	}
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: fs.URL(),
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth: authentication.AuthOptions{
			Tenant: "t12345", Username: "admin", Password: "admin-pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	if err != nil {
		panic(err)
	}
	return client, fs.Server.Close
}

// Env starts a fake server and points the C8Y_* environment variables at it
// for the duration of the test, so code that calls
// api.NewClientFromEnvironment (an Example function, for instance) runs
// offline. Variables that could select another host or credentials are
// cleared. The server stops when the test ends. Env uses t.Setenv, so the test
// must not be parallel.
func Env(t testing.TB) {
	t.Helper()
	fs, err := fakeserver.NewServer("")
	if err != nil {
		t.Fatalf("start the fake server: %v", err)
	}
	t.Cleanup(fs.Server.Close)
	for _, name := range []string{
		"C8Y_BASEURL", "C8Y_URL", "C8Y_TOKEN", "C8Y_USERNAME",
		"C8Y_CERTIFICATE_FILE", "C8Y_CERTIFICATE_KEY_FILE",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("C8Y_HOST", fs.URL())
	t.Setenv("C8Y_TENANT", "t12345")
	t.Setenv("C8Y_USER", "admin")
	t.Setenv("C8Y_PASSWORD", "admin-pass")
}

// CaptureStdout calls fn and returns what it wrote to the standard output.
// The standard output is process-wide, so the calling test must not be
// parallel.
func CaptureStdout(t testing.TB, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create a pipe: %v", err)
	}
	orig := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	func() {
		defer func() {
			os.Stdout = orig
			_ = w.Close()
		}()
		fn()
	}()
	out := <-done
	_ = r.Close()
	return out
}
