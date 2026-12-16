package exampletests

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/stretchr/testify/require"
)

// repoRoot is the root of the repository.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return root
}

// newServer starts a fake server and returns it with a client for it.
func newServer(t *testing.T) (*fakeserver.FakeServer, *api.Client) {
	t.Helper()
	fs, err := fakeserver.NewServer("")
	require.NoError(t, err)
	t.Cleanup(fs.Server.Close)
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: fs.URL(),
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth: authentication.AuthOptions{
			Tenant: "t12345", Username: "admin", Password: "admin-pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	return fs, client
}

// skipShort skips a test which builds a program with the go command.
func skipShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("the test builds a program with the go command")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("the go command is not available")
	}
}

// goBuild builds the package in dir (relative to the root of the repository)
// into a binary in a temporary directory and returns its path. An example with
// its own go.mod builds read-only, as the examples job does.
func goBuild(t *testing.T, dir string) string {
	t.Helper()
	return buildIn(t, filepath.Join(repoRoot(t), dir))
}

// buildIn builds the package in the directory dir (an absolute path) and
// returns the path of the binary.
func buildIn(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "program")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = dir
	cmd.Env = append(withoutEnv(os.Environ(), "GOFLAGS", "GOWORK"), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "go build in %s:\n%s", dir, out)
	return bin
}

// withoutEnv returns env without the named variables.
func withoutEnv(env []string, names ...string) []string {
	var out []string
next:
	for _, kv := range env {
		for _, n := range names {
			if strings.HasPrefix(kv, n+"=") {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

// clientEnv is the environment of a program which reads its connection from
// C8Y_HOST, C8Y_TENANT, C8Y_USER and C8Y_PASSWORD.
func clientEnv(host string) []string {
	env := withoutEnv(os.Environ(), "C8Y_BASEURL", "C8Y_URL", "C8Y_TOKEN", "C8Y_USERNAME",
		"C8Y_CERTIFICATE_FILE", "C8Y_CERTIFICATE_KEY_FILE", "C8Y_HOST", "C8Y_TENANT", "C8Y_USER", "C8Y_PASSWORD")
	return append(env, "C8Y_HOST="+host, "C8Y_TENANT=t12345", "C8Y_USER=admin", "C8Y_PASSWORD=admin-pass")
}

// syncBuffer is a bytes.Buffer which a process and a test can use at once.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// program is a process which a test started.
type program struct {
	cmd  *exec.Cmd
	out  *syncBuffer
	done chan error
}

// start runs the binary with the arguments and the environment, and stops it
// when the test ends.
func start(t *testing.T, bin string, env []string, args ...string) *program {
	t.Helper()
	p := &program{out: &syncBuffer{}, done: make(chan error, 1)}
	p.cmd = exec.CommandContext(context.Background(), bin, args...)
	p.cmd.Env = env
	p.cmd.Stdout = p.out
	p.cmd.Stderr = p.out
	require.NoError(t, p.cmd.Start())
	go func() { p.done <- p.cmd.Wait() }()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		select {
		case <-p.done:
		case <-time.After(5 * time.Second):
		}
	})
	return p
}

// waitFor waits until the output of the program has the text.
func (p *program) waitFor(t *testing.T, text string, timeout time.Duration) {
	t.Helper()
	require.Eventually(t, func() bool { return strings.Contains(p.out.String(), text) },
		timeout, 20*time.Millisecond, "the output has %q:\n%s", text, p.out.String())
}
