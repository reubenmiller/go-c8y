package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	notification2api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/devicestatistics"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/plugins"
)

// The method name rules of TestAPISurfaceRules (docs/API_DESIGN.md, R7;
// openspec/changes/names-types-and-surface, design D1, D2, D5 and D3):
//
//   - a write on many items is <Verb>Many, and no method ends in List other than
//     List itself;
//   - a method named List... (not ListAll...) reads a collection, so a single
//     lookup is Get or GetBy<Noun>;
//   - the options parameter of a service method is named opt;
//   - a getter of a jsonmodels type for a status, a severity or a type returns
//     the typed enum of package types.

// serviceMethodNameViolations returns what an exported method of a service
// breaks of the name rules.
func serviceMethodNameViolations(fd *ast.FuncDecl) []string {
	var msgs []string
	name := fd.Name.Name
	if strings.HasSuffix(name, "List") && name != "List" {
		msgs = append(msgs, "a write on many items is <Verb>Many (<Verb>Bulk is for the platform's bulk endpoints), and no method ends in List other than List itself (rule R7)")
	}
	if strings.HasPrefix(name, "List") && !strings.HasPrefix(name, "ListAll") && !readsCollection(fd) {
		msgs = append(msgs, "a method named List... reads a collection (httpcore.ExecuteCollection, or a call of another List method): a method which returns one item is Get or GetBy<Noun> (rule R7)")
	}
	if fd.Type.Params != nil {
		for _, p := range fd.Type.Params.List {
			if _, variadic := p.Type.(*ast.Ellipsis); variadic {
				continue
			}
			typ := strings.TrimPrefix(exprString(p.Type), "*")
			typ = typ[strings.LastIndex(typ, ".")+1:]
			if !strings.HasSuffix(typ, "Options") {
				continue
			}
			for _, n := range p.Names {
				if n.Name != "opt" && n.Name != "_" {
					msgs = append(msgs, "the options parameter "+n.Name+" is named opt (rule R5)")
				}
			}
		}
	}
	return msgs
}

// readsCollection reports whether the body of a List method reads a collection:
// it calls httpcore.ExecuteCollection, or another method whose name starts with
// List or list and is not a request builder (the name of a builder ends in B).
func readsCollection(fd *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := exprString(call.Fun)
		callee = callee[strings.LastIndex(callee, ".")+1:]
		if i := strings.Index(callee, "["); i >= 0 {
			callee = callee[:i]
		}
		switch {
		case strings.HasPrefix(callee, "ExecuteCollection"):
			found = true
		case (strings.HasPrefix(callee, "List") || strings.HasPrefix(callee, "list")) && !strings.HasSuffix(callee, "B"):
			found = true
		}
		return !found
	})
	return found
}

// typedGetterViolations reads the types of package jsonmodels in dir and
// returns the getters named Status, Severity, Type or GeneralStatus which do
// not return a named type of package types. The key is jsonmodels.<Type>.<Method>.
func typedGetterViolations(t *testing.T, dir string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != dir {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 || !ast.IsExported(fd.Name.Name) {
				continue
			}
			switch fd.Name.Name {
			case "Status", "Severity", "Type", "GeneralStatus":
			default:
				continue
			}
			recv := receiverName(fd.Recv.List[0].Type)
			if !ast.IsExported(recv) || fd.Type.Params.NumFields() != 0 || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 {
				continue
			}
			if res := exprString(fd.Type.Results.List[0].Type); !strings.HasPrefix(res, "types.") {
				key := "jsonmodels." + recv + "." + fd.Name.Name
				out[key] = append(out[key], "the getter returns "+res+": return the typed enum of package types, or list the getter in typedGetterExceptions with a reason")
			}
		}
		return nil
	})
	require.NoError(t, err)
	return out
}

