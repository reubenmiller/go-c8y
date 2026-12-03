package api

// The requests of the request methods of round 3, part a, of the change
// one-crud-shape (alarms, applications and its sub-services, DataHub, Data
// Preparation, devices and its sub-services, and the digital twin manager) are
// the same before and after the step: the same method, path, query, content
// type, accept header and body bytes. The identity of a resource (and the
// name and the key of a hosted application, the external ID of a device, ...)
// is a positional parameter, the body is a field of the options, and the other
// parameters are fields of the options.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/currentapplication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/versions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/datahub"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/datahub/jobs"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/dataprep"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/enrollment"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/dtm"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// round3aRequests runs one call and returns the requests, with the random
// parts of a multipart body (the boundary) replaced.
func round3aRequests(t *testing.T, call func(c *Client) error) []string {
	t.Helper()
	lines := restRequests(t, call)
	random := regexp.MustCompile(`[0-9a-f]{40,}`)
	for i := range lines {
		lines[i] = random.ReplaceAllString(lines[i], "X")
	}
	return lines
}

func round3aCases(t *testing.T) []restCase {
	t.Helper()
	ctx := context.Background()
	raw := json.RawMessage(`{"zeta":1,"name":"n","b":[2,1],"a":1.50}`)
	m := map[string]any{"name": "n", "x": 1}
	// relative paths, so the file names in the requests do not depend on the machine
	t.Chdir(t.TempDir())
	dir := "site"
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html></html>"), 0o600))
	zipFile := "app.zip"
	require.NoError(t, os.WriteFile(zipFile, []byte("PK-not-a-real-zip"), 0o600))
	csvFile := "devices.csv"
	require.NoError(t, os.WriteFile(csvFile, []byte("ID\tNAME\ndev1\tn\n"), 0o600))
	model := &dtm.Model{Assets: []dtm.ModelAsset{{ExternalID: "a1", Asset: map[string]any{"name": "n"}}}}
	_, _, _, _, _, _, _, _, _ = raw, m, dir, zipFile, csvFile, model, ctx, types.AlarmSeverity(""), pagination.PaginationOptions{}
	return []restCase{
		{"alarms.UpdateList", func(c *Client) error {
			return c.Alarms.UpdateList(ctx, alarms.UpdateListOptions{Status: []types.AlarmStatus{"ACTIVE"}, Source: "7", Body: m}).Err
		}},
		{"applications.DeleteBinary", func(c *Client) error {
			return c.Applications.DeleteBinary(ctx, "7", "b1", applications.DeleteBinaryOptions{}).Err
		}},
		{"applications.DeployHosted create", func(c *Client) error {
			return c.Applications.DeployHosted(ctx, "k1", "myapp", applications.DeployHostedOptions{Path: dir, SkipUpload: true}).Err
		}},
		{"applications.DeployHosted default key", func(c *Client) error {
			return c.Applications.DeployHosted(ctx, "", "myapp", applications.DeployHostedOptions{Path: dir, SkipUpload: true}).Err
		}},
		{"applications.DeployHosted upload", func(c *Client) error {
			return c.Applications.DeployHosted(ctx, "k1", "myapp", applications.DeployHostedOptions{Path: zipFile, SkipActivation: true}).Err
		}},
		{"applications.DownloadBinary", func(c *Client) error {
			return c.Applications.DownloadBinary(ctx, "7", "b1", applications.DownloadBinaryOptions{}).Err
		}},
		{"applications.ListBinaries", func(c *Client) error {
			return c.Applications.ListBinaries(ctx, "7", applications.ListBinariesOptions{}).Err
		}},
		{"applications.ListByName", func(c *Client) error {
			return c.Applications.ListByName(ctx, "cockpit", applications.ListByNameOptions{PaginationOptions: pagination.PaginationOptions{PageSize: 5}}).Err
		}},
		{"applications.ResetAuthType", func(c *Client) error {
			return c.Applications.ResetAuthType(ctx, "7", applications.ResetAuthTypeOptions{}).Err
		}},
		{"applications.Unsubscribe", func(c *Client) error {
			return c.Applications.Unsubscribe(ctx, "t2", "7", applications.UnsubscribeOptions{}).Err
		}},
		{"applications.Upload", func(c *Client) error {
			return c.Applications.Upload(ctx, "7", applications.UploadOptions{FilePath: zipFile, Name: "app.zip", ContentType: "application/zip"}).Err
		}},
		{"currentapplication.ListSubscriptions", func(c *Client) error {
			return c.Applications.Current.ListSubscriptions(ctx, currentapplication.ListSubscriptionsOptions{}).Err
		}},
		{"currentapplication.SetAuthType", func(c *Client) error {
			return c.Applications.Current.SetAuthType(ctx, "CERTIFICATES", currentapplication.SetAuthTypeOptions{}).Err
		}},
		{"versions.CreateFromFile", func(c *Client) error {
			return c.Applications.Versions.CreateFromFile(ctx, "7", zipFile, "1.0.0", versions.CreateFromFileOptions{Tags: []string{"latest", "stable"}}).Err
		}},
		{"versions.CreateFromFile no tags", func(c *Client) error {
			return c.Applications.Versions.CreateFromFile(ctx, "7", zipFile, "1.0.0", versions.CreateFromFileOptions{}).Err
		}},
		{"versions.DeleteByTag", func(c *Client) error {
			return c.Applications.Versions.DeleteByTag(ctx, "7", "latest", versions.DeleteByTagOptions{}).Err
		}},
		{"versions.DeleteByVersion", func(c *Client) error {
			return c.Applications.Versions.DeleteByVersion(ctx, "7", "1.0.0", versions.DeleteByVersionOptions{}).Err
		}},
		{"versions.ListByTag", func(c *Client) error {
			return c.Applications.Versions.ListByTag(ctx, "7", "latest", versions.ListByTagOptions{}).Err
		}},
		{"versions.ListByVersion", func(c *Client) error {
			return c.Applications.Versions.ListByVersion(ctx, "7", "1.0.0", versions.ListByVersionOptions{}).Err
		}},
		{"datahub.GetTenant", func(c *Client) error { return c.DataHub.GetTenant(ctx, datahub.GetTenantOptions{}).Err }},
		{"datahub.ListUsers", func(c *Client) error { return c.DataHub.ListUsers(ctx, datahub.ListUsersOptions{}).Err }},
		{"datahub.Query", func(c *Client) error { return c.DataHub.Query(ctx, "v1", datahub.QueryOptions{Body: raw}).Err }},
		{"datahub.Query no version", func(c *Client) error { return c.DataHub.Query(ctx, "", datahub.QueryOptions{Body: m}).Err }},
		{"datahub jobs.Cancel", func(c *Client) error { return c.DataHub.Jobs.Cancel(ctx, "7", jobs.CancelOptions{}).Err }},
		{"datahub jobs.GetResults", func(c *Client) error {
			return c.DataHub.Jobs.GetResults(ctx, "7", jobs.GetResultsOptions{Offset: 3}).Err
		}},
		{"dataprep rules.GetDraft", func(c *Client) error {
			return c.DataPreparation.Rules.GetDraft(ctx, "r1", dataprep.GetDraftOptions{}).Err
		}},
		{"dataprep tests.Run", func(c *Client) error {
			return c.DataPreparation.Tests.Run(ctx, dataprep.RunOptions{JSCode: "export function onMessage(){}", Config: map[string]any{"a": 1}, Tests: map[string]dataprep.TestCase{"t": {Inputs: []dataprep.TestInput{{Payload: "{}", PayloadFormat: "json", Topic: "t/1", ClientID: "c1", Time: "2024-01-01T00:00:00Z"}}}}}).Err
		}},
		{"devices.ListSupportedMeasurements", func(c *Client) error {
			return c.Devices.ListSupportedMeasurements(ctx, "7", devices.ListSupportedMeasurementsOptions{}).Err
		}},
		{"devices.ListSupportedSeries", func(c *Client) error {
			return c.Devices.ListSupportedSeries(ctx, "7", devices.ListSupportedSeriesOptions{}).Err
		}},
		{"registration.CreateBulk", func(c *Client) error {
			return c.Devices.Registration.CreateBulk(ctx, registration.CreateBulkOptions{FilePath: csvFile, Name: "devices.csv", ContentType: "text/csv"}).Err
		}},
		{"registration.CreateCredentials typed", func(c *Client) error {
			return c.Devices.Registration.CreateCredentials(ctx, "dev1", registration.CreateCredentialsOptions{SecurityToken: "s"}).Err
		}},
		{"registration.CreateCredentials id only", func(c *Client) error {
			return c.Devices.Registration.CreateCredentials(ctx, "dev1", registration.CreateCredentialsOptions{}).Err
		}},
		{"registration.CreateCredentials body", func(c *Client) error {
			return c.Devices.Registration.CreateCredentials(ctx, "dev1", registration.CreateCredentialsOptions{Body: raw}).Err
		}},
		{"registration.Register", func(c *Client) error {
			return c.Devices.Registration.Register(ctx, "c8y_Serial", "dev1", "Device 1", registration.RegisterOptions{Type: "t", AuthType: "CERTIFICATES", EnrollmentOTP: "otp", IsAgent: true}).Err
		}},
		{"registration.Register defaults", func(c *Client) error {
			return c.Devices.Registration.Register(ctx, "", "dev1", "", registration.RegisterOptions{}).Err
		}},
		{"dtm devices.Assign", func(c *Client) error {
			return c.DigitalTwin.Assets.Devices.Assign(ctx, "9", "42", dtm.AssignOptions{}).Err
		}},
		{"dtm devices.Unassign", func(c *Client) error {
			return c.DigitalTwin.Assets.Devices.Unassign(ctx, "9", "42", dtm.UnassignOptions{}).Err
		}},
		{"dtm subassets.Assign", func(c *Client) error {
			return c.DigitalTwin.Assets.SubAssets.Assign(ctx, "9", "10", dtm.AssignOptions{}).Err
		}},
		{"dtm subassets.Unassign", func(c *Client) error {
			return c.DigitalTwin.Assets.SubAssets.Unassign(ctx, "9", "10", dtm.UnassignOptions{}).Err
		}},
		{"dtm assets.GetByExternalID", func(c *Client) error {
			return c.DigitalTwin.Assets.GetByExternalID(ctx, "x1", dtm.GetByExternalIDOptions{WithParents: true, WithLatestValues: true}).Err
		}},
		{"dtm definitions.Compose", func(c *Client) error {
			return c.DigitalTwin.Definitions.Properties.Compose(ctx, dtm.ComposeOptions{Items: []dtm.ComposeItem{{Identifier: "p1", Context: "asset"}, {Identifier: "p2"}}}).Err
		}},
		{"dtm linkedseries.DeleteSource", func(c *Client) error {
			return c.DigitalTwin.Assets.LinkedSeries.DeleteSource(ctx, "9", "frag", "ser", dtm.DeleteSourceOptions{}).Err
		}},
		{"dtm linkedseries.GetSource", func(c *Client) error {
			return c.DigitalTwin.Assets.LinkedSeries.GetSource(ctx, "9", "frag", "ser", dtm.GetSourceOptions{}).Err
		}},
		{"dtm linkedseries.Set", func(c *Client) error {
			return c.DigitalTwin.Assets.LinkedSeries.Set(ctx, "9", dtm.SetOptions{Series: []dtm.LinkedSeries{{Fragment: "frag", Series: "ser", Label: "L"}}, WriteOptions: dtm.WriteOptions{FetchTypeFromSource: true}}).Err
		}},
		{"dtm linkedseries.SetLabel", func(c *Client) error {
			return c.DigitalTwin.Assets.LinkedSeries.SetLabel(ctx, "9", "frag", "ser", "New label", dtm.SetLabelOptions{}).Err
		}},
		{"dtm linkedseries.SetSource", func(c *Client) error {
			return c.DigitalTwin.Assets.LinkedSeries.SetSource(ctx, "9", "frag", "ser", dtm.SetSourceOptions{Source: dtm.SeriesSource{ID: "42", Fragment: "f", Series: "s", Type: "t"}, WriteOptions: dtm.WriteOptions{FetchTypeFromSource: true}}).Err
		}},
		{"dtm.Apply", func(c *Client) error {
			return c.DigitalTwin.Apply(ctx, dtm.ApplyOptions{Body: model, ManagedBy: "mm", WriteOptions: dtm.WriteOptions{FetchTypeFromSource: true}}).Err
		}},
		{"dtm.Plan", func(c *Client) error {
			return c.DigitalTwin.Plan(ctx, dtm.PlanOptions{Body: model, ManagedBy: "mm"}).Err
		}},
	}
}

