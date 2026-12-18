package api_test

import (
	"context"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of this file read the docs of the repository (README.md, the
// Markdown files, the doc comments of the packages) and check what
// openspec/changes/docs-before-v2 says they must state.

// repoFile reads a file of the repository by its path from the root.
func repoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(b)
}

// parsePackage parses the non-test files of the package in dir (a path from
// the root of the repository).
func parsePackage(t *testing.T, dir string) (*token.FileSet, []*ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	full := filepath.Join("..", "..", "..", filepath.FromSlash(dir))
	entries, err := os.ReadDir(full)
	require.NoError(t, err)
	var files []*ast.File
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(full, e.Name()), nil, parser.ParseComments)
		require.NoError(t, err)
		files = append(files, f)
	}
	require.NotEmpty(t, files, dir)
	return fset, files
}

// packageDoc returns the doc of the package in dir.
func packageDoc(t *testing.T, dir string) *doc.Package {
	t.Helper()
	fset, files := parsePackage(t, dir)
	d, err := doc.NewFromFiles(fset, files, dir, doc.AllDecls|doc.AllMethods)
	require.NoError(t, err)
	return d
}

// flat joins the lines of a doc comment, so a phrase which wraps is found.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// methodDoc returns the doc comment of the method of the type in the package.
func methodDoc(t *testing.T, dir, typeName, method string) string {
	t.Helper()
	for _, typ := range packageDoc(t, dir).Types {
		if typ.Name != typeName {
			continue
		}
		for _, m := range typ.Methods {
			if m.Name == method {
				return flat(m.Doc)
			}
		}
	}
	t.Fatalf("no method %s.%s in %s", typeName, method, dir)
	return ""
}

// fieldDoc returns the doc comment of the field of the struct type.
func fieldDoc(t *testing.T, dir, typeName, field string) string {
	t.Helper()
	_, files := parsePackage(t, dir)
	var found string
	var seen bool
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok || ts.Name.Name != typeName {
				return true
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				return true
			}
			for _, fl := range st.Fields.List {
				for _, name := range fl.Names {
					if name.Name == field {
						seen = true
						found = flat(fl.Doc.Text())
					}
				}
			}
			return false
		})
	}
	require.True(t, seen, "no field %s.%s in %s", typeName, field, dir)
	return found
}

func TestREADMEHasTheInstallSectionBeforeTheTag(t *testing.T) {
	readme := repoFile(t, "README.md")
	i := strings.Index(readme, "### Before v2.0.0")
	require.GreaterOrEqual(t, i, 0, "the section 'Before v2.0.0'")
	section := readme[i:]
	if j := strings.Index(section[3:], "\n## "); j >= 0 {
		section = section[:j+3]
	}
	for _, want := range []string{"@<commit>", "pseudo-version", "GOTOOLCHAIN", "1.27", "`@v2` does not work"} {
		assert.Contains(t, section, want)
	}
}

func TestREADMEDryRunSentence(t *testing.T) {
	readme := repoFile(t, "README.md")
	assert.NotContains(t, readme, "Skipped` result with no data", "a dry-run create returns a value")
	assert.Contains(t, readme, "core.DryRunID")
	assert.Contains(t, readme, "A `List` or `ListAll` sends nothing and yields nothing")
	assert.Contains(t, readme, "lookup and read of a `GetOrCreate`")
}

// A dry-run ListAll sends no request and yields nothing, as the README says.
func TestDryRunListAllSendsNothing(t *testing.T) {
	fs, err := fakeserver.NewServer("")
	require.NoError(t, err)
	defer fs.Server.Close()
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: fs.URL(),
		Auth:    authentication.Basic("t12345", "admin", "admin-pass"),
	})
	require.NoError(t, err)
	defer client.Close()
	fs.ResetRequests()

	count := 0
	for _, err := range client.DeviceGroups.ListAll(api.WithDryRun(context.Background(), true), devicegroups.ListOptions{}).Items() {
		require.NoError(t, err)
		count++
	}
	assert.Zero(t, count)
	assert.Empty(t, fs.Requests(), "a dry run lists nothing and sends nothing")
}

func TestRetryOptionsCountDoc(t *testing.T) {
	d := fieldDoc(t, "pkg/c8y/api", "RetryOptions", "Count")
	assert.Contains(t, d, "also 3")
	assert.Contains(t, d, "retries them like any other network error")
}

