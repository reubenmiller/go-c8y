package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/goroutines"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lifecycleServer records every request ("METHOD /path") and answers the tenant
// lookup with tenant t100. lookupStatus (when set) is used for the next lookups
// and lookupDelay delays them.
type lifecycleServer struct {
	*httptest.Server
	mu           sync.Mutex
	requests     []string
	lookupStatus []int // consumed one per lookup; empty means 200
	lookupDelay  time.Duration
	lookupBlock  chan struct{} // when set, a lookup waits for it or for the client to leave
}

func newLifecycleServer(t *testing.T) *lifecycleServer {
	t.Helper()
	ls := &lifecycleServer{}
	ls.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ls.mu.Lock()
		ls.requests = append(ls.requests, r.Method+" "+r.URL.Path)
		status := http.StatusOK
		if r.URL.Path == "/tenant/currentTenant" && len(ls.lookupStatus) > 0 {
			status = ls.lookupStatus[0]
			ls.lookupStatus = ls.lookupStatus[1:]
		}
		delay, block := ls.lookupDelay, ls.lookupBlock
		ls.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/tenant/currentTenant" {
			if block != nil {
				select {
				case <-block:
				case <-r.Context().Done():
					return
				}
			}
			time.Sleep(delay)
			w.WriteHeader(status)
			if status >= 400 {
				_, _ = w.Write([]byte(`{"error":"general/internalError","message":"lookup failed"}`))
				return
			}
			_, _ = w.Write([]byte(`{"name":"t100"}`))
			return
		}
		_, _ = w.Write([]byte(`{"applications":[],"statistics":{"currentPage":1,"pageSize":5},"id":"1"}`))
	}))
	t.Cleanup(ls.Close)
	return ls
}

func (ls *lifecycleServer) seen() []string {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	return append([]string(nil), ls.requests...)
}

func (ls *lifecycleServer) count(request string) int {
	n := 0
	for _, r := range ls.seen() {
		if r == request {
			n++
		}
	}
	return n
}

func lifecycleAuth() authentication.AuthOptions {
	return authentication.AuthOptions{
		Username: "u", Password: "p",
		AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
	}
}

const tenantLookup = "GET /tenant/currentTenant"

// wrapsStatus reports whether a *core.Error with the HTTP status is in the
// chain of err.
func wrapsStatus(err error, status int) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if ce, ok := err.(*core.Error); ok && ce.Code == status { //nolint:errorlint // walks the chain by hand to see every *core.Error
			return true
		}
	}
	return false
}

func Test_NewClient_SendsNoRequest(t *testing.T) {
	ls := newLifecycleServer(t)

	t.Run("without a tenant, basic", func(t *testing.T) {
		_, err := NewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})
		require.NoError(t, err)
	})
	t.Run("without a tenant, password exchanged for a token", func(t *testing.T) {
		_, err := NewClient(ClientOptions{BaseURL: ls.URL, Auth: authentication.AuthOptions{Username: "u", Password: "p"}})
		require.NoError(t, err)
	})
	t.Run("from the environment", func(t *testing.T) {
		t.Setenv("C8Y_HOST", ls.URL)
		t.Setenv("C8Y_USER", "u")
		t.Setenv("C8Y_PASSWORD", "p")
		t.Setenv("C8Y_TOKEN", "")
		t.Setenv("C8Y_TENANT", "")
		_, err := NewClientFromEnvironment(ClientOptions{})
		require.NoError(t, err)
	})
	t.Run("with a tenant", func(t *testing.T) {
		auth := lifecycleAuth()
		auth.Tenant = "t100"
		_, err := NewClient(ClientOptions{BaseURL: ls.URL, Auth: auth})
		require.NoError(t, err)
	})
	assert.Empty(t, ls.seen(), "no request at construction")
}

func Test_NewClient_StartsNoGoroutine(t *testing.T) {
	ls := newLifecycleServer(t)
	baseline := goroutines.Count()
	for range 100 {
		_, err := NewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})
		require.NoError(t, err)
	}
	goroutines.WaitForBaseline(t, baseline, 2*time.Second)
}

// The leak check sees a goroutine of the module, so a pass above is not by
// blindness.
func Test_Goroutines_HelperSeesAGoroutine(t *testing.T) {
	baseline := goroutines.Count()
	stop := make(chan struct{})
	go func() { <-stop }()
	assert.Greater(t, goroutines.Count(), baseline)
	close(stop)
	goroutines.WaitForBaseline(t, baseline, 2*time.Second)
}

