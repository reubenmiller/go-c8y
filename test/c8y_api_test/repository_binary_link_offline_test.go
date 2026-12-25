package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkOutcome is what an upload call reports about the item it wrote.
type linkOutcome struct {
	id         string
	err        error
	status     op.Status
	httpStatus int
}

func outcome[T interface{ ID() string }](r op.Result[T]) linkOutcome {
	o := linkOutcome{err: r.Err, status: r.Status, httpStatus: r.HTTPStatus}
	// the zero value of a result has no document
	if r.Status != "" {
		o.id = r.Data.ID()
	}
	return o
}

// uploadCalls are the calls of the SDK which upload a binary for an item.
func uploadCalls(t *testing.T, client *api.Client) map[string]func(ctx context.Context) linkOutcome {
	ctx := context.Background()
	sw := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"type": "c8y_Software", "name": "sw", "softwareType": "apt"}})
	require.NoError(t, sw.Err)
	fw := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"type": "c8y_Firmware", "name": "fw"}})
	require.NoError(t, fw.Err)
	file := func() core.UploadFileOptions {
		return core.UploadFileOptions{Name: "f.deb", ContentType: "application/octet-stream", Reader: bytes.NewReader([]byte("content"))}
	}
	path := filepath.Join(t.TempDir(), "f.bin")
	require.NoError(t, os.WriteFile(path, []byte("content"), 0o600))

	repo := client.Repository
	return map[string]func(context.Context) linkOutcome{
		"software version": func(ctx context.Context) linkOutcome {
			return outcome(repo.Software.Versions.Create(ctx, sw.Data.ID(), softwareversions.CreateOptions{Version: "1", File: file()}))
		},
		"firmware version": func(ctx context.Context) linkOutcome {
			return outcome(repo.Firmware.Versions.Create(ctx, fw.Data.ID(), firmwareversions.CreateOptions{Version: "1", File: file()}))
		},
		"firmware patch": func(ctx context.Context) linkOutcome {
			return outcome(repo.Firmware.Patches.Create(ctx, fw.Data.ID(), firmwarepatches.CreateOptions{Version: "2", DependencyVersion: "1", File: file()}))
		},
		"software version upsert": func(ctx context.Context) linkOutcome {
			opt := softwareversions.CreateVersionOptions{SoftwareID: sw.Data.ID(), Version: "3", URL: "https://example.com/3"}
			created := repo.Software.Versions.CreateVersion(ctx, opt)
			require.NoError(t, created.Err)
			opt.URL, opt.File = "", file()
			return outcome(repo.Software.Versions.Upsert(ctx, created.Data.ID(), opt))
		},
		"firmware version upsert": func(ctx context.Context) linkOutcome {
			created := repo.Firmware.Versions.Create(ctx, fw.Data.ID(), firmwareversions.CreateOptions{Version: "3", URL: "https://example.com/3"})
			require.NoError(t, created.Err)
			return outcome(repo.Firmware.Versions.Upsert(ctx, created.Data.ID(), firmwareversions.CreateVersionOptions{FirmwareID: fw.Data.ID(), Version: "3", File: file()}))
		},
		"firmware patch upsert": func(ctx context.Context) linkOutcome {
			created := repo.Firmware.Patches.Create(ctx, fw.Data.ID(), firmwarepatches.CreateOptions{Version: "4", DependencyVersion: "1", URL: "https://example.com/4"})
			require.NoError(t, created.Err)
			return outcome(repo.Firmware.Patches.Upsert(ctx, created.Data.ID(), firmwarepatches.CreatePatchOptions{FirmwareID: fw.Data.ID(), Version: "4", DependencyVersion: "1", File: file()}))
		},
		"configuration": func(ctx context.Context) linkOutcome {
			return outcome(repo.Configuration.Create(ctx, configuration.CreateOptions{Name: "c1", ConfigurationType: "x", File: file()}))
		},
		"configuration body": func(ctx context.Context) linkOutcome {
			return outcome(repo.Configuration.Create(ctx, configuration.CreateOptions{Body: map[string]any{"name": "c2"}, File: file()}))
		},
		"configuration upsert": func(ctx context.Context) linkOutcome {
			created := repo.Configuration.Create(ctx, configuration.CreateOptions{Name: "c3", ConfigurationType: "x", URL: "https://example.com/c"})
			require.NoError(t, created.Err)
			return outcome(repo.Configuration.Upsert(ctx, created.Data.ID(), configuration.UpsertOptions{CreateOptions: configuration.CreateOptions{Name: "c3", ConfigurationType: "x", File: core.UploadFileOptions{FilePath: path}}}))
		},
		"configuration upsert reader": func(ctx context.Context) linkOutcome {
			created := repo.Configuration.Create(ctx, configuration.CreateOptions{Name: "c4", ConfigurationType: "x", URL: "https://example.com/c"})
			require.NoError(t, created.Err)
			return outcome(repo.Configuration.Upsert(ctx, created.Data.ID(), configuration.UpsertOptions{CreateOptions: configuration.CreateOptions{Name: "c4", ConfigurationType: "x", File: file()}}))
		},
		"firmware": func(ctx context.Context) linkOutcome {
			return outcome(repo.Firmware.Items.Create(ctx, firmwareitems.CreateOptions{Name: "f1", File: file()}))
		},
		"firmware upsert": func(ctx context.Context) linkOutcome {
			return outcome(repo.Firmware.Items.Upsert(ctx, fw.Data.ID(), firmwareitems.UpsertOptions{CreateOptions: firmwareitems.CreateOptions{Name: "fw", File: core.UploadFileOptions{FilePath: path}}}))
		},
	}
}

