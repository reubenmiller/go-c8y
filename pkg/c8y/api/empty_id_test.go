package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// emptyIDExceptions lists the methods which TestEmptyIDFailsBeforeRequest
// accepts although they take a string and send a request when it is empty,
// with the reason ("permanent: <why>"). An entry which matches nothing fails the
// test.
var emptyIDExceptions = map[string]string{
	"applications/versions.Service.CreateFromFile":        "permanent: the string is the path of a file, not an id; an empty path fails with the error of opening the file and nothing is sent",
	"applications.Service.Subscribe":                      "permanent: the string is the tenant id, the one path parameter the client fills (an empty value means the tenant of the credentials)",
	"microservices.Service.Subscribe":                     "permanent: the string is the tenant id, the one path parameter the client fills (an empty value means the tenant of the credentials)",
	"tenants.Service.GetTFA":                              "permanent: the string is the tenant id, the one path parameter the client fills (an empty value means the tenant of the credentials)",
	"tenants.Service.UpdateTFA":                           "permanent: the string is the tenant id, the one path parameter the client fills (an empty value means the tenant of the credentials)",
	"tenants.Service.ListApplicationReferences":           "permanent: the string is the tenant id, the one path parameter the client fills (an empty value means the tenant of the credentials)",
	"devices/registration.Service.CreateCredentials":      "permanent: the string is the id of the device in the request body, not a path segment",
	"microservices.Service.GetStatus":                     "permanent: the string is part of the type filter of the query (c8y_Application_<id>), not a path segment",
	"notification2.Service.UnsubscribeSubscriber":         "permanent: the string is the token, a query parameter of the request, not a path segment",
	"microservices.Service.Enable":                        "permanent: the string is the tenant id, the one path parameter the client fills (an empty value means the tenant of the credentials)",
	"users.Service.LogoutAllUsers":                        "permanent: the string is the tenant id, the one path parameter the client fills (an empty value means the tenant of the credentials)",
	"measurements.Service.Export":                         "permanent: the string is the Accept header (the export format), not a path segment",
	"datahub.Service.Query":                               "permanent: the string is the optional version query parameter (empty means the default version), not a path segment",
	"applications/currentapplication.Service.SetAuthType": "permanent: the string is the auth type of the request body, not a path segment",
	"users/currentuser.Service.SetRequiredAuthType":       "permanent: the string is the auth type of the request body, not a path segment",
	"devices/registration.Service.Register":               "permanent: the strings go into the CSV body of the bulk registration, not a path segment; an empty external id fails with its own error, a blank one is sent like any other value",
	"users/currentuser/totp.Service.VerifyCode":           "permanent: the string is the code of the request body, not a path segment",
}

// emptyIDProbeArgs builds the arguments of a call with value for every
// positional string and the zero value of each options struct.
func emptyIDProbeArgs(ctx context.Context, m reflect.Method, value string) (args []reflect.Value, strs int, ok bool) {
	mt := m.Type
	for i := 1; i < mt.NumIn(); i++ { // 0 is the receiver
		in := mt.In(i)
		if mt.IsVariadic() && i == mt.NumIn()-1 {
			in = in.Elem()
		}
		switch {
		case in == ctxType:
			args = append(args, reflect.ValueOf(ctx))
		case isPlainString(in):
			args = append(args, reflect.ValueOf(value))
			strs++
		case in.Kind() == reflect.Struct:
			a := reflect.New(in).Elem()
			setUploadSource(a)
			setProbeBody(a)
			args = append(args, a)
		default:
			return nil, 0, false
		}
	}
	return args, strs, true
}