// typedGetterExceptions lists the getters of jsonmodels types which return
// string although their name is Status, Severity or Type: the property is
// free-form, or the platform lists no values for it. An entry which matches
// nothing fails the test.
var typedGetterExceptions = map[string]string{
	"jsonmodels.Alarm.Type":                         "permanent: the type of an alarm is chosen by the device (free-form)",
	"jsonmodels.AuditRecord.Type":                   "permanent: the type of an audit record is a free-form category of the platform component which wrote it",
	"jsonmodels.Binary.Type":                        "permanent: the type of the managed object of a binary, free-form",
	"jsonmodels.BulkNewDeviceRequestDetails.Status": "permanent: the status of one line of a bulk registration, free-form text of the platform with no list of values in the OAS",
	"jsonmodels.Configuration.Type":                 "permanent: the type of the managed object of a configuration, free-form",
	"jsonmodels.DatabrokerConnector.Status":         "permanent: the platform lists no values for the status of a data broker connector",
	"jsonmodels.DigitalTwinAsset.Type":              "permanent: the type of a Digital Twin Manager asset is a free-form name of the asset model",
	"jsonmodels.DigitalTwinLinkedAsset.Type":        "permanent: the measurement type of a series, free-form",
	"jsonmodels.DigitalTwinSeriesSource.Type":       "permanent: the measurement type of a series, free-form",
	"jsonmodels.Event.Type":                         "permanent: the type of an event is chosen by the device (free-form)",
	"jsonmodels.EventBinary.Type":                   "permanent: the media type of the attachment (free-form)",
	"jsonmodels.Firmware.Type":                      "permanent: the type of the managed object of a firmware item, free-form",
	"jsonmodels.FirmwarePatch.Type":                 "permanent: the type of the managed object of a patch, free-form",
	"jsonmodels.FirmwareVersion.Type":               "permanent: the type of the managed object of a firmware version, free-form",
	"jsonmodels.Identity.Type":                      "permanent: the type of an external id is chosen by the caller (free-form)",
	"jsonmodels.LoginOption.Type":                   "permanent: the type of the login option, no enum of package types yet; the platform adds values with new login methods",
	"jsonmodels.ManagedObject.Type":                 "permanent: the type of a managed object is chosen by the owner of the data (free-form)",
	"jsonmodels.Measurement.Type":                   "permanent: the type of a measurement is chosen by the device (free-form)",
	"jsonmodels.MicroserviceBinary.Type":            "permanent: the type of the managed object of a microservice binary, free-form",
	"jsonmodels.Software.Type":                      "permanent: the type of the managed object of a software item, free-form",
	"jsonmodels.SoftwareVersion.Type":               "permanent: the type of the managed object of a software version, free-form",
	"jsonmodels.UsageStatisticsFile.Type":           "permanent: the type of a usage statistics file, free-form text of the platform",
}

func TestAPISurfaceRules_TypedGetters(t *testing.T) {
	found := typedGetterViolations(t, "../../c8y/jsonmodels")
	unlisted, stale, bad := checkExceptions(typedGetterExceptions, found)
	assert.Empty(t, unlisted, "getters of jsonmodels types which return string for an enum of the platform (return the typed enum of package types or add an entry to typedGetterExceptions with a reason)")
	assert.Empty(t, stale, "typedGetterExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "typedGetterExceptions entries with a reason which is not allowed")
}

// Each name rule finds what it is written for: a rule which sees nothing would
// pass for the wrong reason.
func TestAPISurfaceRules_MethodNamesAreFound(t *testing.T) {
	violations := func(src string) []string {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\n"+src, 0)
		require.NoError(t, err)
		return serviceMethodNameViolations(f.Decls[0].(*ast.FuncDecl))
	}

	t.Run("old collection verb", func(t *testing.T) {
		assert.NotEmpty(t, violations("func (s *Service) UpdateList(ctx context.Context, opt UpdateListOptions) {}"))
		assert.NotEmpty(t, violations("func (s *Service) DeleteList(ctx context.Context, opt DeleteListOptions) {}"))
		assert.Empty(t, violations("func (s *Service) List(ctx context.Context, opt ListOptions) { return httpcore.ExecuteCollection(ctx, s.listB(opt)) }"))
		assert.Empty(t, violations("func (s *Service) DeleteMany(ctx context.Context, opt DeleteManyOptions) {}"))
	})

	t.Run("List that reads one item", func(t *testing.T) {
		one := "func (s *Service) ListByName(ctx context.Context, id, name string, opt ListByNameOptions) { return httpcore.Execute(ctx, s.listByNameB(id, name), jsonmodels.NewApplicationVersion) }"
		assert.NotEmpty(t, violations(one))
		assert.Empty(t, violations(strings.Replace(one, "httpcore.Execute(", "httpcore.ExecuteCollection(", 1)))
		assert.Empty(t, violations(strings.Replace(one, "ListByName", "GetByName", 1)))
		assert.Empty(t, violations("func (s *Service) List(ctx context.Context, opt ListOptions) { return s.children.List(ctx, opt) }"), "a call of another List method reads a collection")
		assert.Empty(t, violations("func (s *Service) ListAllX(ctx context.Context, opt ListOptions) { return pagination.Paginate(ctx) }"), "ListAll is not checked")
	})

	t.Run("options parameter name", func(t *testing.T) {
		assert.NotEmpty(t, violations("func (s *Service) ListAll(ctx context.Context, opts ListOptions) {}"))
		assert.NotEmpty(t, violations("func (s *Service) Search(ctx context.Context, options pkg.SearchOptions) {}"))
		assert.Empty(t, violations("func (s *Service) Search(ctx context.Context, opt SearchOptions) {}"))
		assert.Empty(t, violations("func (s *Service) GeneratePassword(opts ...password.PasswordOption) {}"), "functional options keep their name")
	})
}

func TestAPISurfaceRules_TypedGettersAreFound(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644))
	}
	write("a.go", `package jsonmodels

func (a Alarm) Severity() types.AlarmSeverity { return "" }
func (f Foo) Status() string { return "" }
func (f *Bar) Type() string { return "" }
func (f Baz) GeneralStatus() string { return "" }
func (f Baz) Name() string { return "" }
func (f Baz) hidden() string { return "" }
`)
	found := typedGetterViolations(t, dir)
	assert.Len(t, found, 3)
	assert.Contains(t, found, "jsonmodels.Foo.Status")
	assert.Contains(t, found, "jsonmodels.Bar.Type")
	assert.Contains(t, found, "jsonmodels.Baz.GeneralStatus")
}

