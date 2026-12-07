package api_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A dry run of a method which uploads a file and then writes an item reports
// the upload and the write, sends neither, writes the placeholder url and links
// nothing (change query-filter-residue, D6). A real run uploads once and
// writes the url of the uploaded binary.

const dryRunPlaceholderURL = "{host}/inventory/binaries/{id}"

type reportedRequest struct {
	Method, Path, Body string
}

// reportDryRun returns a context in dry-run mode (with mock responses when
// mocks is true) whose handler records the requests which it gets, and the
// function which returns them.
func reportDryRun(t *testing.T, mocks bool) (context.Context, func() []reportedRequest) {
	t.Helper()
	var mu sync.Mutex
	var got []reportedRequest
	ctx := api.WithMockResponses(api.WithDryRun(context.Background(), true), mocks)
	ctx = api.WithDryRunHandler(ctx, func(r *http.Request) {
		body := ""
		// the body of the multipart upload is not of interest, and a body
		// which cannot be read again is not reported
		if r.GetBody != nil && !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			if rc, err := r.GetBody(); err == nil {
				b, _ := io.ReadAll(rc)
				body = string(b)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		got = append(got, reportedRequest{Method: r.Method, Path: r.URL.Path, Body: body})
	})
	return ctx, func() []reportedRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]reportedRequest(nil), got...)
	}
}

func uploadFile() core.UploadFileOptions {
	return core.UploadFileOptions{Reader: strings.NewReader("data"), Name: "f.txt"}
}

func TestDryRunUpload_ReportsTheUploadAndSendsNothing(t *testing.T) {
	testcore.SkipLive(t) // the fake server counts the requests which reach it
	cases := map[string]struct {
		run      func(ctx context.Context, c *api.Client) (dryRun bool, err error)
		wantPath string // the path of the write after the upload
		method   string
	}{
		"configuration.Update with File": {
			run: func(ctx context.Context, c *api.Client) (bool, error) {
				r := c.Repository.Configuration.Update(ctx, "1", configuration.UpdateOptions{Body: map[string]any{"name": "x"}, File: uploadFile()})
				return r.DryRun, r.Err
			},
			wantPath: "/inventory/managedObjects/1", method: http.MethodPut,
		},
		"configuration.Create with Body and File": {
			run: func(ctx context.Context, c *api.Client) (bool, error) {
				r := c.Repository.Configuration.Create(ctx, configuration.CreateOptions{Body: map[string]any{"name": "x"}, File: uploadFile()})
				return r.DryRun, r.Err
			},
			wantPath: "/inventory/managedObjects", method: http.MethodPost,
		},
		"firmwareitems.Create with Body and File": {
			run: func(ctx context.Context, c *api.Client) (bool, error) {
				r := c.Repository.Firmware.Items.Create(ctx, firmwareitems.CreateOptions{Body: map[string]any{"name": "x"}, File: uploadFile()})
				return r.DryRun, r.Err
			},
			wantPath: "/inventory/managedObjects", method: http.MethodPost,
		},
		"managedobjects.CreateWithBinary": {
			run: func(ctx context.Context, c *api.Client) (bool, error) {
				r := c.ManagedObjects.CreateWithBinary(ctx, managedobjects.CreateWithBinaryOptions{
					Body: map[string]any{"name": "x"}, File: uploadFile(), SetURLField: true, AddChildAddition: true,
				})
				return r.DryRun, r.Err
			},
			wantPath: "/inventory/managedObjects", method: http.MethodPost,
		},
	}
	for name, tc := range cases {
		for _, mocks := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/mocks=%v", name, mocks), func(t *testing.T) {
				client, srv := testcore.CreateTestClientWithFakeServer(t)
				srv.ResetRequests()
				ctx, reported := reportDryRun(t, mocks)

				dryRun, err := tc.run(ctx, client)
				require.NoError(t, err)
				assert.True(t, dryRun)

				assert.Empty(t, srv.Requests(), "a dry run sends nothing")
				got := reported()
				require.Len(t, got, 2, "the upload and the write are reported, and no link: %+v", got)
				assert.Equal(t, reportedRequest{Method: http.MethodPost, Path: "/inventory/binaries"}, got[0])
				assert.Equal(t, tc.method, got[1].Method)
				assert.Equal(t, tc.wantPath, got[1].Path)
				assert.Contains(t, got[1].Body, dryRunPlaceholderURL, "the body gets the placeholder url")
			})
		}
	}
}

func TestRealUploadAndWrite_UploadsOnceWithoutApprovingTheUpload(t *testing.T) {
	testcore.SkipLive(t) // creates data, and the fake server counts the requests
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	srv.ResetRequests()

	var approved []string
	ctx := api.WithRequestApprover(context.Background(), func(r *http.Request) (bool, error) {
		approved = append(approved, r.Method+" "+r.URL.Path)
		return true, nil
	})

	res := client.Repository.Configuration.Create(ctx, configuration.CreateOptions{Body: map[string]any{"name": "x"}, File: uploadFile()})
	require.NoError(t, res.Err)

	var uploads int
	for _, r := range srv.Requests() {
		if r.Method == http.MethodPost && r.Path == "/inventory/binaries" {
			uploads++
		}
	}
	assert.Equal(t, 1, uploads, "one upload")
	assert.NotContains(t, approved, "POST /inventory/binaries", "the upload is not approved")
	assert.Contains(t, approved, "POST /inventory/managedObjects", "the write is approved")
}
