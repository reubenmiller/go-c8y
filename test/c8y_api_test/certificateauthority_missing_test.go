package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testclient"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A tenant without a certificate authority: Get and Delete report the 404 as a
// failure (Status Failed, HTTPStatus 404), and the delete sends only the
// lookup. IgnoreNotFound is the caller's opt-in.
func Test_CertificateAuthority_Missing(t *testing.T) {
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"certificates":[],"statistics":{"currentPage":1,"pageSize":5}}`))
	}))
	t.Cleanup(srv.Close)
	client := testclient.Must(api.ClientOptions{BaseURL: srv.URL})
	ctx := context.Background()
	opt := certificateauthority.GetOptions{Tenant: "t100"}

	got := client.TrustedCertificates.CertificateAuthority.Get(ctx, opt)
	require.Error(t, got.Err)
	assert.True(t, api.IsNotFound(got.Err))
	assert.Equal(t, http.StatusNotFound, got.HTTPStatus)
	assert.Equal(t, op.StatusFailed, got.Status)
	assert.False(t, got.Retryable)
	assert.Equal(t, 1, got.Attempts)

	requests.Store(0)
	del := client.TrustedCertificates.CertificateAuthority.Delete(ctx, certificateauthority.DeleteOptions(opt))
	require.Error(t, del.Err)
	assert.True(t, api.IsNotFound(del.Err))
	assert.Equal(t, http.StatusNotFound, del.HTTPStatus)
	assert.Equal(t, op.StatusFailed, del.Status)
	assert.Equal(t, int64(1), requests.Load(), "only the lookup is sent")

	ignored := del.IgnoreNotFound()
	assert.NoError(t, ignored.Err)
	assert.Equal(t, op.StatusSkipped, ignored.Status)
}
