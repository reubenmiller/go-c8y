package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Rule R10 (docs/API_DESIGN.md): a response which is not 2xx is an error, and
// a service method does not turn it into a success on its own. The caller opts
// in with Result.IgnoreNotFound(), IgnoreConflict() or IgnoreStatusCodes(...).
//
// TestAPISurfaceRules finds the methods which end with an Ignore call in the
// source. TestNoSwallowedStatus calls the methods by reflection: every
// Delete*, Unassign* and Unsubscribe* method against a server which answers
// 404 to everything, and every Create*, Assign* and Subscribe* method against a
// server which answers 409 to everything. A result which has no error has
// swallowed the status.

// swallowExceptions lists the methods which TestNoSwallowedStatus accepts
// although the result has no error, with the reason ("permanent: <why>"). An
// entry which matches nothing fails the test.
var swallowExceptions = map[string]string{}

// statusProbeStatus is the status a method is called against: 404 for the
// Delete, Unassign and Unsubscribe methods, 409 for Create, Assign and
// Subscribe, and 0 for any other method (it is not probed).
func statusProbeStatus(method string) int {
	for _, verb := range []string{"Delete", "Unassign", "Unsubscribe"} {
		if strings.HasPrefix(method, verb) {
			return http.StatusNotFound
		}
	}
	for _, verb := range []string{"Create", "Assign", "Subscribe"} {
		if strings.HasPrefix(method, verb) && !strings.HasPrefix(method, "SubscribeStream") {
			return http.StatusConflict
		}
	}
	return 0
}

// statusProbeArgs builds the arguments of a call: the context, "1" for each
// string and the zero value for each options struct. ok is false for a method
// which takes anything else.
func statusProbeArgs(ctx context.Context, m reflect.Method) (args []reflect.Value, ok bool) {
	return statusProbeArgsBody(ctx, m, false)
}

// statusProbeArgsBody is statusProbeArgs; with withBody an options struct with
// a Body field of an interface type gets an empty map as its Body.
func statusProbeArgsBody(ctx context.Context, m reflect.Method, withBody bool) (args []reflect.Value, ok bool) {
	mt := m.Type
	for i := 1; i < mt.NumIn(); i++ { // 0 is the receiver
		in := mt.In(i)
		last := i == mt.NumIn()-1
		if mt.IsVariadic() && last {
			in = in.Elem()
		}
		switch {
		case in == ctxType:
			args = append(args, reflect.ValueOf(ctx))
		case isPlainString(in):
			args = append(args, reflect.ValueOf("1"))
		case in.Kind() == reflect.Struct:
			a := reflect.New(in).Elem()
			setUploadSource(a)
			if withBody {
				setProbeBody(a)
			}
			args = append(args, a)
		default:
			return nil, false
		}
	}
	return args, true
}

var (
	uploadOptionsType = reflect.TypeOf(core.UploadFileOptions{})
	readerType        = reflect.TypeOf((*io.Reader)(nil)).Elem()
)

// needsUpload reports whether options is, or holds, the options of an upload:
// core.UploadFileOptions (or a type converted from it), or an io.Reader field.
func needsUpload(options reflect.Type) bool {
	if options.ConvertibleTo(uploadOptionsType) {
		return true
	}
	for i := 0; i < options.NumField(); i++ {
		f := options.Field(i).Type
		// UpsertOptions embed the CreateOptions which hold the file
		if options.Field(i).Anonymous && f.Kind() == reflect.Struct && needsUpload(f) {
			return true
		}
		if f.Kind() == reflect.Interface && f.Implements(readerType) {
			return true
		}
		if f.Kind() == reflect.Struct && f.ConvertibleTo(uploadOptionsType) {
			return true
		}
	}
	return false
}

