package api_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A dry run of a method which uploads a file and then writes an item reports
// the upload, the write and the link, and sends nothing. The ids of what would
// be created are placeholders. A real run uploads once and writes the url of the
// uploaded binary.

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
		"softwareversions.Create": {
			run: func(ctx context.Context, c *api.Client) (bool, error) {
				r := c.Repository.Software.Versions.Create(ctx, "1", softwareversions.CreateOptions{Version: "1.0.0", File: uploadFile()})
				return r.DryRun, r.Err
			},
			wantPath: "/inventory/managedObjects/1/childAdditions", method: http.MethodPost,
		},
		"firmwareversions.Create": {
			run: func(ctx context.Context, c *api.Client) (bool, error) {
				r := c.Repository.Firmware.Versions.Create(ctx, "1", firmwareversions.CreateOptions{Version: "1.0.0", File: uploadFile()})
				return r.DryRun, r.Err
			},
			wantPath: "/inventory/managedObjects/1/childAdditions", method: http.MethodPost,
		},
		"firmwarepatches.Create": {
			run: func(ctx context.Context, c *api.Client) (bool, error) {
				r := c.Repository.Firmware.Patches.Create(ctx, "1", firmwarepatches.CreateOptions{Version: "1.0.1", DependencyVersion: "1.0.0", File: uploadFile()})
				return r.DryRun, r.Err
			},
			wantPath: "/inventory/managedObjects/1/childAdditions", method: http.MethodPost,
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
				require.Len(t, got, 3, "the upload, the write and the link are reported: %+v", got)
				assert.Equal(t, reportedRequest{Method: http.MethodPost, Path: "/inventory/binaries"}, got[0])
				assert.Equal(t, tc.method, got[1].Method)
				assert.Equal(t, tc.wantPath, got[1].Path)
				assert.Contains(t, got[1].Body, srv.URL()+"/inventory/binaries/{binaryId}", "the body gets the placeholder url")
				assert.Equal(t, http.MethodPost, got[2].Method)
				if tc.method == http.MethodPut {
					assert.Equal(t, tc.wantPath+"/childAdditions", got[2].Path)
				} else if !mocks { // a mock response has an id
					assert.Equal(t, "/inventory/managedObjects/{id}/childAdditions", got[2].Path)
				}
				assert.JSONEq(t, `{"managedObject":{"id":"{binaryId}"}}`, got[2].Body)
			})
		}
	}
}

// The dry run of a deploy reports each request, with the id of the application
// when it exists
func TestDryRunDeploy_ReportsEachRequest(t *testing.T) {
	testcore.SkipLive(t) // the fake server counts the requests which reach it
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	web := writeWebApp(t, filepath.Join(t.TempDir(), "build"), "")
	manifest := filepath.Join(t.TempDir(), "cumulocity.json")
	require.NoError(t, os.WriteFile(manifest, []byte(`{"name":"svc1","requiredRoles":["ROLE_A"]}`), 0o600))

	hosted := func(ctx context.Context) (string, error) {
		r := client.Applications.DeployHosted(ctx, "", "web1", applications.DeployHostedOptions{Path: web})
		return r.Data.ID(), r.Err
	}
	service := func(ctx context.Context) (string, error) {
		r := client.Microservices.Deploy(ctx, "", "svc1", microservices.DeployOptions{File: manifest})
		return r.Data.ID(), r.Err
	}
	check := func(run func(context.Context) (string, error), want ...string) {
		t.Helper()
		srv.ResetRequests()
		ctx, reported := reportDryRun(t, false)
		_, err := run(ctx)
		require.NoError(t, err)
		got := []string{}
		for _, r := range reported() {
			if r.Method != http.MethodGet {
				got = append(got, r.Method+" "+r.Path+" "+r.Body)
			}
		}
		require.Len(t, got, len(want), "%v", got)
		for i := range want {
			assert.Contains(t, got[i], want[i])
		}
		for _, r := range srv.Requests() {
			if r.Path != "/tenant/oauth/token" { // the login of the lookup
				assert.Equal(t, http.MethodGet, r.Method, "a dry run changes nothing: %s", r.Path)
			}
		}
	}

	check(hosted, "POST /application/applications ", "POST /application/applications/{id}/binaries",
		`PUT /application/applications/{id} {"activeVersionId":"{binaryId}"}`)
	check(service, "POST /application/applications ", "PUT /application/applications/{id} ", "/applications/{id}\"")

	webID, err := hosted(context.Background())
	require.NoError(t, err)
	serviceID, err := service(context.Background())
	require.NoError(t, err)
	check(hosted, "POST /application/applications/"+webID+"/binaries", "PUT /application/applications/"+webID+` {"activeVersionId":"{binaryId}"}`)
	check(service, "PUT /application/applications/"+serviceID, "/applications/"+serviceID+"\"")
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
