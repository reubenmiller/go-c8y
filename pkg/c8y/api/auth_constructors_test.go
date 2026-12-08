package api_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sentRequest is what the recording transport saw of one request.
type sentRequest struct {
	Path          string
	Authorization string
}

// recordingTransport records the path and the Authorization header of every
// request it sends on.
type recordingTransport struct {
	mu   sync.Mutex
	sent []sentRequest
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.sent = append(r.sent, sentRequest{Path: req.URL.Path, Authorization: req.Header.Get("Authorization")})
	r.mu.Unlock()
	return http.DefaultTransport.RoundTrip(req)
}

func (r *recordingTransport) requests() []sentRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sentRequest(nil), r.sent...)
}

// listAlarms sends one alarm list request with auth, through a fake server.
func listAlarms(t *testing.T, auth authentication.AuthOptions) []sentRequest {
	t.Helper()
	srv := fakeserver.New(t)
	rec := &recordingTransport{}
	client, err := api.NewClient(api.ClientOptions{
		BaseURL:   srv.URL(),
		Auth:      auth,
		Transport: rec,
		Retry:     &api.RetryOptions{Count: api.RetryNone},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	require.NoError(t, client.Alarms.List(t.Context(), alarms.ListOptions{}).Err)
	return rec.requests()
}

func TestAuthConstructorBasicSendsNoTokenRequest(t *testing.T) {
	sent := listAlarms(t, authentication.Basic("t1", "alice", "secret"))
	require.Len(t, sent, 1)
	assert.Equal(t, "/alarm/alarms", sent[0].Path)
	assert.True(t, strings.HasPrefix(sent[0].Authorization, "Basic "), sent[0].Authorization)
	assert.Equal(t, "Basic dDEvYWxpY2U6c2VjcmV0", sent[0].Authorization, "t1/alice:secret")
}

func TestAuthConstructorPasswordUsesTheTokenExchange(t *testing.T) {
	sent := listAlarms(t, authentication.Password("t12345", "admin", "admin-pass"))
	require.GreaterOrEqual(t, len(sent), 2)
	assert.Contains(t, sent[0].Path, "/tenant/oauth", "the token request comes first")
	last := sent[len(sent)-1]
	assert.Equal(t, "/alarm/alarms", last.Path)
	assert.True(t, strings.HasPrefix(last.Authorization, "Bearer "), last.Authorization)
}

func TestAuthConstructorBearer(t *testing.T) {
	sent := listAlarms(t, authentication.Bearer("abc"))
	require.Len(t, sent, 1)
	assert.Equal(t, "Bearer abc", sent[0].Authorization)
}

func TestAuthConstructorFromTokenSource(t *testing.T) {
	ts := authentication.TokenSourceFunc(func() (*authentication.Token, error) {
		return &authentication.Token{AccessToken: "abc"}, nil
	})
	sent := listAlarms(t, authentication.FromTokenSource(ts))
	require.Len(t, sent, 1)
	assert.Equal(t, "Bearer abc", sent[0].Authorization)
}
