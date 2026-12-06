package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/versions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificaterevocationlist"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
)

func assertNoUploadSource[T any](t *testing.T, name string, res op.Result[T]) {
	t.Helper()
	assert.ErrorIs(t, res.Err, core.ErrNoUploadSource, name)
	assert.Equal(t, op.StatusFailed, res.Status, name)
	assert.False(t, res.Retryable, name)
}

// An upload without a FilePath or Reader fails before a request is sent: no
// panic and no empty upload (docs/API_DESIGN.md, "Upload without a source").
func Test_UploadsWithoutSourceFail(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	assertNoUploadSource(t, "binaries.Create", client.Binaries.Create(ctx, binaries.CreateOptions{}))
	assertNoUploadSource(t, "binaries.Update", client.Binaries.Update(ctx, "1", binaries.UpdateOptions{}))
	assertNoUploadSource(t, "applications.Upload", client.Applications.Upload(ctx, "1", applications.UploadOptions{}))
	assertNoUploadSource(t, "versions.Create", client.Applications.Versions.Create(ctx, "1", versions.CreateOptions{Version: "1.0.0"}))
	assertNoUploadSource(t, "microservices.Upload", client.Microservices.Upload(ctx, "1", microservices.UploadOptions{}))
	assertNoUploadSource(t, "registration.CreateBulk", client.Devices.Registration.CreateBulk(ctx, registration.CreateBulkOptions{}))
	assertNoUploadSource(t, "eventbinaries.Create", client.Events.Binaries.Create(ctx, "1", eventbinaries.CreateOptions{}))
	assertNoUploadSource(t, "eventbinaries.Update", client.Events.Binaries.Update(ctx, "1", eventbinaries.UpdateOptions{}))
	assertNoUploadSource(t, "eventbinaries.Upsert", client.Events.Binaries.Upsert(ctx, "1", eventbinaries.CreateOptions{}))
	assertNoUploadSource(t, "revocationlist.AddFile", client.TrustedCertificates.RevocationList.AddFile(ctx, certificaterevocationlist.AddFileOptions{}))
}