var uploadCallNames = []string{
	"software version", "firmware version", "firmware patch",
	"software version upsert", "firmware version upsert", "firmware patch upsert",
	"configuration", "configuration body", "configuration upsert", "configuration upsert reader", "firmware", "firmware upsert",
}

// linkTransport records the requests which link an existing object as a child
// addition and, with refuse, answers them with 422.
type linkTransport struct {
	refuse bool
	links  []string // "<path> <body>"
}

func (l *linkTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/childAdditions") && req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(body)
		if err != nil {
			return nil, err
		}
		if bytes.Contains(data, []byte(`"managedObject"`)) {
			l.links = append(l.links, req.URL.Path+" "+string(data))
			if l.refuse {
				return &http.Response{
					StatusCode: http.StatusUnprocessableEntity,
					Status:     "422 Unprocessable Entity",
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":"inventory/Invalid Data","message":"link refused"}`)),
					Request:    req,
				}, nil
			}
		}
	}
	return http.DefaultTransport.RoundTrip(req)
}

func linkClient(t *testing.T, transport *linkTransport) *api.Client {
	t.Helper()
	_, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	client, err := api.NewClientFromEnvironment(api.ClientOptions{Transport: transport, Retry: &api.RetryOptions{Count: 1}})
	require.NoError(t, err)
	return client
}

func Test_Repository_UploadedBinaryIsLinked(t *testing.T) {
	ctx := context.Background()
	for _, name := range uploadCallNames {
		t.Run(name, func(t *testing.T) {
			transport := &linkTransport{}
			client := linkClient(t, transport)
			call := uploadCalls(t, client)[name]
			require.NotNil(t, call)
			transport.links = nil

			got := call(ctx)
			require.NoError(t, got.err)
			require.Len(t, transport.links, 1, "one link of the uploaded binary")
			assert.True(t, strings.HasPrefix(transport.links[0], "/inventory/managedObjects/"+got.id+"/childAdditions "), transport.links[0])
		})
	}
}

// The binary of a version goes with a delete of the version with ForceCascade.
func Test_Repository_DeleteWithForceCascadeRemovesTheBinary(t *testing.T) {
	ctx := context.Background()
	transport := &linkTransport{}
	client := linkClient(t, transport)
	sw := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"type": "c8y_Software", "name": "sw"}})
	require.NoError(t, sw.Err)
	version := client.Repository.Software.Versions.Create(ctx, sw.Data.ID(), softwareversions.CreateOptions{
		Version: "1", File: core.UploadFileOptions{Name: "f.deb", Reader: bytes.NewReader([]byte("content"))},
	})
	require.NoError(t, version.Err)
	binaryID := path.Base(version.Data.URL())
	require.NotEmpty(t, binaryID)
	require.Contains(t, binaryIDs(t, client), binaryID)

	deleted := client.Repository.Software.Versions.Delete(ctx, version.Data.ID(), softwareversions.DeleteOptions{ForceCascade: new(true)})
	require.NoError(t, deleted.Err)
	assert.NotContains(t, binaryIDs(t, client), binaryID, "the binary is gone")
}

// A failed link fails the call. The result keeps the item which was written.
func Test_Repository_FailedBinaryLinkIsAnError(t *testing.T) {
	for _, name := range uploadCallNames {
		t.Run(name, func(t *testing.T) {
			transport := &linkTransport{}
			client := linkClient(t, transport)
			call := uploadCalls(t, client)[name]
			transport.refuse = true

			got := call(context.Background())
			require.Error(t, got.err)
			assert.Contains(t, got.err.Error(), "link refused")
			assert.Equal(t, op.StatusFailed, got.status)
			assert.Equal(t, http.StatusUnprocessableEntity, got.httpStatus)
			assert.NotEmpty(t, got.id, "the result keeps the item")
		})
	}
}
