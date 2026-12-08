package api

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/bulkoperations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Rules B6 and B8 of docs/API_DESIGN.md: a result which failed carries an
// error and the Failed status, a result which failed before a request was sent
// is retryable only when the error is temporary, and a hand-built failure is
// built with op.Failed or op.FailedWithStatus.

// honestyVerbs are the method name prefixes which the honesty probes call:
// every service method which reads, creates, changes or removes a resource.
var honestyVerbs = []string{"Get", "List", "Create", "Update", "Delete", "Assign", "Unassign", "Subscribe", "Unsubscribe"}

func honestyProbeMethod(name string) bool {
	if strings.HasPrefix(name, "SubscribeStream") {
		return false
	}
	for _, v := range honestyVerbs {
		if strings.HasPrefix(name, v) {
			return true
		}
	}
	return false
}

// newHonestyClient returns a client for base which sends each request once.
func newHonestyClient(t *testing.T, base string) *Client {
	t.Helper()
	return mustNewClient(ClientOptions{
		BaseURL: base,
		Retry:   &RetryOptions{Count: RetryNone},
		Auth: authentication.AuthOptions{
			Tenant: "t100", Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
}

// probeHonesty calls every probed service method of c with zero options and
// passes each result (an op.Result value) to check, with the shape key of the
// method.
func probeHonesty(t *testing.T, c *Client, check func(mkey string, res reflect.Value)) (called int) {
	t.Helper()
	for _, svc := range statusProbeServices(c) {
		st := svc.Type()
		for i := 0; i < st.NumMethod(); i++ {
			m := st.Method(i)
			if !honestyProbeMethod(m.Name) || m.Type.NumOut() != 1 || !isOpResult(m.Type.Out(0)) {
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
						t.Errorf("%s panicked: %v", mkey, r)
					}
				}()
				res := svc.Method(i).Call(args)[0]
				called++
				check(mkey, res)
			}()
		}
	}
	return called
}

// honestyStatusServer answers every request with status.
func honestyStatusServer(t *testing.T, status int) *Client {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"error":"probe/status","message":"status %d"}`, status)
	}))
	t.Cleanup(ts.Close)
	return newHonestyClient(t, ts.URL)
}

// honestyUnreachableClient returns a client whose server refuses connections.
func honestyUnreachableClient(t *testing.T) *Client {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())
	return newHonestyClient(t, "http://"+addr)
}

// B8: Err and Status agree, in both directions, and the opt-ins of the caller
// leave Skipped or Duplicate.
func TestResultStatusAgreesWithErr(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusConflict, http.StatusInternalServerError} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			c := honestyStatusServer(t, status)
			var bad []string
			called := probeHonesty(t, c, func(mkey string, res reflect.Value) {
				bad = append(bad, resultStatusViolations(mkey, res, status)...)
			})
			assert.Greater(t, called, 100, "the probe must reach the service methods")
			sort.Strings(bad)
			assert.Empty(t, bad)
		})
	}
}

// resultStatusViolations checks one result of a call against a server which
// answered status to everything.
func resultStatusViolations(mkey string, res reflect.Value, status int) []string {
	var msgs []string
	errNil := res.FieldByName("Err").IsNil()
	st := fmt.Sprint(res.FieldByName("Status"))
	switch {
	case !errNil && st != string(op.StatusFailed) && st != string(op.StatusPartial):
		msgs = append(msgs, fmt.Sprintf("%s: Err %v with Status %s", mkey, res.FieldByName("Err"), st))
	case errNil && st == string(op.StatusFailed):
		msgs = append(msgs, fmt.Sprintf("%s: Status Failed without an error", mkey))
	}
	// the opt-ins of the caller: IgnoreNotFound and IgnoreConflict are methods
	// (op.IgnoreStatusCodes is a generic function, which reflection cannot call;
	// TestIgnoreStatusCodesStatus covers it)
	optIn := map[int]string{http.StatusNotFound: "IgnoreNotFound", http.StatusConflict: "IgnoreConflict"}[status]
	if !errNil && optIn != "" && int(res.FieldByName("HTTPStatus").Int()) == status {
		want := op.StatusSkipped
		if status == http.StatusConflict {
			want = op.StatusDuplicate
		}
		ignored := res.MethodByName(optIn).Call(nil)[0]
		if got := fmt.Sprint(ignored.FieldByName("Status")); !ignored.FieldByName("Err").IsNil() || got != string(want) || !ignored.FieldByName("Idempotent").Bool() {
			msgs = append(msgs, fmt.Sprintf("%s: %s gave Status %s, Err %v, Idempotent %v", mkey, optIn, got, ignored.FieldByName("Err"), ignored.FieldByName("Idempotent")))
		}
	}
	return msgs
}

// B6: a failure without an HTTP status is retryable when the error is
// temporary, over the probes of all servers and a server which is not there.
func TestRetryableMatchesIsTemporary(t *testing.T) {
	clients := map[string]*Client{
		"unreachable": honestyUnreachableClient(t),
		"404":         honestyStatusServer(t, http.StatusNotFound),
		"409":         honestyStatusServer(t, http.StatusConflict),
		"500":         honestyStatusServer(t, http.StatusInternalServerError),
	}
	for name, c := range clients {
		t.Run(name, func(t *testing.T) {
			var bad []string
			sawFailure := 0
			probeHonesty(t, c, func(mkey string, res reflect.Value) {
				err, _ := res.FieldByName("Err").Interface().(error)
				if err == nil || res.FieldByName("HTTPStatus").Int() != 0 {
					return
				}
				sawFailure++
				if got, want := res.FieldByName("Retryable").Bool(), core.IsTemporary(err); got != want {
					bad = append(bad, fmt.Sprintf("%s: Retryable %v, IsTemporary(%v) %v", mkey, got, err, want))
				}
			})
			sort.Strings(bad)
			assert.Empty(t, bad)
			if name == "unreachable" {
				assert.Positive(t, sawFailure, "the unreachable server must give failures without an HTTP status")
			}
		})
	}
}

// failureOutcome is what the B6 tests check of a failed result.
type failureOutcome struct {
	err       error
	status    op.Status
	retryable bool
}

func outcomeOf[T any](r op.Result[T]) failureOutcome {
	return failureOutcome{err: r.Err, status: r.Status, retryable: r.Retryable}
}

// B6: a body which does not marshal fails before a request is sent and is
// not retryable, on every create path.
func TestCreateMarshalFailureIsNotRetryable(t *testing.T) {
	var requests atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	t.Cleanup(ts.Close)
	c := newHonestyClient(t, ts.URL)
	ctx := context.Background()
	inf := []model.Fragment{model.Frag("c8y_X", math.Inf(1))}

	results := map[string]failureOutcome{}
	r1 := c.Operations.Create(ctx, operations.CreateOptions{DeviceID: "1", Description: "d", Fragments: inf})
	results["operations fragments"] = outcomeOf(r1)
	r2 := c.Operations.Create(ctx, operations.CreateOptions{DeviceID: "1", Description: "d", Body: map[string]any{"x": math.Inf(1)}})
	results["operations body"] = outcomeOf(r2)
	r3 := c.Operations.Update(ctx, "1", operations.UpdateOptions{Status: "FAILED", Fragments: inf})
	results["operations update"] = outcomeOf(r3)
	r4 := c.Events.Create(ctx, events.CreateOptions{Source: "1", Type: "t", Text: "x", Fragments: inf})
	results["events fragments"] = outcomeOf(r4)
	r5 := c.Events.Create(ctx, events.CreateOptions{Source: "1", Type: "t", Text: "x", Body: map[string]any{"x": math.Inf(1)}})
	results["events body"] = outcomeOf(r5)
	r6 := c.Alarms.Create(ctx, alarms.CreateOptions{Source: "1", Type: "t", Text: "x", Fragments: inf})
	results["alarms fragments"] = outcomeOf(r6)
	r7 := c.Alarms.Create(ctx, alarms.CreateOptions{Source: "1", Type: "t", Text: "x", Body: map[string]any{"x": math.Inf(1)}})
	results["alarms body"] = outcomeOf(r7)
	r8 := c.Measurements.Create(ctx, measurements.CreateOptions{Source: "1", Type: "t", Fragments: inf})
	results["measurements fragments"] = outcomeOf(r8)
	r9 := c.Measurements.Create(ctx, measurements.CreateOptions{Source: "1", Type: "t", Body: map[string]any{"x": math.Inf(1)}})
	results["measurements body"] = outcomeOf(r9)

	for name, r := range results {
		assert.Error(t, r.err, name)
		assert.Equal(t, op.StatusFailed, r.status, name)
		assert.False(t, r.retryable, name)
	}
	assert.Zero(t, requests.Load(), "a body which does not marshal is not sent")
}

// B6: a reference which is looked up by name (a device, an application, an
// agent) and the lookup fails with a 503 or on the network is retryable; one
// which is not found or not allowed is not. A status of 0 is a server which
// refuses connections.
func TestResolverFailureRetryable(t *testing.T) {
	for _, tc := range []struct {
		status    int
		retryable bool
	}{{http.StatusServiceUnavailable, true}, {0, true}, {http.StatusNotFound, false}, {http.StatusForbidden, false}} {
		var c *Client
		if tc.status == 0 {
			c = honestyUnreachableClient(t)
		} else {
			c = honestyStatusServer(t, tc.status)
		}
		ctx := context.Background()
		results := map[string]failureOutcome{}
		res := c.Operations.Create(ctx, operations.CreateOptions{DeviceID: "name:dev1", Description: "d", Fragments: []model.Fragment{model.Frag("c8y_X", map[string]any{})}})
		results["operations create"] = outcomeOf(res)
		app := c.Applications.Get(ctx, "name:app1", applications.GetOptions{})
		results["applications get"] = outcomeOf(app)
		agent := c.Agents.Get(ctx, "name:agent1", agents.GetOptions{})
		results["agents get"] = outcomeOf(agent)
		// A reference inside a body (bodydoc.Build, ResolveBodyRefs) follows
		// the same rule as the reference of a typed field.
		opBody := c.Operations.Create(ctx, operations.CreateOptions{Body: map[string]any{"deviceId": "name:dev1", "description": "d", "c8y_X": map[string]any{}}})
		results["operations create body"] = outcomeOf(opBody)
		srcBody := func() map[string]any { return map[string]any{"source": map[string]any{"id": "name:dev1"}} }
		results["alarms create body"] = outcomeOf(c.Alarms.Create(ctx, alarms.CreateOptions{Body: srcBody()}))
		results["events create body"] = outcomeOf(c.Events.Create(ctx, events.CreateOptions{Body: srcBody()}))
		results["measurements create body"] = outcomeOf(c.Measurements.Create(ctx, measurements.CreateOptions{Body: srcBody()}))
		bulk := c.BulkOperations.Create(ctx, bulkoperations.CreateOptions{Body: map[string]any{"groupId": "name:grp1"}})
		results["bulkoperations create body"] = outcomeOf(bulk)
		sub := c.Notification2.Create(ctx, notification2.CreateOptions{Body: map[string]any{"source": map[string]any{"id": "name:dev1"}}})
		results["notification2 create body"] = outcomeOf(sub)
		reg := c.Devices.Registration.Create(ctx, registration.CreateOptions{Body: map[string]any{"groupId": "name:grp1"}})
		results["registration create body"] = outcomeOf(reg)
		for name, r := range results {
			require.Error(t, r.err, "%s, lookup answered %d", name, tc.status)
			assert.Equal(t, op.StatusFailed, r.status, "%s, lookup answered %d", name, tc.status)
			assert.Equal(t, tc.retryable, r.retryable, "%s, lookup answered %d", name, tc.status)
		}
	}
}

// B8: a tenant without a certificate authority gives a 404 which reads like
// one: the Failed status and the HTTP status of the error.
func TestCertificateAuthorityMissing(t *testing.T) {
	c := newHonestyClient(t, func() string {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"certificates":[],"statistics":{"currentPage":1,"pageSize":5}}`))
		}))
		t.Cleanup(ts.Close)
		return ts.URL
	}())
	ctx := context.Background()

	got := c.TrustedCertificates.CertificateAuthority.Get(ctx, certificateauthority.GetOptions{})
	assert.True(t, IsNotFound(got.Err))
	assert.Equal(t, http.StatusNotFound, got.HTTPStatus)
	assert.Equal(t, op.StatusFailed, got.Status)
	assert.False(t, got.Retryable)
	assert.Equal(t, 1, got.Attempts, "the attempts of the list call")

	del := c.TrustedCertificates.CertificateAuthority.Delete(ctx, certificateauthority.DeleteOptions{})
	assert.True(t, IsNotFound(del.Err))
	assert.Equal(t, http.StatusNotFound, del.HTTPStatus)
	assert.Equal(t, op.StatusFailed, del.Status)
	assert.Equal(t, 1, del.Attempts)

	ignored := del.IgnoreNotFound()
	assert.NoError(t, ignored.Err)
	assert.Equal(t, op.StatusSkipped, ignored.Status)
}