// The 12 GetOrCreate methods which set Meta["found"] say what the result is
// and what a dry run does.
func TestGetOrCreateGodoc(t *testing.T) {
	for _, c := range []struct{ dir, typ string }{
		{"pkg/c8y/api/inventory/managedobjects", "Service"},
		{"pkg/c8y/api/devices", "Service"},
		{"pkg/c8y/api/agents", "Service"},
		{"pkg/c8y/api/devicegroups", "Service"},
		{"pkg/c8y/api/deviceprofiles", "Service"},
		{"pkg/c8y/api/smartgroups", "Service"},
		{"pkg/c8y/api/repository/configuration", "Service"},
		{"pkg/c8y/api/repository/firmware/firmwareitems", "Service"},
		{"pkg/c8y/api/repository/firmware/firmwareversions", "Service"},
		{"pkg/c8y/api/repository/firmware/firmwarepatches", "Service"},
		{"pkg/c8y/api/repository/software/softwareitems", "Service"},
		{"pkg/c8y/api/repository/software/softwareversions", "Service"},
		{"pkg/c8y/internal/lookup", "Family"},
	} {
		t.Run(c.dir, func(t *testing.T) {
			d := methodDoc(t, c.dir, c.typ, "GetOrCreate")
			assert.Contains(t, d, "op.StatusCreated")
			assert.Contains(t, d, "op.StatusOK")
			assert.Contains(t, d, "core.DryRunID")
			assert.Contains(t, d, `Meta["found"]`)
			assert.Contains(t, d, "bool")
		})
	}
}

// The other four do not set Meta["found"]: their godoc says so and names the
// statuses as op.StatusCreated and op.StatusOK.
func TestGetOrCreateWithoutFoundGodoc(t *testing.T) {
	for _, c := range []struct{ dir, typ string }{
		{"pkg/c8y/api/dtm", "AssetService"},
		{"pkg/c8y/api/dtm", "SubAssetService"},
		{"pkg/c8y/api/dtm", "DefinitionService"},
		{"pkg/c8y/api/trustedcertificates/certificateauthority", "Service"},
	} {
		t.Run(c.typ, func(t *testing.T) {
			d := methodDoc(t, c.dir, c.typ, "GetOrCreate")
			assert.Contains(t, d, `does not set Meta["found"]`)
			if c.typ != "Service" { // the certificate authority returns the result of Get, never Created
				assert.Contains(t, d, "op.StatusCreated")
			}
			assert.Contains(t, d, "op.StatusOK")
			assert.Contains(t, d, "dry run")
		})
	}
}

func TestIdentityCreateGodoc(t *testing.T) {
	d := methodDoc(t, "pkg/c8y/api/identity", "Service", "Create")
	assert.Contains(t, d, "IgnoreConflict also accepts an external id which is bound to another managed")
	assert.Contains(t, d, "ManagedObjectID()")
}

func TestListSeriesOptionsGodoc(t *testing.T) {
	interval := fieldDoc(t, "pkg/c8y/api/measurements", "ListSeriesOptions", "AggregationInterval")
	assert.Contains(t, interval, `"1h"`)
	assert.Contains(t, interval, "1 to 999")
	assert.Contains(t, interval, "422")
	assert.Contains(t, interval, "wins over AggregationType")
	assert.Contains(t, interval, "start in UTC")
	// MINUTELY appears only as a refused value
	for _, line := range strings.Split(interval, "\n") {
		if strings.Contains(line, "MINUTELY") {
			assert.Contains(t, line, "included", "MINUTELY is named as a refused value: %q", line)
		}
	}
	assert.Contains(t, fieldDoc(t, "pkg/c8y/api/measurements", "ListSeriesOptions", "AggregationType"), "legacy")
	assert.Contains(t, fieldDoc(t, "pkg/c8y/api/measurements", "ListSeriesOptions", "AggregationFunction"), "min and max")
	list := methodDoc(t, "pkg/c8y/api/measurements", "Service", "ListSeries")
	assert.Contains(t, list, "keyed by time")
	assert.Contains(t, list, "GetValuesForSeriesByName")
	assert.Contains(t, list, "ToFlatRows")
}

func TestNotification2FieldDocs(t *testing.T) {
	for _, typ := range []struct{ name, payload string }{{"StreamData", "Data"}, {"Message", "Payload"}} {
		for _, f := range []string{"Identifier", "Description", "Action", typ.payload} {
			assert.NotEmpty(t, strings.TrimSpace(fieldDoc(t, "pkg/c8y/notification2", typ.name, f)), "%s.%s has a comment", typ.name, f)
		}
	}
	assert.Contains(t, fieldDoc(t, "pkg/c8y/notification2", "StreamData", "Identifier"), "AcknowledgeMessage")
	filter := fieldDoc(t, "pkg/c8y/api/notification2", "SubscriptionFilter", "TypeFilter")
	assert.Contains(t, filter, "reads its own writes")
	assert.Contains(t, filter, "or")
	pkgDoc := flat(packageDoc(t, "pkg/c8y/api/notification2").Doc)
	assert.Contains(t, pkgDoc, "TypeFilter")
	assert.Contains(t, pkgDoc, "read your own writes")
}