var _ = []any{applications.DeleteOptions{}, currentapplication.Service{}, versions.Service{}, datahub.Service{}, jobs.Service{}, dataprep.Service{}, devices.Service{}, registration.Service{}, alarms.Service{}}

// TestRound3a_RequestsUnchanged compares the requests of every changed call
// with the ones recorded from the API before the step (round3aGolden).
func TestRound3a_RequestsUnchanged(t *testing.T) {
	cases := round3aCases(t)
	got := map[string][]string{}
	for _, tc := range cases {
		got[tc.name] = round3aRequests(t, tc.call)
	}
	if path := os.Getenv("ROUND3A_GOLDEN_DUMP"); path != "" {
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		b.WriteString("package api\n\n// round3aGolden are the requests of round3aCases recorded before round 3, part a, of the change one-crud-shape.\nvar round3aGolden = map[string][]string{\n")
		for _, n := range names {
			fmt.Fprintf(&b, "\t%q: {\n", n)
			for _, l := range got[n] {
				fmt.Fprintf(&b, "\t\t%q,\n", l)
			}
			b.WriteString("\t},\n")
		}
		b.WriteString("}\n")
		require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o600))
		return
	}
	for _, tc := range cases {
		want, ok := round3aGolden[tc.name]
		if assert.True(t, ok, "no golden for %s", tc.name) {
			assert.Equal(t, want, got[tc.name], tc.name)
		}
	}
	assert.Len(t, round3aGolden, len(cases))
}