// B8: IgnoreStatusCodes sets the status like IgnoreNotFound and
// IgnoreConflict do.
func TestIgnoreStatusCodesStatus(t *testing.T) {
	failed := func(code int) op.Result[core.NoContent] {
		return op.FailedWithStatus[core.NoContent](&core.Error{Code: code}, code, false)
	}
	for _, tc := range []struct {
		code int
		want op.Status
	}{{http.StatusUnprocessableEntity, op.StatusSkipped}, {http.StatusConflict, op.StatusDuplicate}, {http.StatusNotFound, op.StatusSkipped}} {
		res := op.IgnoreStatusCodes(failed(tc.code), tc.code)
		assert.NoError(t, res.Err, tc.code)
		assert.Equal(t, tc.want, res.Status, tc.code)
		assert.True(t, res.Idempotent, tc.code)
		assert.Equal(t, tc.code, res.HTTPStatus, tc.code)
		assert.True(t, op.IsSuccess(res) || tc.want == op.StatusDuplicate, tc.code)
	}

	// a status which is not in the list leaves the failure as it is
	res := op.IgnoreStatusCodes(failed(http.StatusInternalServerError), http.StatusUnprocessableEntity)
	assert.Error(t, res.Err)
	assert.Equal(t, op.StatusFailed, res.Status)
	assert.False(t, res.Idempotent)
}

