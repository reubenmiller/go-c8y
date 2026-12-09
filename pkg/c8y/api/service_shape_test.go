package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newShapeClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return mustNewClient(ClientOptions{
		BaseURL: ts.URL,
		Auth: authentication.AuthOptions{
			Tenant: "t100", Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
}

type fixedResolver struct{ id string }

func (r fixedResolver) ResolveID(context.Context) (source.ResolveResult, error) {
	return source.ResolveResult{ID: r.id, Meta: map[string]any{"source": "custom"}}, nil
}
func (r fixedResolver) String() string { return "fixed:" + r.id }

// The nested accessors are set on a new client.
func TestClient_NestedServices(t *testing.T) {
	c := newShapeClient(t, func(http.ResponseWriter, *http.Request) {})

	assert.NotNil(t, c.Applications.Versions)
	assert.NotNil(t, c.Tenants.DeviceStatistics)
	assert.NotNil(t, c.Tenants.LoginTokens)
	assert.NotNil(t, c.Users.DevicePermissions)
	assert.NotNil(t, c.UserRoles.Inventory)
	assert.NotNil(t, c.Users.Current)
	assert.NotNil(t, c.Microservices.Current)
}

// A resolver registered on Client.ManagedObjects applies to Devices.
func TestClient_DevicesShareManagedObjectsResolver(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	c := newShapeClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"4242"}`))
	})
	c.ManagedObjects.RegisterResolver("custom", fixedResolver{id: "4242"})

	res := c.Devices.Get(context.Background(), "custom:anything", managedobjects.GetOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, "4242", res.Data.ID())
	require.Len(t, paths, 1)
	assert.Equal(t, "/inventory/managedObjects/4242", paths[0])
}

// The shape rule (docs/API_DESIGN.md, R1 to R9; openspec/changes/archive/2026-12-04-one-crud-shape).
//
// TestServiceShape walks every service reachable from a new Client by
// reflection and checks the signature of each exported method and the fields
// of each service struct. What may differ is listed in shapeExceptions
// (service_shape_exceptions_test.go); an entry which matches nothing fails the
// test, so the table cannot go stale.

const (
	apiModulePath = "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	opPkgPath     = "github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	pagePkgPath   = apiModulePath + "/pagination"
	corePkgPath   = apiModulePath + "/core"
)

// shapeKey is the key of an exception: <package below pkg/c8y/api>.<Type>.<Name>,
// "api" for the api package itself (the same keys as inventory/report.md).
func shapeKey(t reflect.Type, name string) string {
	pkg := strings.TrimPrefix(strings.TrimPrefix(t.PkgPath(), apiModulePath), "/")
	if pkg == "" {
		pkg = "api"
	}
	return pkg + "." + t.Name() + "." + name
}

// shapeServices returns every service type reachable from the exported
// pointer-to-struct fields of c, each once, sorted by key. Embedded fields are
// walked too (the rule forbids them, and the check reports them as violations).
func shapeServices(c *Client) []reflect.Type {
	seen := map[reflect.Type]bool{}
	var out []reflect.Type
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		if t.Kind() == reflect.Struct { // a service held by value
			t = reflect.PointerTo(t)
		}
		if t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Struct {
			return
		}
		st := t.Elem()
		if seen[t] || !strings.HasPrefix(st.PkgPath(), apiModulePath) || t.NumMethod() == 0 && st.NumField() == 0 {
			return
		}
		// helpers (resolvers) are reported as field violations, not services
		if strings.HasSuffix(st.Name(), "Resolver") {
			return
		}
		seen[t] = true
		out = append(out, t)
		for i := 0; i < st.NumField(); i++ {
			if f := st.Field(i); f.IsExported() {
				walk(f.Type)
			}
		}
	}
	ct := reflect.TypeOf(c).Elem()
	for i := 0; i < ct.NumField(); i++ {
		if f := ct.Field(i); f.IsExported() {
			walk(f.Type)
		}
	}
	sort.Slice(out, func(i, j int) bool { return shapeKey(out[i].Elem(), "") < shapeKey(out[j].Elem(), "") })
	return out
}

var (
	ctxType     = reflect.TypeOf((*context.Context)(nil)).Elem()
	metaMapType = reflect.TypeOf(map[string]any(nil))
	errType     = reflect.TypeOf((*error)(nil)).Elem()
)

func isOpResult(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && t.PkgPath() == opPkgPath && strings.HasPrefix(t.Name(), "Result[")
}

func isIterator(t reflect.Type) bool {
	return t.Kind() == reflect.Pointer && t.Elem().PkgPath() == pagePkgPath && strings.HasPrefix(t.Elem().Name(), "Iterator[")
}

func isBinaryResult(t reflect.Type) bool {
	return isOpResult(t) && strings.Contains(t.Name(), corePkgPath+".BinaryResponse")
}

func isPlainString(t reflect.Type) bool { return t.Kind() == reflect.String && t.PkgPath() == "" }

// shapeIdentityFields are the option fields which hold the identity of the
// addressed resource (they move to positional parameters, rule R1).
var shapeIdentityFields = []string{"ID", "ExternalID", "Fingerprint", "ConfigurationID", "ManagedObjectID", "Category", "Key", "Name",
	"GroupID", "UserID", "RoleID", "Username", "GroupName", "FirmwareID", "SoftwareID"}

// shapeOptionFieldOK reports whether the field f of the options type last is
// not the identity of the addressed resource although the rule looks at it:
// the tenant and the body, and the multipart file name of an upload.
func shapeOptionFieldOK(last reflect.Type, f reflect.StructField) bool {
	if declaringType(last, f).PkgPath() == corePkgPath {
		// core.UploadFileOptions.Name is the file name of a multipart body, not an identity
		return true
	}
	if declaringType(last, f).PkgPath() == pagePkgPath {
		// the paging controls of the client (MaxItems, Strategy, ...) are never sent
		return true
	}
	if f.Name == "Name" && last.PkgPath() == apiModulePath+"/inventory/managedobjects" {
		// managedobjects.UpdateOptions.Name sets the "name" of the managed object
		return true
	}
	if f.Name == "Items" && last.PkgPath() == apiModulePath+"/measurements" {
		// measurements.CreateManyOptions.Items are the measurements of the body, typed
		return true
	}
	if f.Name == "Name" && last.ConvertibleTo(reflect.TypeOf(core.UploadFileOptions{})) {
		// the options of the binaries are an upload: Name is the file name of the multipart body
		return true
	}
	return false
}

// shapeQueryField reports whether the field is sent as a query parameter
// (its url tag names one): a filter of a list, never a path segment.
func shapeQueryField(f reflect.StructField) bool {
	name, _, _ := strings.Cut(f.Tag.Get("url"), ",")
	return name != "" && name != "-"
}

// shapePathFields returns the exported fields of the options type last which
// hold the identity of the addressed resource: the fields of shapeIdentityFields
// and every field tagged url:"-" which is not Tenant or Body (a path segment is
// never a query parameter, so such a field is a path value or a body value).
// A field which is sent as a query parameter is a filter and is skipped for the
// methods which list, count, download or create; Get, Update, Delete and the
// other methods address one resource, where no field of that name may be left
// in the options, whatever its tag.
func shapePathFields(name string, last reflect.Type) []string {
	filtersAllowed := isCoreVerb(name) && name != "Get" && name != "Update" && name != "Delete"
	isFilter := func(f reflect.StructField) bool { return filtersAllowed && shapeQueryField(f) }
	var names []string
	seen := map[string]bool{}
	add := func(n string) {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	for _, fn := range shapeIdentityFields {
		if f, ok := last.FieldByName(fn); ok && !shapeOptionFieldOK(last, f) && !isFilter(f) {
			add(fn)
		}
	}
	for _, f := range reflect.VisibleFields(last) {
		if !f.IsExported() || f.Anonymous || f.Name == "Tenant" || f.Name == "Body" || f.Tag.Get("url") != "-" {
			continue
		}
		if !shapeOptionFieldOK(last, f) && !isFilter(f) {
			add(f.Name)
		}
	}
	return names
}

// isCoreVerb reports whether the method is one of the core verbs (the exact
// names, GetOrCreate*, Upsert* and Raw variants); the other request methods
// follow the general shape of round 3. The <Verb><Noun> forms of List and
// ListAll count as request methods outside the core verbs.
func isCoreVerb(name string) bool {
	switch name {
	case "Get", "Create", "Update", "Delete", "List", "ListAll", "Count", "Download", "GetOrCreate", "Upsert":
		return true
	}
	return strings.HasPrefix(name, "GetOrCreate") || strings.HasPrefix(name, "Upsert") || strings.HasSuffix(name, "Raw")
}

// shapeSingletons address one resource without an identity (the current user, ...).
var shapeSingletons = map[string]bool{
	"applications/currentapplication": true, "microservices/currentmicroservice": true,
	"tenants/currenttenant": true, "users/currentuser": true, "users/currentuser/totp": true,
	"trustedcertificates/certificateauthority": true,
}

// optionsName is the exact name the options type of a method must have, or ""
// when any name ending in Options is accepted. The four CRUD verbs and the
// other methods use <Method>Options; List, ListAll, Count and Download may
// share the options of their sibling (ListAll takes ListOptions), and
// ListAll<Noun> takes List<Noun>Options. GetOrCreate and Upsert take the
// options of the create of their service (see optionsNameOK).
func optionsName(method string) string {
	switch method {
	case "List", "ListAll", "Count", "Download", "GetOrCreate", "Upsert":
		return ""
	}
	if noun, ok := strings.CutPrefix(method, "ListAll"); ok {
		return "List" + noun + "Options"
	}
	return method + "Options"
}

// declaringType returns the struct type which declares the field f of t,
// following embedded fields (f is a result of t.FieldByName).
func declaringType(t reflect.Type, f reflect.StructField) reflect.Type {
	for _, i := range f.Index[:len(f.Index)-1] {
		t = t.Field(i).Type
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
	}
	return t
}

// isSubscribeStreamOptions reports whether t is stream.Options or a struct which
// embeds it.
func isSubscribeStreamOptions(t reflect.Type) bool {
	want := reflect.TypeOf(stream.Options{})
	if t == want {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		if f := t.Field(i); f.Anonymous && f.Type == want {
			return true
		}
	}
	return false
}

// methodViolations returns what breaks the rule in the method m of the service
// st (a pointer type). It returns nothing for a method that is not subject to
// the rule (a helper, a getter, a realtime subscription).
func methodViolations(st reflect.Type, m reflect.Method) []string {
	var v []string
	name := m.Name
	ft := m.Type // the receiver is In(0)
	in := ft.NumIn() - 1
	arg := func(i int) reflect.Type { return ft.In(i + 1) }

	if strings.HasSuffix(name, "Raw") {
		v = append(v, "no Raw suffix: use Create(ctx, ..., opt CreateOptions{Body: body})")
	}
	// R7: All is the prefix ListAll of the list iterators. A method which is
	// not a list (it neither returns an iterator nor is named List...) may
	// carry All when that is the name of the platform operation
	// (Users.LogoutAllUsers); the test cannot check the operation name, the
	// reviewer does.
	if strings.Contains(strings.TrimPrefix(name, "ListAll"), "All") &&
		(strings.HasPrefix(name, "List") || ft.NumOut() == 1 && isIterator(ft.Out(0))) {
		v = append(v, "All is only the prefix ListAll in the names of list methods (an operation which is not a list may carry it, like LogoutAllUsers)")
	}
	if strings.HasPrefix(name, "GetOrCreate") && name != "GetOrCreate" || strings.HasPrefix(name, "Upsert") && name != "Upsert" {
		v = append(v, "GetOrCreate and Upsert are the only names of these shapes")
	}
	for i := 0; i < ft.NumOut(); i++ {
		if isBinaryResult(ft.Out(i)) && !strings.HasPrefix(name, "Download") && name != "Export" {
			v = append(v, "raw bytes are returned by Download, Download<Noun> or Export")
		}
	}

	if name == "ResolveID" {
		ok := in >= 2 && arg(0) == ctxType && arg(in-1) == metaMapType &&
			ft.NumOut() == 2 && ft.Out(0).Kind() == reflect.String && ft.Out(1) == errType && !ft.IsVariadic()
		for i := 1; ok && i < in-1; i++ {
			ok = isPlainString(arg(i))
		}
		if !ok {
			v = append(v, "ResolveID(ctx, <parent string>..., ref string, meta map[string]any) (string, error)")
		}
		return v
	}
	if name == "Subscribe" && ft.NumOut() == 1 && isOpResult(ft.Out(0)) && strings.Contains(ft.Out(0).Name(), "chan error") {
		return append(v, "realtime subscriptions are SubscribeStream")
	}
	if name == "SubscribeStream" {
		// the options are given when subscribing: stream.Options (an alias of
		// SubscribeStreamOptions) or a struct which embeds it
		if in < 2 || !isSubscribeStreamOptions(arg(in-1)) {
			v = append(v, "SubscribeStream takes SubscribeStreamOptions (stream.Options, or a struct which embeds it) as its last parameter")
		}
		return v
	}
	if strings.HasPrefix(name, "Subscribe") {
		return v
	}
	// R4: a method whose name ends in Stream returns an iterator, whatever
	// else it returns (checked before the request filter below, so that a
	// Stream method with another result does not pass as a helper).
	if strings.HasSuffix(name, "Stream") && (ft.NumOut() != 1 || !isIterator(ft.Out(0))) {
		v = append(v, "a method whose name ends in Stream returns *pagination.Iterator[T] (realtime subscriptions are SubscribeStream)")
	}

	// The general shape applies to every method which sends a request.
	isRequest := ft.NumOut() == 1 && (isOpResult(ft.Out(0)) || isIterator(ft.Out(0)))
	if !isRequest {
		return v
	}
	if in < 1 || arg(0) != ctxType {
		return append(v, "first parameter is context.Context")
	}
	last := arg(in - 1)
	if in < 2 || ft.IsVariadic() || last.Kind() != reflect.Struct || !strings.HasSuffix(last.Name(), "Options") {
		v = append(v, "last parameter is one <Method>Options struct value")
	} else if want := optionsName(name); last.Name() != want && want != "" {
		v = append(v, "options type is named "+want)
	} else if (name == "GetOrCreate" || name == "Upsert") && !strings.HasPrefix(last.Name(), "Create") {
		// the options are what Create sends: CreateOptions, or the
		// Create<Noun>Options of the service's create (CreateVersionOptions)
		v = append(v, "options type is the Create<Noun>Options of the create")
	}
	for i := 1; i < in-1; i++ {
		if !isPlainString(arg(i)) {
			v = append(v, fmt.Sprintf("identity parameter %d is a string, not %s", i, arg(i)))
		}
	}
	// ListAll<Noun> takes the options of List<Noun>, and GetOrCreate and Upsert
	// those of Create: the fields are checked once, on the method they share
	// the options with.
	sharesOptions := strings.HasPrefix(name, "ListAll") || name == "GetOrCreate" || name == "Upsert"
	if in >= 2 && last.Kind() == reflect.Struct && !ft.IsVariadic() && !sharesOptions {
		pkg := strings.TrimPrefix(strings.TrimPrefix(st.Elem().PkgPath(), apiModulePath), "/")
		if !shapeSingletons[pkg] {
			for _, fn := range shapePathFields(name, last) {
				v = append(v, "identity is positional, not the option field "+fn)
			}
		}
	}
	if strings.HasPrefix(name, "ListAll") {
		if !isIterator(ft.Out(0)) {
			v = append(v, "ListAll methods return *pagination.Iterator[T]")
		}
	} else if isIterator(ft.Out(0)) && !strings.HasSuffix(name, "Stream") {
		v = append(v, "only ListAll methods and methods whose name ends in Stream return an iterator")
	}
	// R7: the lookup of GetOrCreate and Upsert is the ref parameter.
	if (name == "GetOrCreate" || name == "Upsert") && in == 2 && !shapeSingletons[strings.TrimPrefix(strings.TrimPrefix(st.Elem().PkgPath(), apiModulePath), "/")] {
		v = append(v, "GetOrCreate and Upsert take the lookup as ref string")
	}
	return v
}

// serviceViolations returns every violation of the service type st (a pointer
// to a struct): key -> list of violations.
func serviceViolations(st reflect.Type) map[string][]string {
	out := map[string][]string{}
	add := func(name, msg string) {
		k := shapeKey(st.Elem(), name)
		out[k] = append(out[k], msg)
	}
	elem := st.Elem()
	promoted := map[string]bool{} // methods of embedded services belong to them
	for i := 0; i < elem.NumField(); i++ {
		f := elem.Field(i)
		if !f.IsExported() {
			continue
		}
		pt := f.Type
		switch {
		case f.Anonymous:
			add(f.Name, "no embedded service: use a named field")
			if pt.Kind() == reflect.Pointer || pt.Kind() == reflect.Struct {
				p := pt
				if p.Kind() == reflect.Struct {
					p = reflect.PointerTo(p)
				}
				for j := 0; j < p.NumMethod(); j++ {
					promoted[p.Method(j).Name] = true
				}
			}
		case strings.HasSuffix(pt.String(), "Resolver"):
			add(f.Name, "no exported resolver helper")
		case pt.Kind() == reflect.Struct && pt.NumMethod() > 0 || pt.Kind() == reflect.Struct && reflect.PointerTo(pt).NumMethod() > 0:
			add(f.Name, "a nested service is a named pointer field")
		case pt.Kind() != reflect.Pointer || pt.Elem().Kind() != reflect.Struct:
			add(f.Name, "an exported field of a service is a pointer to a sub-service")
		}
	}
	for i := 0; i < st.NumMethod(); i++ {
		m := st.Method(i)
		if promoted[m.Name] {
			continue
		}
		for _, msg := range methodViolations(st, m) {
			add(m.Name, msg)
		}
	}
	return out
}

// checkExceptions compares the violations found with an exception table. It
// returns the violations which have no entry, the entries which match nothing
// and the entries with a reason that is not allowed.
func checkExceptions(table map[string]string, found map[string][]string) (unlisted, stale, badReason []string) {
	for k, msgs := range found {
		if _, ok := table[k]; !ok {
			unlisted = append(unlisted, k+": "+strings.Join(msgs, "; "))
		}
	}
	for k, reason := range table {
		if _, ok := found[k]; !ok {
			stale = append(stale, k)
		}
		if !shapeReasonPattern.MatchString(reason) {
			badReason = append(badReason, k+": "+reason)
		}
	}
	sort.Strings(unlisted)
	sort.Strings(stale)
	sort.Strings(badReason)
	return
}

// shapeReasonPattern is the reason of an exception: every entry is permanent
// and says why.
var shapeReasonPattern = regexp.MustCompile(`^permanent: .+$`)

func TestServiceShape(t *testing.T) {
	c := newShapeClient(t, func(http.ResponseWriter, *http.Request) {})
	services := shapeServices(c)
	require.Greater(t, len(services), 60, "the walk should reach every service")

	found := map[string][]string{}
	for _, st := range services {
		for k, v := range serviceViolations(st) {
			found[k] = append(found[k], v...)
		}
	}
	if os.Getenv("SHAPE_DUMP") != "" {
		keys := make([]string, 0, len(found))
		for k := range found {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			b.WriteString(k + "\t" + strings.Join(found[k], "; ") + "\n")
		}
		require.NoError(t, os.WriteFile(os.Getenv("SHAPE_DUMP"), []byte(b.String()), 0o644))
	}

	unlisted, stale, bad := checkExceptions(shapeExceptions, found)
	assert.Empty(t, unlisted, "methods or fields which break the shape rule (fix them or add an entry to shapeExceptions with a reason)")
	assert.Empty(t, stale, "shapeExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "shapeExceptions entries with a reason which is not allowed")
}

// A new method with an old shape fails; an entry which matches nothing fails.
func TestServiceShape_Detects(t *testing.T) {
	found := map[string][]string{"x.Service.Get": {"last parameter is one <Method>Options struct value"}}
	unlisted, stale, bad := checkExceptions(map[string]string{}, found)
	assert.Equal(t, []string{"x.Service.Get: last parameter is one <Method>Options struct value"}, unlisted)
	assert.Empty(t, stale)
	assert.Empty(t, bad)

	unlisted, stale, bad = checkExceptions(map[string]string{"x.Service.Get": "permanent: x", "x.Service.Gone": "permanent: x", "x.Service.Odd": "later"}, found)
	assert.Empty(t, unlisted)
	assert.Equal(t, []string{"x.Service.Gone", "x.Service.Odd"}, stale)
	assert.Equal(t, []string{"x.Service.Odd: later"}, bad)
}

// methodViolations on small services of the test, one per rule.
type shapeProbe struct{}

type ProbeOptions struct{}
type GetOptions struct{ ID string }
type DeleteOptions struct{}
type DownloadOptions struct{}
type OtherOptions struct{}
type ListThingsAllOptions struct{}
type ListByAllTagsOptions struct{}
type PurgeStreamOptions struct{}
type CreateBulkStreamOptions struct{}
type LogoutAllUsersOptions struct{}
type DrainIteratorOptions struct{}
type CreateOptions struct{}
type UploadOptions struct{ core.UploadFileOptions }
type UpdateOptions = core.UploadFileOptions
type AssignUserOptions struct {
	Tenant  string `url:"-"`
	GroupID string `url:"-"`
	Body    any    `url:"-"`
}
type UnassignRoleOptions struct{ UserID, RoleID string }
type ListFiltersOptions struct {
	Name     string `url:"name,omitempty"`
	Username string `url:"username,omitempty"`
	Tenant   string `url:"-"`
	pagination.PaginationOptions
}
type ListMembersOptions struct {
	Name string
}
type TagOptions struct {
	Series string `url:"-"`
	Name   string `url:"name"`
}

func (*shapeProbe) Get(context.Context, GetOptions) op.Result[string] { return op.Result[string]{} }
func (*shapeProbe) Create(context.Context, any) op.Result[string]     { return op.Result[string]{} }
func (*shapeProbe) Delete(context.Context, string, DeleteOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) Probe(context.Context, string, OtherOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) Assign(context.Context, string, string) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) ListAllThings(context.Context, ProbeOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) CreateRaw(context.Context, string, ProbeOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) ResolveID(context.Context, string) (string, error) { return "", nil }
func (*shapeProbe) SubscribeStream(context.Context, string, stream.Options) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) Upload(context.Context, string, UploadOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) Update(context.Context, string, UpdateOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) Name() string { return "" }
func (*shapeProbe) ListAllThingsAll(context.Context, ListThingsAllOptions) *pagination.Iterator[string] {
	return nil
}
func (*shapeProbe) ListByAllTags(context.Context, ListByAllTagsOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) PurgeStream(context.Context, PurgeStreamOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) CreateBulkStream(context.Context, CreateBulkStreamOptions) *pagination.Iterator[string] {
	return nil
}
func (*shapeProbe) LogoutAllUsers(context.Context, string, LogoutAllUsersOptions) op.Result[core.NoContent] {
	return op.Result[core.NoContent]{}
}
func (*shapeProbe) WatchStream(context.Context, OtherOptions) (<-chan string, error) {
	return nil, nil
}
func (*shapeProbe) DrainIterator(context.Context, DrainIteratorOptions) *pagination.Iterator[string] {
	return nil
}
func (*shapeProbe) Upsert(context.Context, CreateOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) AssignUser(context.Context, string, AssignUserOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) UnassignRole(context.Context, UnassignRoleOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) List(context.Context, string, ListFiltersOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) ListFilters(context.Context, string, ListFiltersOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) ListMembers(context.Context, string, ListMembersOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) ListAllMembers(context.Context, string, ListMembersOptions) *pagination.Iterator[string] {
	return nil
}
func (*shapeProbe) Tag(context.Context, string, TagOptions) op.Result[string] {
	return op.Result[string]{}
}
func (*shapeProbe) Download(context.Context, string, DownloadOptions) op.Result[core.BinaryResponse] {
	return op.Result[core.BinaryResponse]{}
}

func TestServiceShape_Rules(t *testing.T) {
	pt := reflect.TypeOf(&shapeProbe{})
	got := map[string][]string{}
	for i := 0; i < pt.NumMethod(); i++ {
		m := pt.Method(i)
		got[m.Name] = methodViolations(pt, m)
	}
	assert.NotEmpty(t, got["Get"], "no options struct named GetOptions with an identity field")
	assert.NotEmpty(t, got["Create"], "body parameter")
	assert.NotEmpty(t, got["Probe"], "options type named after the method")
	assert.NotEmpty(t, got["Assign"], "a request method without options")
	assert.NotEmpty(t, got["ListAllThings"], "ListAll without an iterator")
	assert.NotEmpty(t, got["CreateRaw"], "Raw suffix")
	const allRule = "All is only the prefix ListAll in the names of list methods (an operation which is not a list may carry it, like LogoutAllUsers)"
	const streamRule = "a method whose name ends in Stream returns *pagination.Iterator[T] (realtime subscriptions are SubscribeStream)"
	assert.Equal(t, []string{allRule}, got["ListAllThingsAll"], "All in the name of a list iterator")
	assert.Equal(t, []string{allRule}, got["ListByAllTags"], "All in the name of a List method without an iterator")
	assert.Equal(t, []string{streamRule}, got["PurgeStream"], "Stream without an iterator")
	assert.Equal(t, []string{streamRule}, got["WatchStream"], "Stream with a result that is not a request (a channel)")
	assert.Equal(t, []string{"GetOrCreate and Upsert take the lookup as ref string"}, got["Upsert"], "Upsert without ref")
	assert.Empty(t, got["CreateBulkStream"], "a method ending in Stream may return an iterator")
	assert.Empty(t, got["LogoutAllUsers"], "All in the name of an operation which is not a list")
	assert.Equal(t, []string{"only ListAll methods and methods whose name ends in Stream return an iterator"}, got["DrainIterator"], "an iterator from a method that is not ListAll or Stream")
	assert.Equal(t, []string{"identity is positional, not the option field GroupID"}, got["AssignUser"], "the group of a membership is positional; Tenant and Body are not identity")
	assert.ElementsMatch(t, []string{"identity is positional, not the option field UserID", "identity is positional, not the option field RoleID"}, got["UnassignRole"], "UserID and RoleID of the options")
	assert.Empty(t, got["List"], "a field which is sent as a query parameter is a filter of a list")
	assert.ElementsMatch(t, []string{"identity is positional, not the option field Name", "identity is positional, not the option field Username"}, got["ListFilters"], "List<Noun> is not a core verb: no field of the name list stays in its options")
	assert.Equal(t, []string{"identity is positional, not the option field Name"}, got["ListMembers"], "a field of the name list which is not sent as a query parameter is flagged on a list")
	assert.Empty(t, got["ListAllMembers"], "ListAll shares the options of List, which is checked")
	assert.Equal(t, []string{"identity is positional, not the option field Name", "identity is positional, not the option field Series"}, got["Tag"], "a method which is not a core verb allows no filter: the name list and every field tagged url:\"-\"")
	assert.NotEmpty(t, got["ResolveID"], "resolver shape")
	assert.Empty(t, got["Delete"], "the rule shape")
	assert.Empty(t, got["SubscribeStream"], "subscriptions are not request methods")
	assert.NotEmpty(t, methodViolations(pt, reflect.Method{Name: "SubscribeStream", Type: reflect.TypeOf(func(*shapeProbe, context.Context, string) op.Result[string] { return op.Result[string]{} })}), "SubscribeStream without options as its last parameter")
	assert.Empty(t, methodViolations(pt, reflect.Method{Name: "SubscribeStream", Type: reflect.TypeOf(func(*shapeProbe, context.Context, struct{ stream.Options }) op.Result[string] {
		return op.Result[string]{}
	})}), "a struct which embeds stream.Options is allowed")
	assert.Empty(t, got["Name"], "getters are not request methods")
	assert.Empty(t, got["Download"], "Download returns bytes")
	assert.Empty(t, got["Upload"], "the file name of an embedded core.UploadFileOptions is not an identity")
	assert.Equal(t, []string{"options type is named UpdateOptions"}, got["Update"], "an alias keeps the name of core.UploadFileOptions; its Name is not an identity")
}
