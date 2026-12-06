package api

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/versions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartgroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificaterevocationlist"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// safetyRequest is what the recording server saw.
type safetyRequest struct {
	method, path, rawQuery, body string
}

type safetyRecorder struct {
	mu       sync.Mutex
	requests []safetyRequest
}

func (r *safetyRecorder) handler(w http.ResponseWriter, req *http.Request) {
	b, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	r.requests = append(r.requests, safetyRequest{req.Method, req.URL.Path, req.URL.RawQuery, string(b)})
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"id":"1"}`))
}

func (r *safetyRecorder) all() []safetyRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]safetyRequest(nil), r.requests...)
}

func assertNoUploadSource[T any](t *testing.T, res op.Result[T], rec *safetyRecorder) {
	t.Helper()
	require.Error(t, res.Err)
	assert.ErrorIs(t, res.Err, core.ErrNoUploadSource)
	assert.Equal(t, op.StatusFailed, res.Status)
	assert.False(t, res.Retryable)
	assert.Empty(t, rec.all(), "no request is sent")
}

func TestUpload_BinaryCreateWithZeroOptions(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	assertNoUploadSource(t, c.Binaries.Create(context.Background(), binaries.CreateOptions{}), rec)
}

func TestUpload_BinaryUpdateWithZeroOptions(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	assertNoUploadSource(t, c.Binaries.Update(context.Background(), "10", binaries.UpdateOptions{}), rec)
}

func TestUpload_ApplicationVersionFromFilePath(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	file := filepath.Join(t.TempDir(), "app.zip")
	require.NoError(t, os.WriteFile(file, []byte("zip-content"), 0o600))

	res := c.Applications.Versions.Create(context.Background(), "12", versions.CreateOptions{
		Version: "1.0.0",
		File:    core.UploadFileOptions{FilePath: file},
	})
	require.NoError(t, res.Err)
	reqs := rec.all()
	require.Len(t, reqs, 1)
	assert.Contains(t, reqs[0].body, "zip-content", "the multipart request carries the content of the file")
	assert.Contains(t, reqs[0].body, "app.zip", "the part is named after the file")
}

func TestUpload_ApplicationVersionWithZeroOptions(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	assertNoUploadSource(t, c.Applications.Versions.Create(context.Background(), "12", versions.CreateOptions{Version: "1"}), rec)
}

func TestUpload_ApplicationUploadWithZeroOptionsSendsNoResolveRequest(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	assertNoUploadSource(t, c.Applications.Upload(context.Background(), "name:my-app", applications.UploadOptions{}), rec)
}

func TestUpload_RequestFormFileWithoutReader(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	for name, file := range map[string]io.Reader{
		"value":   FormFile{FileName: "a.bin"},
		"pointer": &FormFile{FileName: "a.bin"},
		"nil":     (*FormFile)(nil),
	} {
		t.Run(name, func(t *testing.T) {
			res := c.Request(context.Background(), RequestOptions{
				Method:   http.MethodPost,
				Path:     "/example",
				FormData: map[string]io.Reader{"file": file},
			})
			assertNoUploadSource(t, res, rec)
		})
	}
}

func TestUsers_ResetPasswordSendsOnlyTheTenantInTheQuery(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	res := c.Users.ResetPassword(context.Background(), users.ResetPasswordOptions{
		Tenant:           "t123",
		Token:            "secret-token",
		Email:            "user@example.com",
		NewPassword:      "new-Passw0rd!",
		PasswordStrength: users.CalculatePasswordStrength("new-Passw0rd!"),
	})
	require.NoError(t, res.Err)
	reqs := rec.all()
	require.Len(t, reqs, 1)
	assert.Equal(t, "tenantId=t123", reqs[0].rawQuery)
	for _, secret := range []string{"secret-token", "user@example.com", "new-Passw0rd", "user%40example.com"} {
		assert.NotContains(t, reqs[0].rawQuery, secret)
	}
	for _, field := range []string{`"token":"secret-token"`, `"email":"user@example.com"`, `"newPassword":"new-Passw0rd!"`} {
		assert.Contains(t, reqs[0].body, field)
	}
}

func TestUsers_ResetPasswordWithoutTenantHasNoQuery(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	require.NoError(t, c.Users.ResetPassword(context.Background(), users.ResetPasswordOptions{Token: "t", Email: "e", NewPassword: "p"}).Err)
	require.Len(t, rec.all(), 1)
	assert.Empty(t, rec.all()[0].rawQuery)
}

func TestApplications_ListByTenantAndOwnerKeepTheTenantOutOfTheQuery(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	_ = c.Applications.ListByTenant(context.Background(), applications.ListByTenantOptions{Tenant: "t123"})
	_ = c.Applications.ListByOwner(context.Background(), applications.ListByOwnerOptions{Tenant: "t123"})
	reqs := rec.all()
	require.Len(t, reqs, 2)
	assert.True(t, strings.HasSuffix(reqs[0].path, "/applicationsByTenant/t123"), reqs[0].path)
	assert.True(t, strings.HasSuffix(reqs[1].path, "/applicationsByOwner/t123"), reqs[1].path)
	for _, r := range reqs {
		assert.NotContains(t, r.rawQuery, "Tenant")
		assert.NotContains(t, r.rawQuery, "t123")
	}
}

func TestGroups_EmptyQueryIsNotSent(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	ctx := context.Background()
	_ = c.DeviceGroups.List(ctx, devicegroups.ListOptions{})
	_ = c.SmartGroups.List(ctx, smartgroups.ListOptions{})
	_ = c.DeviceProfiles.List(ctx, deviceprofiles.ListOptions{})
	reqs := rec.all()
	require.Len(t, reqs, 3)
	for _, r := range reqs {
		assert.NotContains(t, r.rawQuery, "query=", r.path)
	}
	_ = c.DeviceGroups.List(ctx, devicegroups.ListOptions{Query: "$filter=(has(c8y_IsDeviceGroup))"})
	assert.Contains(t, rec.all()[3].rawQuery, "query=")
}

// Every upload method fails without a source (TestZeroUploadOptions covers all
// of them in a subprocess; these calls run in this process).
func TestUpload_ZeroOptionsInProcess(t *testing.T) {
	rec := &safetyRecorder{}
	c := newShapeClient(t, rec.handler)
	ctx := context.Background()
	assertNoUploadSource(t, c.Microservices.Upload(ctx, "name:svc", microservices.UploadOptions{}), rec)
	assertNoUploadSource(t, c.Devices.Registration.CreateBulk(ctx, registration.CreateBulkOptions{}), rec)
	assertNoUploadSource(t, c.TrustedCertificates.RevocationList.AddFile(ctx, certificaterevocationlist.AddFileOptions{}), rec)
	assertNoUploadSource(t, c.Events.Binaries.Create(ctx, "1", eventbinaries.CreateOptions{}), rec)
	assertNoUploadSource(t, c.Events.Binaries.Update(ctx, "1", eventbinaries.UpdateOptions{}), rec)
	assertNoUploadSource(t, c.Events.Binaries.Upsert(ctx, "1", eventbinaries.CreateOptions{}), rec)
}