func TestFailedWithStatus(t *testing.T) {
	err := &core.Error{Code: http.StatusNotFound}
	res := op.FailedWithStatus[core.NoContent](err, http.StatusNotFound, false)
	assert.Equal(t, err, res.Err)
	assert.Equal(t, http.StatusNotFound, res.HTTPStatus)
	assert.Equal(t, op.StatusFailed, res.Status)
	assert.False(t, res.Retryable)
	assert.True(t, op.FailedWithStatus[core.NoContent](err, 503, true).Retryable)
}

// honestyRuleViolations returns file:line of the non-test code under root
// (outside package op) which passes a literal true as the retryable argument
// of op.Failed, passes a literal false for the error of a lookup, or builds an
// op.Result literal with an Err field.
func honestyRuleViolations(t *testing.T, root string) (literalTrue, lookupFalse, handBuilt []string) {
	t.Helper()
	opDir := filepath.ToSlash(filepath.Join(root, "c8y", "op"))
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(path)
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasPrefix(slash, opDir+"/") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		literalTrue = append(literalTrue, literalTrueFailed(fset, f)...)
		lookupFalse = append(lookupFalse, lookupFailedNotRetryable(fset, f)...)
		handBuilt = append(handBuilt, handBuiltResults(fset, f)...)
		return nil
	})
	require.NoError(t, err)
	return literalTrue, lookupFalse, handBuilt
}