// TestAPISurfaceRules_TypedOptionFields pins the option fields which filter or set a property with
// an enum of package types: the field name, its type and its url tag. The scan
// of every query parameter of the OAS is c8ygen lint after v2.0.0.
func TestAPISurfaceRules_TypedOptionFields(t *testing.T) {
	type field struct {
		typ  reflect.Type
		name string
		want string
		tag  string
	}
	app := reflect.TypeFor[[]types.ApplicationType]()
	avail := reflect.TypeFor[types.ApplicationAvailability]()
	pins := []field{
		{reflect.TypeFor[applications.ListOptions](), "Type", app.String(), `type,comma,omitempty`},
		{reflect.TypeFor[applications.ListOptions](), "Availability", avail.String(), `availability,omitempty`},
		{reflect.TypeFor[plugins.ListOptions](), "Type", app.String(), `type,comma,omitempty`},
		{reflect.TypeFor[plugins.ListOptions](), "Availability", avail.String(), `availability,omitempty`},
		{reflect.TypeFor[applications.DeployHostedOptions](), "Availability", avail.String(), ""},
		{reflect.TypeFor[microservices.DeployOptions](), "Availability", avail.String(), ""},
		{reflect.TypeFor[registration.RegisterOptions](), "AuthType", reflect.TypeFor[types.BulkRegistrationAuthType]().String(), ""},
		{reflect.TypeFor[measurements.ListSeriesOptions](), "AggregationFunction", reflect.TypeFor[[]types.MeasurementAggregationFunction]().String(), `aggregationFunction,omitempty`},
		{reflect.TypeFor[notification2api.CreateTokenOptions](), "ExpiresIn", reflect.TypeFor[time.Duration]().String(), `-`},
		{reflect.TypeFor[devicestatistics.ListMonthlyOptions](), "Date", reflect.TypeFor[time.Time]().String(), ""},
	}
	for _, p := range pins {
		f, ok := p.typ.FieldByName(p.name)
		if !assert.True(t, ok, "%s.%s", p.typ, p.name) {
			continue
		}
		assert.Equal(t, p.want, f.Type.String(), "%s.%s", p.typ, p.name)
		if p.tag != "" {
			tag := f.Tag.Get("url")
			if tag == "" {
				tag = f.Tag.Get("json")
			}
			assert.Equal(t, p.tag, tag, "%s.%s", p.typ, p.name)
		}
	}
}
