package repoitem_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

type upsertServer struct {
	// found is the item of the lookups, empty for none
	found string
	// two lists a second match
	two bool
	// race makes another client bind the external id between the lookup and
	// the create
	race, taken bool
	// refuse fails each create
	refuse bool
	sent   []string
}

func (s *upsertServer) client(t *testing.T) *api.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			body, _ := io.ReadAll(r.Body)
			line := r.Method + " " + r.URL.Path
			if r.URL.Path != "/inventory/binaries" && len(body) > 0 {
				line += " " + strings.TrimSpace(string(body))
			}
			s.sent = append(s.sent, line)
			switch {
			case r.Method == http.MethodDelete:
				w.WriteHeader(http.StatusNoContent)
			case r.URL.Path == "/inventory/binaries":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":"77","self":"https://x/inventory/binaries/77"}`))
			case r.Method == http.MethodPost && r.URL.Path == "/inventory/managedObjects" && s.refuse:
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"error":"refused"}`))
			case r.Method == http.MethodPost && r.URL.Path == "/inventory/managedObjects" && s.race:
				s.taken = true
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":"conflict"}`))
			default:
				if r.Method == http.MethodPost {
					w.WriteHeader(http.StatusCreated)
				}
				_, _ = w.Write([]byte(`{"id":"1"}`))
			}
			return
		}
		missing := s.found == "" || (s.race && !s.taken)
		switch {
		case r.URL.Path == "/inventory/managedObjects":
			items := s.found
			if s.two {
				items += `,{"id":"2"}`
			}
			_, _ = w.Write([]byte(`{"managedObjects":[` + items + `]}`))
		case missing:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		case strings.HasPrefix(r.URL.Path, "/identity/"):
			_, _ = w.Write([]byte(`{"externalId":"y","type":"t","managedObject":{"id":"1"}}`))
		default:
			_, _ = w.Write([]byte(s.found))
		}
	}))
	t.Cleanup(server.Close)
	client, err := api.NewClient(api.ClientOptions{BaseURL: server.URL})
	require.NoError(t, err)
	return client
}

type outcome struct {
	status op.Status
	found  any
	err    error
}

func of[T any](r op.Result[T]) outcome { return outcome{r.Status, r.Meta["found"], r.Err} }

const (
	software = `{"id":"1","name":"x","type":"c8y_Software","softwareType":"apt","c8y_Filter":{"type":"a","os":"b"}}`
	firmware = `{"id":"1","name":"x","type":"c8y_Firmware","description":"d","c8y_Filter":{"type":"a"}}`
	config   = `{"id":"1","name":"x","type":"c8y_ConfigurationDump","configurationType":"agent","url":"https://x/old"}`
)