// isOpIdent reports whether e is op.<name> or op.<name>[T].
func isOpIdent(e ast.Expr, name string) bool {
	switch x := e.(type) {
	case *ast.IndexExpr:
		return isOpIdent(x.X, name)
	case *ast.IndexListExpr:
		return isOpIdent(x.X, name)
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		return ok && id.Name == "op" && x.Sel.Name == name
	}
	return false
}

func literalTrueFailed(fset *token.FileSet, f *ast.File) (out []string) {
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 || !isOpIdent(call.Fun, "Failed") {
			return true
		}
		if id, ok := call.Args[1].(*ast.Ident); ok && id.Name == "true" {
			out = append(out, fset.Position(call.Pos()).String())
		}
		return true
	})
	return out
}

// lookupFailedNotRetryable finds op.Failed(err, false) where err was last
// assigned from a call whose name starts with Resolve or resolve (a lookup,
// which can fail on the network or with a 5xx response), ResolveBodyRefs
// included (design D6 of followup-fixes, note of PR 5d2).
func lookupFailedNotRetryable(fset *token.FileSet, f *ast.File) (out []string) {
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		assignedFrom := map[string]string{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if len(x.Rhs) == 1 {
					for _, l := range x.Lhs {
						if id, ok := l.(*ast.Ident); ok {
							assignedFrom[id.Name] = calleeName(x.Rhs[0])
						}
					}
				}
			case *ast.CallExpr:
				if len(x.Args) != 2 || !isOpIdent(x.Fun, "Failed") {
					return true
				}
				errID, ok1 := x.Args[0].(*ast.Ident)
				lit, ok2 := x.Args[1].(*ast.Ident)
				if !ok1 || !ok2 || lit.Name != "false" {
					return true
				}
				if callee := assignedFrom[errID.Name]; strings.HasPrefix(strings.ToLower(callee), "resolve") {
					out = append(out, fset.Position(x.Pos()).String())
				}
			}
			return true
		})
	}
	return out
}