func TestObservabilityListsTheRecordsOfALostConnection(t *testing.T) {
	page := repoFile(t, "docs/OBSERVABILITY.md")
	i := strings.Index(page, "A lost connection is still logged at Info or above")
	require.GreaterOrEqual(t, i, 0)
	list := page[i:]
	if j := strings.Index(list, "\n\nA dry run logs"); j >= 0 {
		list = list[:j]
	}
	for _, want := range []string{"`ws ReadJSON`", "`Handling connection error. You need to reconnect`", "`Failed to send JSON message`", "`Retrying`"} {
		assert.Contains(t, list, want)
	}
	assert.Contains(t, page, "ErrSubscriptionRejected")
	assert.Contains(t, page, "signal.NotifyContext")
	assert.Contains(t, page, "context.WithoutCancel")
}

func TestExampleLinksAreAbsolute(t *testing.T) {
	readme := repoFile(t, "README.md")
	root := filepath.Join("..", "..", "..", "examples")
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	withModule := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), "go.mod")); err != nil {
			assert.NotContains(t, readme, "https://github.com/reubenmiller/go-c8y/tree/v2/examples/"+e.Name()+")", "%s is in the module download: a relative link works", e.Name())
			continue
		}
		withModule++
		assert.Contains(t, readme, "(https://github.com/reubenmiller/go-c8y/tree/v2/examples/"+e.Name()+")", e.Name())
		assert.NotContains(t, readme, "(./examples/"+e.Name()+")", "%s has its own go.mod", e.Name())
	}
	assert.Equal(t, 10, withModule, "update the README when an example gets or loses a go.mod")
	assert.Contains(t, readme, "not in the module download")
}

func TestNotification2MicroserviceREADME(t *testing.T) {
	page := repoFile(t, "examples/microservice/notification2-microservice/README.md")
	assert.NotContains(t, page, "helloworld")
	for _, line := range strings.Split(page, "\n") {
		assert.NotEqual(t, "c8y", strings.TrimSpace(line), "no line which is only c8y")
	}
	for _, want := range []string{"TypeFilter", "SERVER_PORT", "MICROSERVICE_LOCAL.md", "build.sh"} {
		assert.Contains(t, page, want)
	}
}

func TestGroupTreeDocs(t *testing.T) {
	for _, dir := range []string{"pkg/c8y/api/inventory/managedobjects/childassets", "pkg/c8y/api/devicegroups"} {
		d := flat(packageDoc(t, dir).Doc)
		for _, want := range []string{"c8y_IsDeviceGroup", "c8y_DeviceSubgroup", "c8y_IsDevice", "GROUP_TREES.md"} {
			assert.Contains(t, d, want, dir)
		}
		assert.Contains(t, d, "does not add c8y_IsDeviceGroup to an object of the type c8y_DeviceSubgroup", dir)
	}
	page := repoFile(t, "docs/GROUP_TREES.md")
	assert.Contains(t, page, "package main")
	assert.Contains(t, page, "bygroupid(")
}

// The tests below check the docs of round 11 (PR 11b), openspec/changes/versions-without-patches-and-docs.

// readmeSection returns the part of README.md from the heading to the next
// heading of the same level.
func readmeSection(t *testing.T, heading string) string {
	t.Helper()
	readme := repoFile(t, "README.md")
	i := strings.Index(readme, heading)
	require.GreaterOrEqual(t, i, 0, heading)
	section := readme[i+len(heading):]
	if j := strings.Index(section, "\n## "); j >= 0 {
		section = section[:j]
	}
	return section
}

func TestSeriesNameRuleGodoc(t *testing.T) {
	d := methodDoc(t, "pkg/c8y/jsonmodels", "MeasurementSeries", "GetValuesForSeriesByName")
	for _, want := range []string{"Series.Name", "fragment.series", "first", "GetSeries", "GetValuesForSeries"} {
		assert.Contains(t, d, want)
	}
	assert.Contains(t, methodDoc(t, "pkg/c8y/api/measurements", "Service", "ListSeries"), "GetValuesForSeriesByName takes the series name only")
}

func TestREADMEImportTableHasTheCoreAuthAndMicroservicePackages(t *testing.T) {
	readme := repoFile(t, "README.md")
	i := strings.Index(readme, "| Import path")
	require.GreaterOrEqual(t, i, 0)
	table := readme[i:]
	table = table[:strings.Index(table, "\n\n")]
	for _, want := range []string{"| `api/core` |", "| `api/authentication` |", "core.UploadFileOptions", "core.DryRunID", "authentication.Password"} {
		assert.Contains(t, table, want)
	}
	assert.Contains(t, readme, "github.com/reubenmiller/go-c8y/v2/pkg/microservice")
}

