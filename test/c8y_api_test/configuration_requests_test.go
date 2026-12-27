package api_test

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testclient"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	repo "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordedRequest is a request the server saw, in a form which two runs can be
// compared by.
type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Accept string
	Type   string
	Body   string
}

var multipartBoundary = regexp.MustCompile(`--[0-9a-f]{20,}`)

// configurationServer answers the requests of the configuration commands and
// records every request.
func configurationServer(t *testing.T) (*httptest.Server, func() []recordedRequest, func(*http.Request)) {
	t.Helper()
	var mu sync.Mutex
	var seen []recordedRequest
	// dryRun records a request which a dry run rendered instead of sending. The
	// address of the server changes, so it is recorded as http://HOST
	dryRun := func(r *http.Request) {
		var raw []byte
		if r.GetBody != nil {
			if rc, err := r.GetBody(); err == nil {
				raw, _ = io.ReadAll(rc)
			}
		} else if r.Body != nil {
			raw, _ = io.ReadAll(r.Body)
		}
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		query := r.URL.Query()
		keys := make([]string, 0, len(query))
		for k := range query {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			for _, v := range query[k] {
				parts = append(parts, k+"="+v)
			}
		}
		mu.Lock()
		seen = append(seen, recordedRequest{
			Method: "DRY " + r.Method,
			Path:   r.URL.Path,
			Query:  strings.Join(parts, "&"),
			Accept: r.Header.Get("Accept"),
			Type:   mediaType,
			Body:   strings.ReplaceAll(multipartBoundary.ReplaceAllString(string(raw), "--BOUNDARY"), "http://"+r.URL.Host+"/", "http://HOST/"),
		})
		mu.Unlock()
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		query, _ := url.ParseQuery(r.URL.RawQuery)
		keys := make([]string, 0, len(query))
		for k := range query {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			for _, v := range query[k] {
				parts = append(parts, k+"="+v)
			}
		}
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mu.Lock()
		seen = append(seen, recordedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  strings.Join(parts, "&"),
			Accept: r.Header.Get("Accept"),
			Type:   mediaType,
			Body:   multipartBoundary.ReplaceAllString(string(raw), "--BOUNDARY"),
		})
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/inventory/managedObjects":
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"101","name":"cfg"}],"statistics":{"currentPage":1,"pageSize":5}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/inventory/binaries":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"103","self":"http://example.invalid/inventory/binaries/103"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/childAdditions"):
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"102","name":"cfg","type":"c8y_ConfigurationDump"}`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write([]byte(`{"id":"101","name":"cfg","type":"c8y_ConfigurationDump"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []recordedRequest {
		mu.Lock()
		defer mu.Unlock()
		out := append([]recordedRequest(nil), seen...)
		seen = nil
		return out
	}, dryRun
}

// configurationCall is one call of the configuration commands of the CLI.
type configurationCall struct {
	name string
	run  func(ctx context.Context, c *api.Client, file string) error
}