// An empty or blank positional identity fails before a request is sent or
// reported to a dry-run handler (requirement "An empty path parameter fails
// before the request"). A method which takes a string and does not need it as
// an identity goes into emptyIDExceptions.
func TestEmptyIDFailsBeforeRequest(t *testing.T) {
	var requests, reported atomic.Int64
	c := newShapeClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})
	ctx, cancel := context.WithTimeout(WithDryRun(context.Background(), true), 60*time.Second)
	defer cancel()
	ctx = WithDryRunHandler(ctx, func(*http.Request) { reported.Add(1) })

	called := 0
	problems := map[string][]string{}
	for _, value := range []string{"", " "} {
		for _, svc := range statusProbeServices(c) {
			st := svc.Type()
			for i := 0; i < st.NumMethod(); i++ {
				m := st.Method(i)
				// every method with a result, not only the honesty verbs:
				// a Download or an Activate takes an id too
				if strings.HasPrefix(m.Name, "SubscribeStream") || m.Type.NumOut() != 1 || !isOpResult(m.Type.Out(0)) {
					continue
				}
				args, strs, ok := emptyIDProbeArgs(ctx, m, value)
				if !ok || strs == 0 {
					continue
				}
				mkey := shapeKey(svc.Elem().Type(), m.Name)
				sentBefore, reportedBefore := requests.Load(), reported.Load()
				res := svc.Method(i).Call(args)[0]
				called++
				err, _ := res.FieldByName("Err").Interface().(error)
				switch {
				case requests.Load() != sentBefore || reported.Load() != reportedBefore:
					problems[mkey] = append(problems[mkey], fmt.Sprintf("%q: sent or reported a request", value))
				case !errors.Is(err, core.ErrEmptyID) && honestyProbeMethod(m.Name):
					// outside the honesty verbs a method may fail before the
					// request with its own validation error (a file path, a
					// value of the body); sending nothing is what counts there
					problems[mkey] = append(problems[mkey], fmt.Sprintf("%q: Err %v is not core.ErrEmptyID", value, err))
				case !errors.Is(err, core.ErrEmptyID):
					// its own validation error: nothing more to check
				case fmt.Sprint(res.FieldByName("Status")) != string(op.StatusFailed):
					problems[mkey] = append(problems[mkey], fmt.Sprintf("%q: Status %v", value, res.FieldByName("Status")))
				case res.FieldByName("Retryable").Bool():
					problems[mkey] = append(problems[mkey], fmt.Sprintf("%q: Retryable", value))
				}
			}
		}
	}
	assert.Greater(t, called, 150, "the probe must reach the id-taking methods")

	unlisted, stale, bad := checkExceptions(emptyIDExceptions, problems)
	assert.Empty(t, unlisted, "methods which send a request or give another error for an empty id")
	assert.Empty(t, stale, "emptyIDExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "emptyIDExceptions entries with a reason which is not allowed")
}

func TestEmptyID_Scenarios(t *testing.T) {
	var requests, reported atomic.Int64
	c := newShapeClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})

	t.Run("delete with an empty id in a dry run", func(t *testing.T) {
		ctx := WithDryRunHandler(WithDryRun(context.Background(), true), func(*http.Request) { reported.Add(1) })
		result := c.Events.Delete(ctx, "", events.DeleteOptions{})
		assert.ErrorIs(t, result.Err, core.ErrEmptyID)
		assert.Equal(t, op.StatusFailed, result.Status)
		assert.False(t, result.Retryable)
		assert.Zero(t, reported.Load())
		assert.Zero(t, requests.Load())
	})

	t.Run("deferred execution reports nothing", func(t *testing.T) {
		before := reported.Load()
		ctx := WithDryRunHandler(WithDeferredExecution(context.Background(), true), func(*http.Request) { reported.Add(1) })
		result := c.Events.Delete(ctx, "", events.DeleteOptions{})
		assert.ErrorIs(t, result.Err, core.ErrEmptyID)
		assert.Equal(t, op.StatusFailed, result.Status)
		assert.Equal(t, before, reported.Load(), "the preview of a deferred call is not reported")
		assert.ErrorIs(t, result.Execute(context.Background()).Err, core.ErrEmptyID)
		assert.Zero(t, requests.Load())
	})

	t.Run("get with a blank id", func(t *testing.T) {
		result := c.Alarms.Get(context.Background(), " ", alarms.GetOptions{})
		require.Error(t, result.Err)
		assert.ErrorIs(t, result.Err, core.ErrEmptyID)
		assert.Zero(t, requests.Load())
	})

	t.Run("empty reference of a resolving service", func(t *testing.T) {
		result := c.ManagedObjects.Delete(context.Background(), "", managedobjects.DeleteOptions{})
		assert.ErrorIs(t, result.Err, core.ErrEmptyID)
		assert.Zero(t, requests.Load())
	})

	t.Run("an id still gets sent", func(t *testing.T) {
		result := c.Alarms.Get(context.Background(), "12", alarms.GetOptions{})
		require.NoError(t, result.Err)
		assert.EqualValues(t, 1, requests.Load())
	})
}