func TestLongRunningConsumerPointers(t *testing.T) {
	realtime := readmeSection(t, "## Realtime, Notification 2.0 and remote access")
	for _, want := range []string{"SubscribeNotifications", "C8Y_TENANT", "GetServiceUser", "PER_TENANT", "WatchSubscriptions"} {
		assert.Contains(t, realtime, want)
	}
	pkgDoc := flat(packageDoc(t, "pkg/c8y/api/notification2").Doc)
	for _, want := range []string{"SubscribeNotifications", "C8Y_TENANT", `GetServiceUser("")`} {
		assert.Contains(t, pkgDoc, want)
	}
}

func TestDeletedSubscriptionSentences(t *testing.T) {
	readme := repoFile(t, "README.md")
	sub := methodDoc(t, "pkg/microservice", "Microservice", "SubscribeNotifications")
	for name, text := range map[string]string{"README.md": readme, "SubscribeNotifications": sub} {
		assert.NotContains(t, text, "after the subscription was deleted", name)
		assert.NotContains(t, text, "because it was deleted", name)
		assert.Contains(t, text, "quiet", name)
	}
	assert.Contains(t, sub, "Deleted subscriptions and expired tokens")
}

func TestAlarmUpdatePayloadHasNoSourceName(t *testing.T) {
	for _, d := range []string{
		fieldDoc(t, "pkg/c8y/notification2", "Message", "Payload"),
		fieldDoc(t, "pkg/c8y/notification2", "StreamData", "Data"),
		flat(packageDoc(t, "pkg/c8y/api/notification2").Doc),
	} {
		assert.Contains(t, d, "alarm UPDATE has source.id and source.self but no source.name")
	}
}

func TestRepositoryWriteGodoc(t *testing.T) {
	for _, dir := range []string{
		"pkg/c8y/api/repository/firmware/firmwareversions",
		"pkg/c8y/api/repository/software/softwareversions",
		"pkg/c8y/api/repository/firmware/firmwarepatches",
	} {
		d := methodDoc(t, dir, "Service", "Upsert")
		assert.Regexp(t, `(?i)\bnew (binary|upload)|fresh upload|uploaded as a new binary`, d, dir)
		assert.Regexp(t, `bytes (are the same|did not change)|identical bytes`, d, dir)
		assert.Regexp(t, `(?i)(old|previous) binary|binary that the version pointed to`, d, dir)
		assert.Contains(t, d, "url", dir)
	}
	for _, dir := range []string{
		"pkg/c8y/api/repository/firmware/firmwareversions",
		"pkg/c8y/api/repository/software/softwareversions",
		"pkg/c8y/api/repository/firmware/firmwarepatches",
		"pkg/c8y/api/repository/firmware/firmwareitems",
		"pkg/c8y/api/repository/software/softwareitems",
	} {
		d := methodDoc(t, dir, "Service", "Delete")
		assert.Contains(t, d, "Binaries.Delete", dir)
		assert.Contains(t, d, "ForceCascade", dir)
		assert.Regexp(t, `leaves|keeps|does not delete|stay|not belong`, d, dir)
	}
}

func TestSmallDocsOfRound11(t *testing.T) {
	assert.Contains(t, packageDoc(t, "pkg/c8y/api/binaries").Doc, "Download(")
	next := methodDoc(t, "pkg/c8y/op", "Meta", "HasNextPage")
	for _, want := range []string{"last page", "fewer items than the page size", "true on the last page"} {
		assert.Contains(t, next, want)
	}
	assert.Contains(t, methodDoc(t, "pkg/c8y/api/realtime", "Client", "SetOnStateChange"), "replaces the function of the first")

	trees := repoFile(t, "docs/GROUP_TREES.md")
	section := trees[strings.Index(trees, "## Alarms and operations of a group tree"):]
	for _, want := range []string{"no group filter", "DeviceID", "WithSourceAssets", "Source"} {
		assert.Contains(t, section, want)
	}
	for _, dir := range []string{"pkg/c8y/api/alarms", "pkg/c8y/api/operations"} {
		assert.Contains(t, flat(packageDoc(t, dir).Doc), "Alarms and operations of a group tree", dir)
	}
}

func TestMissingIDGivesAnEmptyListGodoc(t *testing.T) {
	for _, m := range []struct{ dir, method string }{
		{"pkg/c8y/api/alarms", "List"}, {"pkg/c8y/api/alarms", "ListAll"},
		{"pkg/c8y/api/operations", "List"}, {"pkg/c8y/api/operations", "ListAll"},
	} {
		d := methodDoc(t, m.dir, "Service", m.method)
		assert.Contains(t, d, "does not exist gives an empty", m.dir+" "+m.method)
		assert.Contains(t, d, "not an error", m.dir+" "+m.method)
	}
}