// setUploadSource gives the upload options in v (see needsUpload) a one-byte
// Reader, so that a probe with the zero value of the other options reaches the
// request instead of failing for the missing source.
func setUploadSource(v reflect.Value) {
	if v.Type().ConvertibleTo(uploadOptionsType) {
		v.FieldByName("Reader").Set(reflect.ValueOf(strings.NewReader("x")))
		return
	}
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		switch {
		case !f.CanSet():
		case v.Type().Field(i).Anonymous && f.Kind() == reflect.Struct && needsUpload(f.Type()):
			setUploadSource(f)
		case f.Kind() == reflect.Interface && f.Type().Implements(readerType):
			f.Set(reflect.ValueOf(strings.NewReader("x")))
		case f.Kind() == reflect.Struct && f.Type().ConvertibleTo(uploadOptionsType):
			setUploadSource(f)
		}
	}
}

// setProbeBody gives the Body field of v, when it is an interface, an empty
// map, so that a probe of a create method with a File takes the path of a Body
// plus a File (the upload which writes into the body) and not the path of
// managedobjects.CreateWithBinary.
func setProbeBody(v reflect.Value) {
	f := v.FieldByName("Body")
	if f.IsValid() && f.CanSet() && f.Kind() == reflect.Interface && f.Type().NumMethod() == 0 {
		f.Set(reflect.ValueOf(map[string]any{}))
	}
}

// statusProbeServices returns each service value reachable from the exported
// pointer-to-struct fields of c, by key (see shapeKey).
func statusProbeServices(c *Client) map[string]reflect.Value {
	out := map[string]reflect.Value{}
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
			return
		}
		st := v.Elem().Type()
		if !strings.HasPrefix(st.PkgPath(), apiModulePath) || strings.HasSuffix(st.Name(), "Resolver") || seen[v.Pointer()] {
			return
		}
		seen[v.Pointer()] = true
		out[shapeKey(st, "")] = v
		for i := 0; i < st.NumField(); i++ {
			if st.Field(i).IsExported() {
				walk(v.Elem().Field(i))
			}
		}
	}
	cv := reflect.ValueOf(c).Elem()
	for i := 0; i < cv.NumField(); i++ {
		if cv.Type().Field(i).IsExported() {
			walk(cv.Field(i))
		}
	}
	return out
}