func Test_LazyTenant_FirstTenantRequestLooksUp(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})

	result := client.Applications.ListByTenant(t.Context(), applications.ListByTenantOptions{})
	require.NoError(t, result.Err)
	assert.Equal(t, []string{tenantLookup, "GET /application/applicationsByTenant/t100"}, ls.seen())
	assert.Equal(t, "t100", client.Auth().Tenant)

	result = client.Applications.ListByTenant(t.Context(), applications.ListByTenantOptions{})
	require.NoError(t, result.Err)
	assert.Equal(t, 1, ls.count(tenantLookup), "the second request sends no lookup")
}

func Test_LazyTenant_ConcurrentFirstRequestsShareOneLookup(t *testing.T) {
	ls := newLifecycleServer(t)
	ls.lookupDelay = 100 * time.Millisecond
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})

	var wg sync.WaitGroup
	var failed atomic.Int32
	start := make(chan struct{})
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if r := client.Applications.ListByTenant(t.Context(), applications.ListByTenantOptions{}); r.Err != nil {
				failed.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	assert.Zero(t, failed.Load())
	assert.Equal(t, 1, ls.count(tenantLookup))
	assert.Equal(t, 20, ls.count("GET /application/applicationsByTenant/t100"))
}

func Test_LazyTenant_FailedLookupIsNotCached(t *testing.T) {
	ls := newLifecycleServer(t)
	ls.lookupStatus = []int{http.StatusInternalServerError}
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth(), Retry: &RetryOptions{Count: RetryNone}})

	first := client.Applications.ListByTenant(t.Context(), applications.ListByTenantOptions{})
	require.Error(t, first.Err)
	assert.True(t, wrapsStatus(first.Err, http.StatusInternalServerError), "the error wraps the 500 of the lookup: %v", first.Err)
	assert.Contains(t, first.Err.Error(), "lookup failed")
	assert.Equal(t, []string{tenantLookup}, ls.seen(), "the request itself is not sent")
	assert.Empty(t, client.Auth().Tenant)

	second := client.Applications.ListByTenant(t.Context(), applications.ListByTenantOptions{})
	require.NoError(t, second.Err)
	assert.Equal(t, 2, ls.count(tenantLookup))
	assert.Equal(t, "t100", client.Auth().Tenant)
}

func Test_LazyTenant_CancelledContextCancelsTheLookup(t *testing.T) {
	ls := newLifecycleServer(t)
	ls.lookupBlock = make(chan struct{}) // the lookup never answers
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth(), Retry: &RetryOptions{Count: RetryNone}})

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	started := time.Now()
	result := client.Applications.ListByTenant(ctx, applications.ListByTenantOptions{})
	require.Error(t, result.Err)
	assert.ErrorIs(t, result.Err, context.Canceled)
	assert.Less(t, time.Since(started), 5*time.Second)
	assert.Empty(t, client.Auth().Tenant)
	assert.Equal(t, []string{tenantLookup}, ls.seen())
}

func Test_LazyTenant_FollowerOutlivesACancelledLeader(t *testing.T) {
	ls := newLifecycleServer(t)
	ls.lookupBlock = make(chan struct{})
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth(), Retry: &RetryOptions{Count: RetryNone}})

	leaderCtx, cancelLeader := context.WithCancel(t.Context())
	leaderDone := make(chan error, 1)
	go func() {
		leaderDone <- client.Applications.ListByTenant(leaderCtx, applications.ListByTenantOptions{}).Err
	}()
	require.Eventually(t, func() bool { return ls.count(tenantLookup) == 1 }, 5*time.Second, 10*time.Millisecond)

	followerDone := make(chan error, 1)
	go func() {
		followerDone <- client.Applications.ListByTenant(t.Context(), applications.ListByTenantOptions{}).Err
	}()
	time.Sleep(100 * time.Millisecond)
	cancelLeader()
	require.Error(t, <-leaderDone)

	// the follower looks up again with its own context
	require.Eventually(t, func() bool { return ls.count(tenantLookup) == 2 }, 5*time.Second, 10*time.Millisecond)
	close(ls.lookupBlock)
	require.NoError(t, <-followerDone)
	assert.Equal(t, "t100", client.Auth().Tenant)
}

func Test_LazyTenant_NoLookupWithoutATenantPath(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})

	result := client.Alarms.Get(t.Context(), "1", alarms.GetOptions{})
	require.NoError(t, result.Err)
	assert.Equal(t, []string{"GET /alarm/alarms/1"}, ls.seen())
}

