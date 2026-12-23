package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tokenServer records the logins and the Authorization header of each other
// request. It answers 401 to the headers in reject, and 401 to the login when
// loginFails.
type tokenServer struct {
	*httptest.Server
	mu         sync.Mutex
	logins     int
	sent       []string
	reject     map[string]string
	loginFails bool
	issued     string
}

func newTokenServer(t *testing.T) *tokenServer {
	s := &tokenServer{reject: map[string]string{}, issued: testJWT(t, time.Hour, "issued")}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/tenant/oauth/token" {
			s.logins++
			if s.loginFails {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"` + s.issued + `"}`))
			return
		}
		authz := r.Header.Get("Authorization")
		s.sent = append(s.sent, authz)
		if msg, ok := s.reject[authz]; ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"security/Unauthorized","message":"` + msg + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"1","alarms":[]}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *tokenServer) seen() (int, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins, append([]string(nil), s.sent...)
}

func testJWT(t *testing.T, validFor time.Duration, id string) string {
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"exp": time.Now().Add(validFor).Unix(), "jti": id,
	}).SignedString([]byte("test"))
	require.NoError(t, err)
	return raw
}

func (s *tokenServer) client(t *testing.T, auth authentication.AuthOptions) *api.Client {
	c, err := api.NewClient(api.ClientOptions{
		BaseURL: s.URL,
		Auth:    auth,
		Retry:   &api.RetryOptions{WaitMin: time.Millisecond, WaitMax: time.Millisecond},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func userAndToken(token string) authentication.AuthOptions {
	return authentication.AuthOptions{Tenant: "t1", Username: "user", Password: "secret", Token: token}
}

func getAlarms(c *api.Client) error {
	return c.Alarms.List(context.Background(), alarms.ListOptions{}).Err
}

func createAlarm(c *api.Client) error {
	return c.Alarms.Create(context.Background(), alarms.CreateOptions{Type: "t", Text: "x"}).Err
}

func TestGivenToken_IsUsedBeforeThePassword(t *testing.T) {
	for name, token := range map[string]string{"jwt": testJWT(t, time.Hour, "given"), "opaque": "opaque-token"} {
		t.Run(name, func(t *testing.T) {
			s := newTokenServer(t)
			c := s.client(t, userAndToken(token))
			require.NoError(t, createAlarm(c))
			require.NoError(t, getAlarms(c))

			logins, sent := s.seen()
			assert.Zero(t, logins)
			assert.Equal(t, []string{"Bearer " + token, "Bearer " + token}, sent)
		})
	}
}

func TestGivenToken_SetAuthAndSetTokenUseTheNewToken(t *testing.T) {
	s := newTokenServer(t)
	c := s.client(t, userAndToken("first"))
	require.NoError(t, getAlarms(c))
	c.SetToken("second")
	require.NoError(t, getAlarms(c))
	c.SetAuth(userAndToken("third"))
	require.NoError(t, getAlarms(c))

	logins, sent := s.seen()
	assert.Zero(t, logins)
	assert.Equal(t, []string{"Bearer first", "Bearer second", "Bearer third"}, sent)
}

func TestGivenToken_ExpiredIsRenewedWithThePassword(t *testing.T) {
	s := newTokenServer(t)
	c := s.client(t, userAndToken(testJWT(t, -time.Minute, "old")))
	require.NoError(t, createAlarm(c))

	logins, sent := s.seen()
	assert.Equal(t, 1, logins)
	assert.Equal(t, []string{"Bearer " + s.issued}, sent)
}

func TestGivenToken_RejectedIsRenewedWithThePassword(t *testing.T) {
	for _, message := range []string{"Token is terminated", "Invalid Credentials!"} {
		t.Run(message, func(t *testing.T) {
			s := newTokenServer(t)
			s.reject["Bearer rejected"] = message
			c := s.client(t, userAndToken("rejected"))
			require.NoError(t, getAlarms(c))

			logins, sent := s.seen()
			assert.Equal(t, 1, logins)
			assert.Equal(t, []string{"Bearer rejected", "Bearer " + s.issued}, sent)
		})
	}
}

// A POST is not sent twice, but the next request signs in.
func TestGivenToken_RejectedPostIsSentOnce(t *testing.T) {
	s := newTokenServer(t)
	s.reject["Bearer rejected"] = "Invalid Credentials!"
	c := s.client(t, userAndToken("rejected"))
	require.Error(t, createAlarm(c))
	require.NoError(t, getAlarms(c))

	logins, sent := s.seen()
	assert.Equal(t, 1, logins)
	assert.Equal(t, []string{"Bearer rejected", "Bearer " + s.issued}, sent)
}

func TestGivenToken_RejectedWithAWrongPasswordFails(t *testing.T) {
	s := newTokenServer(t)
	s.loginFails = true
	s.reject["Bearer rejected"] = "Invalid Credentials!"
	c := s.client(t, userAndToken("rejected"))
	require.Error(t, getAlarms(c))

	logins, sent := s.seen()
	assert.Equal(t, 1, logins)
	assert.Equal(t, []string{"Bearer rejected"}, sent)
}

func TestDisableAutoLogin(t *testing.T) {
	expired := testJWT(t, -time.Minute, "old")
	for name, token := range map[string]string{"expired": expired, "rejected": "rejected"} {
		for _, message := range []string{"Token is terminated", "Invalid Credentials!"} {
			t.Run(name+" "+message, func(t *testing.T) {
				s := newTokenServer(t)
				s.reject["Bearer "+token] = message
				auth := userAndToken(token)
				auth.DisableAutoLogin = true
				c := s.client(t, auth)
				require.Error(t, getAlarms(c))

				logins, sent := s.seen()
				assert.Zero(t, logins)
				assert.Equal(t, []string{"Bearer " + token}, sent)
			})
		}
	}

	t.Run("a password without a token is sent as basic auth", func(t *testing.T) {
		s := newTokenServer(t)
		c := s.client(t, authentication.AuthOptions{Tenant: "t1", Username: "user", Password: "secret", DisableAutoLogin: true})
		require.NoError(t, getAlarms(c))

		logins, sent := s.seen()
		assert.Zero(t, logins)
		assert.Equal(t, []string{"Basic dDEvdXNlcjpzZWNyZXQ="}, sent)
	})

	t.Run("Login still signs in", func(t *testing.T) {
		s := newTokenServer(t)
		auth := userAndToken("given")
		auth.DisableAutoLogin = true
		c := s.client(t, auth)
		_, err := c.Login(context.Background())
		require.NoError(t, err)
		require.NoError(t, getAlarms(c))

		logins, sent := s.seen()
		assert.Equal(t, 1, logins)
		assert.Equal(t, []string{"Bearer " + s.issued}, sent)
	})
}

// A client with only a token has nothing to renew it with: one request.
func TestTokenOnly_RevokedTokenIsSentOnce(t *testing.T) {
	s := newTokenServer(t)
	s.reject["Bearer revoked"] = "Token is terminated"
	c := s.client(t, authentication.AuthOptions{Token: "revoked"})
	require.Error(t, getAlarms(c))

	logins, sent := s.seen()
	assert.Zero(t, logins)
	assert.Equal(t, []string{"Bearer revoked"}, sent)
}

// Requests which are refused at the same time for the given token cause one login.
func TestGivenToken_ParallelRequests(t *testing.T) {
	for name, token := range map[string]string{
		"valid":    testJWT(t, time.Hour, "given"),
		"expired":  testJWT(t, -time.Minute, "old"),
		"rejected": "rejected",
	} {
		t.Run(name, func(t *testing.T) {
			s := newTokenServer(t)
			s.reject["Bearer rejected"] = "Token is terminated"
			c := s.client(t, userAndToken(token))
			var wg sync.WaitGroup
			errs := make(chan error, 20)
			for range cap(errs) {
				wg.Go(func() { errs <- getAlarms(c) })
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				require.NoError(t, err)
			}
			logins, sent := s.seen()
			if name == "valid" {
				assert.Zero(t, logins)
				assert.Len(t, sent, 20)
			} else {
				assert.Equal(t, 1, logins)
			}
		})
	}
}

// A user name without a password can not sign in: the given token is all there is.
func TestGivenToken_WithoutAPassword(t *testing.T) {
	for name, token := range map[string]string{"expired": testJWT(t, -time.Minute, "old"), "rejected": "rejected"} {
		t.Run(name, func(t *testing.T) {
			s := newTokenServer(t)
			s.reject["Bearer "+token] = "Token is terminated"
			auth := userAndToken(token)
			auth.Password = ""
			c := s.client(t, auth)
			require.Error(t, getAlarms(c))
			require.Error(t, createAlarm(c))

			logins, sent := s.seen()
			assert.Zero(t, logins)
			assert.Equal(t, []string{"Bearer " + token, "Bearer " + token}, sent)
		})
	}
}

// Without retries the request fails, and the next one signs in.
func TestGivenToken_RejectedWithoutRetries(t *testing.T) {
	s := newTokenServer(t)
	s.reject["Bearer rejected"] = "Invalid Credentials!"
	c, err := api.NewClient(api.ClientOptions{
		BaseURL: s.URL,
		Auth:    userAndToken("rejected"),
		Retry:   &api.RetryOptions{Count: api.RetryNone},
	})
	require.NoError(t, err)
	require.Error(t, getAlarms(c))
	require.NoError(t, getAlarms(c))

	logins, sent := s.seen()
	assert.Equal(t, 1, logins)
	assert.Equal(t, []string{"Bearer rejected", "Bearer " + s.issued}, sent)
}