// calleeName returns the name of the function or method e calls, or "".
func calleeName(e ast.Expr) string {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return ""
	}
	fun := call.Fun
	if ix, ok := fun.(*ast.IndexExpr); ok {
		fun = ix.X
	}
	switch x := fun.(type) {
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.Ident:
		return x.Name
	}
	return ""
}

func handBuiltResults(fset *token.FileSet, f *ast.File) (out []string) {
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok || !isOpIdent(lit.Type, "Result") {
			return true
		}
		for _, e := range lit.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Err" {
					out = append(out, fset.Position(lit.Pos()).String())
				}
			}
		}
		return true
	})
	return out
}

func TestAPISurfaceRules_FailedResults(t *testing.T) {
	literalTrue, lookupFalse, handBuilt := honestyRuleViolations(t, "../..")
	assert.Empty(t, literalTrue, "op.Failed(err, true): use httpcore.FailedBefore(err) after a lookup or upload, op.Failed(err, false) after a marshal or merge")
	assert.Empty(t, lookupFalse, "op.Failed(err, false) after a lookup: use httpcore.FailedBefore(err)")
	assert.Empty(t, handBuilt, "op.Result{Err: ...}: use op.Failed or op.FailedWithStatus")
}

func TestAPISurfaceRules_FindsFailedResults(t *testing.T) {
	parse := func(src string) (*token.FileSet, *ast.File) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "x.go", "package x\n"+src, 0)
		require.NoError(t, err)
		return fset, f
	}
	fset, f := parse("func a() { _ = op.Failed[T](err, true); _ = op.Failed(err, true) }")
	assert.Len(t, literalTrueFailed(fset, f), 2)
	fset, f = parse("func a() { _ = op.Failed[T](err, false); _ = op.Failed(err, retryable); _ = httpcore.FailedBefore[T](err) }")
	assert.Empty(t, literalTrueFailed(fset, f))

	fset, f = parse("func a() { id, err := s.ResolveID(ctx, ref, nil); if err != nil { return op.Failed[T](err, false) } }\nfunc b() { _, err := resolve(ctx, ref); _ = op.Failed(err, false) }")
	assert.Len(t, lookupFailedNotRetryable(fset, f), 2)
	fset, f = parse("func a() { _, err := s.ResolveID(ctx, ref, nil); _ = httpcore.FailedBefore[T](err); b, err := json.Marshal(v); _ = op.Failed[T](err, false) }")
	assert.Empty(t, lookupFailedNotRetryable(fset, f))
	fset, f = parse("func c() { _, err := s.ResolveBodyRefs(ctx, b); _ = op.Failed[T](err, false) }")
	assert.Len(t, lookupFailedNotRetryable(fset, f), 1)

	fset, f = parse("func a() { _ = op.Result[T]{Err: err}; _ = op.Result[T]{Data: d, Err: err} }")
	assert.Len(t, handBuiltResults(fset, f), 2)
	fset, f = parse("func a() { _ = op.Result[T]{Request: r}; _ = op.Result[T]{} }")
	assert.Empty(t, handBuiltResults(fset, f))
}