func Test_LazyTenant_ContextTenantWinsWithoutALookup(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})

	ctx := WithTenant(t.Context(), "t999")
	require.NoError(t, client.Applications.ListByTenant(ctx, applications.ListByTenantOptions{}).Err)
	assert.Equal(t, []string{"GET /application/applicationsByTenant/t999"}, ls.seen())

	// the credentials of the context carry their own tenant
	ctx = WithAuth(t.Context(), authentication.AuthOptions{Tenant: "t777", Username: "svc", Password: "x",
		AuthType: []authentication.AuthType{authentication.AuthTypeBasic}})
	require.NoError(t, client.Applications.ListByTenant(ctx, applications.ListByTenantOptions{}).Err)
	assert.Equal(t, 0, ls.count(tenantLookup))
	assert.Contains(t, ls.seen(), "GET /application/applicationsByTenant/t777")
	assert.Empty(t, client.Auth().Tenant, "the tenant of a context is not stored in the client")
}

func Test_LazyTenant_NoLookupInADryRun(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})

	_ = client.Applications.ListByTenant(WithDryRun(t.Context(), true), applications.ListByTenantOptions{})
	assert.Empty(t, ls.seen(), "a dry run sends nothing, not even the lookup")
}

// The lookup is the client's own request: the options of the request which
// needs the tenant (extra query parameters and headers, request hooks, no
// authorization) do not apply to it, only its cancellation does.
func Test_LazyTenant_LookupIgnoresTheOptionsOfTheRequest(t *testing.T) {
	type seenRequest struct{ path, query, header, auth string }
	var mu sync.Mutex
	var seen []seenRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, seenRequest{r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Extra"), r.Header.Get("Authorization")})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/tenant/currentTenant" {
			_, _ = w.Write([]byte(`{"name":"t100"}`))
			return
		}
		_, _ = w.Write([]byte(`{"applications":[]}`))
	}))
	t.Cleanup(srv.Close)
	client := mustNewClient(ClientOptions{BaseURL: srv.URL, Auth: lifecycleAuth()})

	var hooked []string
	ctx := WithExtraQueryParams(t.Context(), url.Values{"pageSize": {"20"}})
	ctx = WithExtraHeaders(ctx, map[string]string{"X-Extra": "1"})
	ctx = WithRequestHook(ctx, func(req *http.Request) error {
		hooked = append(hooked, req.URL.Path)
		return nil
	})
	ctx = WithNoAuth(ctx, true)
	require.NoError(t, client.Applications.ListByTenant(ctx, applications.ListByTenantOptions{}).Err)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, seen, 2)
	assert.Equal(t, seenRequest{path: "/tenant/currentTenant", auth: "Basic dTpw"}, seen[0], "the lookup carries none of the request's options")
	assert.Equal(t, "/application/applicationsByTenant/t100", seen[1].path)
	assert.Contains(t, seen[1].query, "pageSize=20")
	assert.Equal(t, "1", seen[1].header)
	assert.Empty(t, seen[1].auth)
	assert.Equal(t, []string{"/application/applicationsByTenant/t100"}, hooked)
}

func Test_Close_IsIdempotentAndConcurrent(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})
	_ = client.Realtime() // created lazily, then closed

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = client.Close()
		}()
	}
	wg.Wait()
	assert.NoError(t, errs[0])
	assert.NoError(t, errs[1])
	assert.NoError(t, client.Close())
}

func Test_Close_ClientWithoutRealtime(t *testing.T) {
	ls := newLifecycleServer(t)
	baseline := goroutines.Count()
	for range 100 {
		client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})
		require.NoError(t, client.Close())
	}
	goroutines.WaitForBaseline(t, baseline, 2*time.Second)
}

func Test_Close_RequestsStillWork(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})
	require.NoError(t, client.Close())
	require.NoError(t, client.Alarms.Get(t.Context(), "1", alarms.GetOptions{}).Err)
}

func Test_Close_NewWebsocketFailsWithErrClientClosed(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})
	require.NoError(t, client.Close())

	conn, resp, err := client.DialWebsocket(t.Context(), strings.Replace(ls.URL, "http", "ws", 1)+"/x", nil)
	assert.Nil(t, conn)
	if resp != nil {
		resp.Body.Close()
	}
	assert.ErrorIs(t, err, ErrClientClosed)

	assert.ErrorIs(t, client.Realtime().ConnectContext(t.Context()), ErrClientClosed)

	stream := client.Alarms.SubscribeStream(t.Context(), "*", alarms.SubscribeStreamOptions{})
	require.Error(t, stream.Err)
	assert.ErrorIs(t, stream.Err, ErrClientClosed)
}

func Test_Realtime_IsCreatedOnFirstUse(t *testing.T) {
	ls := newLifecycleServer(t)
	client := mustNewClient(ClientOptions{BaseURL: ls.URL, Auth: lifecycleAuth()})
	assert.Nil(t, client.realtime, "not created by NewClient")
	first := client.Realtime()
	require.NotNil(t, first)
	assert.Same(t, first, client.Realtime(), "one realtime client per API client")
	require.NoError(t, client.Close())
}