func TestNoSwallowedStatus(t *testing.T) {
	var requests atomic.Int64
	servers := map[int]*Client{}
	for _, status := range []int{http.StatusNotFound, http.StatusConflict} {
		servers[status] = newShapeClient(t, func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = fmt.Fprintf(w, `{"error":"probe/status","message":"status %d"}`, status)
		})
	}

	called := 0
	swallowed := map[string][]string{}
	for status, c := range servers {
		for _, svc := range statusProbeServices(c) {
			st := svc.Type()
			for i := 0; i < st.NumMethod(); i++ {
				m := st.Method(i)
				if statusProbeStatus(m.Name) != status || m.Type.NumOut() != 1 || !isOpResult(m.Type.Out(0)) {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				args, ok := statusProbeArgs(ctx, m)
				if !ok {
					cancel()
					continue
				}
				mkey := shapeKey(svc.Elem().Type(), m.Name)
				func() {
					defer cancel()
					defer func() {
						if r := recover(); r != nil {
							swallowed[mkey] = append(swallowed[mkey], fmt.Sprintf("panic: %v", r))
						}
					}()
					res := svc.Method(i).Call(args)[0]
					called++
					if msgs := swallowedStatusResult(res, status); len(msgs) > 0 {
						swallowed[mkey] = append(swallowed[mkey], msgs...)
					}
				}()
			}
		}
	}
	assert.Greater(t, called, 50, "the probe must reach the Delete, Unassign, Unsubscribe, Create, Assign and Subscribe methods")
	assert.Positive(t, requests.Load(), "the probe servers must see requests")

	unlisted, stale, bad := checkExceptions(swallowExceptions, swallowed)
	assert.Empty(t, unlisted, "methods which hide the status of the response (rule R10: the caller adds .IgnoreNotFound() or .IgnoreConflict())")
	assert.Empty(t, stale, "swallowExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "swallowExceptions entries with a reason which is not allowed")
}

// swallowedStatusResult checks the result (an op.Result) of a call against a
// server which answered status to everything: it must hold the error with that
// HTTP status, and the opt-in of the caller (IgnoreNotFound for 404,
// IgnoreConflict for 409) must turn it into Skipped or Duplicate.
func swallowedStatusResult(res reflect.Value, status int) []string {
	var msgs []string
	errField := res.FieldByName("Err")
	optIn := "IgnoreNotFound"
	wantStatus := "Skipped"
	if status == http.StatusConflict {
		optIn, wantStatus = "IgnoreConflict", "Duplicate"
	}
	if code := int(res.FieldByName("HTTPStatus").Int()); !errField.IsNil() && code == status {
		// the caller opts in at the call site: no error, and the status of the opt-in
		ignored := res.MethodByName(optIn).Call(nil)[0]
		if got := fmt.Sprint(ignored.FieldByName("Status")); !ignored.FieldByName("Err").IsNil() || got != wantStatus {
			msgs = append(msgs, fmt.Sprintf("%s gave Status %s with Err %v, want %s without an error", optIn, got, ignored.FieldByName("Err"), wantStatus))
		}
	}
	if errField.IsNil() {
		return append(msgs, fmt.Sprintf("status %d gave a result without an error (Status %v)", status, res.FieldByName("Status")))
	}
	if code := int(res.FieldByName("HTTPStatus").Int()); code != 0 && code != status {
		msgs = append(msgs, fmt.Sprintf("status %d gave HTTPStatus %d", status, code))
	}
	return msgs
}

// swallowingProbe has methods which hide the status of the response in the
// ways a service method could, and one which does not.
type swallowingProbe struct{}

func probeFailed(status int) op.Result[core.NoContent] {
	return op.WithHTTPStatus(op.Failed[core.NoContent](core.Error{Code: status, Message: "probe"}, false), status)
}

// Delete ignores the 404 in an assignment, which the go/ast rule does not see.
func (swallowingProbe) Delete(context.Context, string) op.Result[core.NoContent] {
	r := probeFailed(http.StatusNotFound).IgnoreNotFound()
	return r
}

// Create ignores the 409.
func (swallowingProbe) Create(context.Context, string) op.Result[core.NoContent] {
	return probeFailed(http.StatusConflict).IgnoreConflict()
}

// Unassign turns the 404 into a success of its own.
func (swallowingProbe) Unassign(context.Context, string) op.Result[core.NoContent] {
	return op.Skipped(core.NoContent{}, "not found")
}

// Assign maps the 409 to another status.
func (swallowingProbe) Assign(context.Context, string) op.Result[core.NoContent] {
	return op.WithHTTPStatus(op.Failed[core.NoContent](core.Error{Code: http.StatusBadRequest}, false), http.StatusBadRequest)
}

// Unsubscribe keeps the status: the caller decides.
func (swallowingProbe) Unsubscribe(context.Context, string) op.Result[core.NoContent] {
	return probeFailed(http.StatusNotFound)
}

// The check of TestNoSwallowedStatus finds a method which hides the 404 or the
// 409 of the response, however it does so, and accepts one which keeps it.
func TestNoSwallowedStatus_FindsSwallow(t *testing.T) {
	probe := reflect.ValueOf(swallowingProbe{})
	for name, swallows := range map[string]bool{"Delete": true, "Create": true, "Unassign": true, "Assign": true, "Unsubscribe": false} {
		m, ok := probe.Type().MethodByName(name)
		require.True(t, ok, name)
		args, ok := statusProbeArgs(context.Background(), m)
		require.True(t, ok, name)
		res := probe.Method(m.Index).Call(args)[0]
		msgs := swallowedStatusResult(res, statusProbeStatus(name))
		if swallows {
			assert.NotEmpty(t, msgs, "%s hides the status", name)
		} else {
			assert.Empty(t, msgs, "%s keeps the status", name)
		}
	}
}

// The probe covers the verbs of rule R10 and no other method.
func TestNoSwallowedStatus_Verbs(t *testing.T) {
	cases := map[string]int{
		"Delete": 404, "DeleteBinary": 404, "Unassign": 404, "UnassignMany": 404, "Unsubscribe": 404,
		"Create": 409, "Assign": 409, "AssignRole": 409, "Subscribe": 409,
		"SubscribeStream": 0, "Get": 0, "List": 0, "Update": 0,
	}
	keys := make([]string, 0, len(cases))
	for k := range cases {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		assert.Equal(t, cases[k], statusProbeStatus(k), k)
	}
}

// swallowProbe is a method the probe can call.
type swallowProbe struct{}

func (swallowProbe) Delete(context.Context, string) (r struct{ Err error }) { return }

func TestNoSwallowedStatus_ProbeArgs(t *testing.T) {
	m, ok := reflect.TypeOf(swallowProbe{}).MethodByName("Delete")
	require.True(t, ok)
	args, ok := statusProbeArgs(context.Background(), m)
	require.True(t, ok)
	assert.Len(t, args, 2)
	assert.Equal(t, "1", args[1].String())
}

// dryRunProbeMethods are the methods which TestDryRunSendsNothing calls: the
// verbs which send one request for the reference they are given.
func dryRunProbeMethod(name string) bool {
	switch name {
	case "Get", "List", "Create", "Update", "Delete", "Assign", "Unassign", "Subscribe", "Unsubscribe":
		return true
	}
	return false
}

// dryRunExceptions lists the methods which send a request in a dry run on
// purpose (a lookup is a read, and the reported request holds its result),
// with the reason ("permanent: <why>"). An entry which matches nothing fails
// the test.
var dryRunExceptions = map[string]string{
	"trustedcertificates/certificateauthority.Service.Delete": "permanent: the fingerprint is looked up first, and the lookup is a read which is sent in a dry run so that the request is complete",
	"trustedcertificates/certificateauthority.Service.Update": "permanent: the fingerprint is looked up first, and the lookup is a read which is sent in a dry run so that the request is complete",
	"ui/applicationplugins.Service.Delete":                    "permanent: the application and the catalog of plugins are read first, in a dry run too, because the update is built from them",
	"ui/applicationplugins.Service.List":                      "permanent: the application and the catalog of plugins are read with a lookup context, so they are sent in a dry run",
	"ui/applicationplugins.Service.Update":                    "permanent: the application and the catalog of plugins are read first, in a dry run too, because the update is built from them",
}

// A dry run is pure: no request reaches the server, and a call which does not
// fail before it is a dry run (Skipped, DryRun true, a request, no data).
func TestDryRunSendsNothing(t *testing.T) {
	var requests atomic.Int64
	c := newShapeClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})
	ctx, cancel := context.WithTimeout(WithDryRun(context.Background(), true), 30*time.Second)
	defer cancel()

	called := 0
	problems := map[string][]string{}
	for _, svc := range statusProbeServices(c) {
		st := svc.Type()
		for i := 0; i < st.NumMethod(); i++ {
			m := st.Method(i)
			if !dryRunProbeMethod(m.Name) || m.Type.NumOut() != 1 || !isOpResult(m.Type.Out(0)) {
				continue
			}
			args, ok := statusProbeArgsBody(ctx, m, true)
			if !ok {
				continue
			}
			mkey := shapeKey(svc.Elem().Type(), m.Name)
			before := requests.Load()
			res := svc.Method(i).Call(args)[0]
			called++
			if n := requests.Load() - before; n != 0 {
				problems[mkey] = append(problems[mkey], fmt.Sprintf("sent %d request(s) in a dry run", n))
				continue
			}
			if !res.FieldByName("Err").IsNil() {
				continue // failed before a request was built (a missing body, ...)
			}
			if !res.FieldByName("DryRun").Bool() || fmt.Sprint(res.FieldByName("Status")) != "Skipped" {
				problems[mkey] = append(problems[mkey], fmt.Sprintf("DryRun %v, Status %v: want a skipped dry run", res.FieldByName("DryRun"), res.FieldByName("Status")))
			}
		}
	}
	assert.Greater(t, called, 100, "the probe must reach the verbs of the services")

	unlisted, stale, bad := checkExceptions(dryRunExceptions, problems)
	assert.Empty(t, unlisted, "methods which send a request or make a result up in a dry run")
	assert.Empty(t, stale, "dryRunExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "dryRunExceptions entries with a reason which is not allowed")
}