func configurationCalls() []configurationCall {
	boolPtr := func(v bool) *bool { return &v }
	getOpts := managedobjects.GetOptions{WithChildren: true, WithGroups: true, SkipChildrenNames: true}
	body := json.RawMessage(`{"name":"my config","type":"c8y_ConfigurationDump","c8y_Global":{},"configurationType":"agent"}`)

	return []configurationCall{
		{
			name: "list default",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				for _, err := range c.Repository.Configuration.ListAll(ctx, repo.ListOptions{OrderBy: "name"}).Items() {
					if err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			name: "list with filters, detail flags and paging",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				opt := repo.ListOptions{
					Query: "(has(c8y_Foo))", ConfigurationType: "agent", Name: "my config", DeviceType: "c8y_Linux",
					Description: "some text", OrderBy: "creationTime.date desc",
				}
				opt.GetOptions = getOpts
				opt.PaginationOptions = pagination.PaginationOptions{PageSize: 5, CurrentPage: 2, WithTotalElements: true, WithTotalPages: true}
				for _, err := range c.Repository.Configuration.ListAll(ctx, opt).Items() {
					if err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			name: "list with the id keyset strategy",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				opt := repo.ListOptions{ConfigurationType: "agent", Name: "my config", DeviceType: "c8y_Linux", Description: "some text"}
				opt.PaginationOptions = pagination.PaginationOptions{PageSize: 5, Strategy: pagination.StrategyIDKeyset}
				for _, err := range c.Repository.Configuration.ListAll(ctx, opt).Items() {
					if err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			// configuration list --orderBy "" (no order: walked by _id)
			name: "list unordered",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				for _, err := range c.Repository.Configuration.ListAll(ctx, repo.ListOptions{Unordered: true}).Items() {
					if err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			// configuration list --orderBy "" --paginationStrategy offset
			name: "list unordered by offset",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				opt := repo.ListOptions{Unordered: true}
				opt.Strategy = pagination.StrategyOffset
				for _, err := range c.Repository.Configuration.ListAll(ctx, opt).Items() {
					if err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			name: "get by id with detail flags",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Get(ctx, "12345", getOpts).Err
			},
		},
		{
			name: "get by name (also the lookup of the send command)",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Get(ctx, "name:my config", repo.GetOptions{}).Err
			},
		},
		{
			name: "create from a body",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Create(ctx, repo.CreateOptions{Body: body}).Err
			},
		},
		{
			name: "create from a map body",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Create(ctx, repo.CreateOptions{Body: map[string]any{"name": "my config"}}).Err
			},
		},
		{
			name: "create with a file",
			run: func(ctx context.Context, c *api.Client, file string) error {
				return c.Repository.Configuration.Create(ctx, repo.CreateOptions{Body: body, File: repo.UploadFileOptions{FilePath: file}}).Err
			},
		},
		{
			name: "update by id",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Update(ctx, "12345", repo.UpdateOptions{Body: body}).Err
			},
		},
		{
			name: "update by name",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Update(ctx, "name:my config", repo.UpdateOptions{Body: body}).Err
			},
		},
		{
			name: "update with a file",
			run: func(ctx context.Context, c *api.Client, file string) error {
				return c.Repository.Configuration.Update(ctx, "12345", repo.UpdateOptions{Body: body, File: repo.UploadFileOptions{FilePath: file}}).Err
			},
		},
		{
			name: "update by name with a file",
			run: func(ctx context.Context, c *api.Client, file string) error {
				return c.Repository.Configuration.Update(ctx, "name:my config", repo.UpdateOptions{Body: body, File: repo.UploadFileOptions{FilePath: file}}).Err
			},
		},
		{
			name: "delete by id with forceCascade true",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Delete(ctx, "12345", repo.DeleteOptions{ForceCascade: boolPtr(true)}).Err
			},
		},
		{
			name: "delete by name with forceCascade false",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Delete(ctx, "name:my config", repo.DeleteOptions{ForceCascade: boolPtr(false)}).Err
			},
		},
		{
			name: "get by query",
			run: func(ctx context.Context, c *api.Client, _ string) error {
				return c.Repository.Configuration.Get(ctx, "query:name eq 'x'", repo.GetOptions{}).Err
			},
		},
	}
}

// TestRepositoryConfigurationRequests checks the requests of the calls which
// the configuration commands of the CLI make, with and without dry run, against
// testdata/configuration_requests.json. The file holds the requests of the
// service Client.Configuration, which Client.Repository.Configuration replaced:
// the test compared both services request by request before that service was
// deleted, and it keeps the replacement from drifting.
func TestRepositoryConfigurationRequests(t *testing.T) {
	var golden map[string][]recordedRequest
	raw, err := os.ReadFile(filepath.Join("testdata", "configuration_requests.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &golden))
	assert.Len(t, golden, 2*len(configurationCalls()), "one entry per call, with and without dry run")

	file := filepath.Join(t.TempDir(), "config.ini")
	require.NoError(t, os.WriteFile(file, []byte("[main]\nkey=value\n"), 0o644))
	srv, requests, dryRun := configurationServer(t)
	client := testclient.Must(api.ClientOptions{BaseURL: srv.URL})

	for _, call := range configurationCalls() {
		for _, dry := range []bool{false, true} {
			name := call.name
			if dry {
				name += " (dry run)"
			}
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				if dry {
					ctx = api.WithDryRunHandler(api.WithDryRun(ctx, true), dryRun)
				}
				requests()
				require.NoError(t, call.run(ctx, client, file))
				want, ok := golden[name]
				require.True(t, ok, "no recorded requests for %q", name)
				assert.Equal(t, want, requests())
			})
		}
	}
}