// TestRound3a_EnrollIdentity checks that the external ID of Enroll, a
// parameter of the call, is the user of the enrollment request and the
// identity of the registration request.
func TestRound3a_EnrollIdentity(t *testing.T) {
	type request struct{ method, path, user, body string }
	var mu sync.Mutex
	var seen []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		user, _, _ := r.BasicAuth()
		mu.Lock()
		seen = append(seen, request{r.Method, r.URL.Path, user, string(b)})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"7"}`))
	}))
	defer srv.Close()
	c := mustNewClient(ClientOptions{BaseURL: srv.URL, SkipTenantLookup: true})

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	csr, err := c.Devices.Enrollment.CreateCertificateSigningRequest("dev1", key)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = c.Devices.Enroll(ctx, "dev1", devices.EnrollOptions{CSR: csr, OneTimePassword: "otp", Interval: time.Millisecond, Timeout: 20 * time.Millisecond})
	_ = c.Devices.Enrollment.Enroll(ctx, "dev2", enrollment.EnrollOptions{CSR: csr, OneTimePassword: "otp2"})

	mu.Lock()
	defer mu.Unlock()
	var enrolled []request
	for _, r := range seen {
		if r.path == "/.well-known/est/simpleenroll" {
			enrolled = append(enrolled, r)
		}
	}
	require.NotEmpty(t, enrolled)
	assert.Equal(t, "dev1", enrolled[0].user)
	assert.Equal(t, base64.StdEncoding.EncodeToString(csr.Raw), enrolled[0].body)
	assert.Equal(t, "dev2", enrolled[len(enrolled)-1].user)

	// without an external ID there is no request
	seen = nil
	res := c.Devices.Enroll(ctx, "", devices.EnrollOptions{CSR: csr})
	assert.Error(t, res.Err)
	assert.Empty(t, seen)
}