func TestItemUpsert(t *testing.T) {
	type body = map[string]any
	softwareUpsert := func(ref string, opt softwareitems.UpsertOptions) func(context.Context, *api.Client) outcome {
		return func(ctx context.Context, c *api.Client) outcome {
			return of(c.Repository.Software.Items.Upsert(ctx, ref, opt))
		}
	}
	withBody := func(b body) softwareitems.UpsertOptions {
		return softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: b}}
	}
	annotated := func(b body) softwareitems.UpsertOptions {
		opt := withBody(b)
		opt.Annotations = []model.Fragment{model.Frag("sync", 1)}
		return opt
	}
	global := []model.Fragment{model.Frag("c8y_Global", body{})}
	firmwareUpsert := func(ref string, opt firmwareitems.UpsertOptions) func(context.Context, *api.Client) outcome {
		return func(ctx context.Context, c *api.Client) outcome {
			return of(c.Repository.Firmware.Items.Upsert(ctx, ref, opt))
		}
	}
	// a reader can be read once, so each upsert gets its own
	configUpsert := func(ref string, keep, file bool) func(context.Context, *api.Client) outcome {
		return func(ctx context.Context, c *api.Client) outcome {
			opt := configuration.UpsertOptions{KeepExisting: keep, CreateOptions: configuration.CreateOptions{Body: body{"name": "x"}}}
			if file {
				opt.File = core.UploadFileOptions{Name: "f", Reader: strings.NewReader("a=1")}
			}
			return of(c.Repository.Configuration.Upsert(ctx, ref, opt))
		}
	}
	const (
		upload  = "POST /inventory/binaries"
		link    = `POST /inventory/managedObjects/1/childAdditions {"managedObject":{"id":"77"}}`
		url     = `"url":"https://x/inventory/binaries/77"`
		ext     = `"externalIds":[{"type":"t","externalId":"y"}]`
		newConf = `{"c8y_Global":{},"name":"x","type":"c8y_ConfigurationDump",` + url + `}`
	)

	for _, tt := range []struct {
		name    string
		server  upsertServer
		upsert  func(context.Context, *api.Client) outcome
		sent    []string
		status  op.Status
		wantErr string
	}{
		{name: "new software", upsert: softwareUpsert(softwareitems.ByName("x", "apt"), withBody(nil)),
			sent: []string{`POST /inventory/managedObjects {"name":"x","softwareType":"apt","type":"c8y_Software"}`}, status: op.StatusCreated},
		{name: "new software with create fragments", upsert: softwareUpsert("name:x", softwareitems.UpsertOptions{CreateFragments: global}),
			sent: []string{`POST /inventory/managedObjects {"c8y_Global":{},"name":"x","type":"c8y_Software"}`}, status: op.StatusCreated},
		{name: "same software", server: upsertServer{found: software}, upsert: softwareUpsert("name:x", softwareitems.UpsertOptions{CreateFragments: global}), status: op.StatusSkipped},
		{name: "a fragment with a key less", server: upsertServer{found: software}, upsert: softwareUpsert("name:x", withBody(body{"c8y_Filter": body{"type": "a"}})),
			sent: []string{`PUT /inventory/managedObjects/1 {"c8y_Filter":{"type":"a"}}`}, status: op.StatusUpdated},
		{name: "annotations are no change", server: upsertServer{found: software}, upsert: softwareUpsert("name:x", annotated(body{"softwareType": "apt"})), status: op.StatusSkipped},
		{name: "annotations go with a change", server: upsertServer{found: software}, upsert: softwareUpsert("name:x", annotated(body{"description": "d"})),
			sent: []string{`PUT /inventory/managedObjects/1 {"description":"d","sync":1}`}, status: op.StatusUpdated},
		{name: "keep existing", server: upsertServer{found: software}, upsert: softwareUpsert("name:x", softwareitems.UpsertOptions{KeepExisting: true, CreateOptions: softwareitems.CreateOptions{Body: body{"description": "d"}}}), status: op.StatusSkipped},
		{name: "by id", server: upsertServer{found: software}, upsert: softwareUpsert("1", withBody(body{"description": "d"})),
			sent: []string{`PUT /inventory/managedObjects/1 {"description":"d"}`}, status: op.StatusUpdated},
		{name: "by query", server: upsertServer{found: software}, upsert: softwareUpsert("query:x", withBody(body{"description": "d"})),
			sent: []string{`PUT /inventory/managedObjects/1 {"description":"d"}`}, status: op.StatusUpdated},
		{name: "unknown id", upsert: softwareUpsert("9", withBody(body{"name": "x"})), wantErr: "404"},
		{name: "query without a match", upsert: softwareUpsert("query:x", withBody(body{"name": "x"})), wantErr: "not found"},
		{name: "two matches", server: upsertServer{found: software, two: true}, upsert: softwareUpsert("name:x", withBody(nil)), wantErr: "ambiguous"},
		{name: "another name", upsert: softwareUpsert("name:x", withBody(body{"name": "y"})), wantErr: "another name"},
		{name: "another software type", upsert: softwareUpsert(softwareitems.ByName("x", "apt"), withBody(body{"softwareType": "rpm"})), wantErr: "another softwareType"},
		{name: "another type", upsert: softwareUpsert("name:x", withBody(body{"type": "t"})), wantErr: `has the type "c8y_Software"`},
		{name: "wildcard", upsert: softwareUpsert("name:x*", withBody(nil)), wantErr: "wildcard"},
		{name: "empty name", upsert: softwareUpsert("name:", withBody(nil)), wantErr: "upsert"},
		{name: "new by external id", upsert: softwareUpsert("ext:t:y", withBody(body{"name": "x"})),
			sent: []string{`POST /inventory/managedObjects {` + ext + `,"name":"x","type":"c8y_Software"}`}, status: op.StatusCreated},
		{name: "new by external id without a name", upsert: softwareUpsert("ext:t:y", withBody(nil)), wantErr: "needs a name"},
		{name: "by external id", server: upsertServer{found: software}, upsert: softwareUpsert("ext:t:y", withBody(body{"name": "z"})),
			sent: []string{`PUT /inventory/managedObjects/1 {"name":"z"}`}, status: op.StatusUpdated},
		{name: "external id of another kind", server: upsertServer{found: firmware}, upsert: softwareUpsert("ext:t:y", withBody(body{"name": "z"})), wantErr: "software item"},

		{name: "new firmware", upsert: firmwareUpsert("name:x", firmwareitems.UpsertOptions{CreateOptions: firmwareitems.CreateOptions{DeviceType: "a"}}),
			sent: []string{`POST /inventory/managedObjects {"c8y_Filter":{"type":"a"},"c8y_Global":{},"name":"x","type":"c8y_Firmware"}`}, status: op.StatusCreated},
		{name: "same firmware", server: upsertServer{found: firmware}, upsert: firmwareUpsert("name:x", firmwareitems.UpsertOptions{CreateOptions: firmwareitems.CreateOptions{Name: "x", Description: "d", DeviceType: "a"}}), status: op.StatusSkipped},
		{name: "changed firmware", server: upsertServer{found: firmware}, upsert: firmwareUpsert("name:x", firmwareitems.UpsertOptions{CreateOptions: firmwareitems.CreateOptions{Description: "e"}}),
			sent: []string{`PUT /inventory/managedObjects/1 {"description":"e"}`}, status: op.StatusUpdated},

		{name: "new configuration", upsert: configUpsert(configuration.ByName("x", "agent"), false, false),
			sent: []string{`POST /inventory/managedObjects {"c8y_Global":{},"configurationType":"agent","name":"x","type":"c8y_ConfigurationDump"}`}, status: op.StatusCreated},
		{name: "new configuration with a file", upsert: configUpsert("name:x", false, true),
			sent: []string{upload, "POST /inventory/managedObjects " + newConf, link}, status: op.StatusCreated},
		{name: "a file is uploaded again", server: upsertServer{found: config}, upsert: configUpsert("name:x", false, true),
			sent: []string{upload, link, `PUT /inventory/managedObjects/1 {"name":"x",` + url + `}`}, status: op.StatusUpdated},
		{name: "keep existing with a file", server: upsertServer{found: config}, upsert: configUpsert("name:x", true, true), status: op.StatusSkipped},
		{name: "new by external id with a file", upsert: configUpsert("ext:t:y", false, true),
			sent: []string{upload, `POST /inventory/managedObjects {"c8y_Global":{},` + ext + `,"name":"x","type":"c8y_ConfigurationDump",` + url + `}`, link}, status: op.StatusCreated},
		{name: "by external id with a file", server: upsertServer{found: config}, upsert: configUpsert("ext:t:y", false, true),
			sent: []string{upload, link, `PUT /inventory/managedObjects/1 {"name":"x",` + url + `}`}, status: op.StatusUpdated},
		{name: "another client was first", server: upsertServer{found: config, race: true}, upsert: configUpsert("ext:t:y", false, true),
			sent: []string{upload, `POST /inventory/managedObjects {"c8y_Global":{},` + ext + `,"name":"x","type":"c8y_ConfigurationDump",` + url + `}`, link, `PUT /inventory/managedObjects/1 {"name":"x",` + url + `}`}, status: op.StatusUpdated},
		{name: "another client was first, keep existing", server: upsertServer{found: config, race: true}, upsert: configUpsert("ext:t:y", true, true),
			sent: []string{upload, `POST /inventory/managedObjects {"c8y_Global":{},` + ext + `,"name":"x","type":"c8y_ConfigurationDump",` + url + `}`, "DELETE /inventory/binaries/77"}, status: op.StatusSkipped},
		{name: "a refused create drops the binary", server: upsertServer{refuse: true}, upsert: configUpsert("ext:t:y", false, true),
			sent: []string{upload, `POST /inventory/managedObjects {"c8y_Global":{},` + ext + `,"name":"x","type":"c8y_ConfigurationDump",` + url + `}`, "DELETE /inventory/binaries/77"}, wantErr: "refused"},
		{name: "no upload for another kind", server: upsertServer{found: software}, upsert: configUpsert("ext:t:y", false, true), wantErr: "configuration item"},
		{name: "no upload for an unknown id", upsert: configUpsert("9", false, true), wantErr: "404"},
		{name: "no upload for two matches", server: upsertServer{found: config, two: true}, upsert: configUpsert("name:x", false, true), wantErr: "ambiguous"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := tt.server
			res := tt.upsert(t.Context(), server.client(t))
			assert.Equal(t, tt.sent, server.sent)
			if tt.wantErr != "" {
				require.ErrorContains(t, res.err, tt.wantErr)
				assert.True(t, strings.HasPrefix(res.err.Error(), "upsert "), res.err.Error())
				return
			}
			require.NoError(t, res.err)
			assert.Equal(t, tt.status, res.status)
			assert.Equal(t, tt.status != op.StatusCreated, res.found)
		})
	}
}
