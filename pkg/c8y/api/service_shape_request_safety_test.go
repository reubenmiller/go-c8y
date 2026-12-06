package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestZeroUploadOptions calls every service method whose options hold upload
// fields (core.UploadFileOptions or an io.Reader) with the zero value of the
// options. The method must not panic, must send no request and must return a
// failed result whose error matches core.ErrNoUploadSource, which is not
// retryable. Each call runs in a subprocess, so a panic fails the test and
// names the method instead of ending the run.
//
// uploadExceptions lists the methods which answer differently, with the reason.

// uploadException describes what a method does instead of failing with
// core.ErrNoUploadSource: it skips the upload on purpose ("skips"), or it fails
// with a validation error of its own before it looks at the file ("fails").
type uploadException struct {
	reason string
	// ownError is true when the method fails for another reason of its own;
	// false when it succeeds without the file.
	ownError bool
}

var uploadExceptions = map[string]uploadException{
	"dataprep.RuleService.Deploy":                       {"permanent: it fails with its own validation error (Package or Archive)", true},
	"inventory/managedobjects.Service.CreateWithBinary": {"permanent: an empty file means no upload, the managed object is created without a binary", false},
}

func init() {
	skips := map[string][]string{
		"repository/configuration.Service":             {"Create", "GetOrCreate", "Update", "Upsert"},
		"repository/firmware/firmwareitems.Service":    {"Create", "GetOrCreate", "Upsert"},
		"repository/firmware/firmwarepatches.Service":  {"Create", "GetOrCreate", "Upsert"},
		"repository/firmware/firmwareversions.Service": {"Create", "GetOrCreate", "Upsert"},
		"repository/software/softwareversions.Service": {"Create", "GetOrCreate", "Upsert"},
	}
	for svc, methods := range skips {
		for _, m := range methods {
			uploadExceptions[svc+"."+m] = uploadException{"permanent: an empty File means no upload (the item is saved without a binary)", false}
		}
	}
	for _, key := range []string{
		"repository/firmware/firmwarepatches.Service.CreatePatch",
		"repository/firmware/firmwareversions.Service.CreateVersion",
		"repository/firmware/firmwareversions.Service.DeleteAndCreate",
		"repository/software/softwareversions.Service.CreateVersion",
		"repository/software/softwareversions.Service.DeleteAndCreate",
	} {
		uploadExceptions[key] = uploadException{"permanent: it fails on the missing parent reference (its own validation error) before it looks at the file", true}
	}
}

// uploadMethodKeys returns <service key>.<Method> of the methods whose options
// hold upload fields.
func uploadMethodKeys(c *Client) (out []string) {
	for _, svc := range statusProbeServices(c) {
		st := svc.Type()
		for i := 0; i < st.NumMethod(); i++ {
			m := st.Method(i)
			if m.Type.NumOut() != 1 || !isOpResult(m.Type.Out(0)) {
				continue
			}
			for j := 1; j < m.Type.NumIn(); j++ {
				if in := m.Type.In(j); in.Kind() == reflect.Struct && needsUpload(in) {
					out = append(out, shapeKey(svc.Elem().Type(), m.Name))
					break
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// zeroUploadArgs builds the arguments of a call with the zero options.
func zeroUploadArgs(ctx context.Context, m reflect.Method) ([]reflect.Value, bool) {
	var args []reflect.Value
	for i := 1; i < m.Type.NumIn(); i++ {
		in := m.Type.In(i)
		switch {
		case in == ctxType:
			args = append(args, reflect.ValueOf(ctx))
		case isPlainString(in):
			args = append(args, reflect.ValueOf("1"))
		case in.Kind() == reflect.Struct:
			args = append(args, reflect.New(in).Elem())
		default:
			return nil, false
		}
	}
	return args, true
}

const zeroUploadEnv = "GOC8Y_ZERO_UPLOAD_METHOD"

func TestZeroUploadOptions(t *testing.T) {
	var requests atomic.Int64
	c := newShapeClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1","managedObjects":[]}`))
	})
	if target := os.Getenv(zeroUploadEnv); target != "" {
		// the subprocess: one call, one line of output
		for key, svc := range statusProbeServices(c) {
			st := svc.Type()
			for i := 0; i < st.NumMethod(); i++ {
				m := st.Method(i)
				if shapeKey(svc.Elem().Type(), m.Name) != target {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				args, ok := zeroUploadArgs(ctx, m)
				if !ok {
					fmt.Println("ZEROUPLOAD unsupported", key)
					return
				}
				res := svc.Method(i).Call(args)[0]
				err, _ := res.FieldByName("Err").Interface().(error)
				fmt.Printf("ZEROUPLOAD err=%t source=%t status=%v retryable=%v requests=%d\n",
					err != nil, errors.Is(err, core.ErrNoUploadSource), res.FieldByName("Status"), res.FieldByName("Retryable"), requests.Load())
				return
			}
		}
		fmt.Println("ZEROUPLOAD missing", target)
		return
	}

	keys := uploadMethodKeys(c)
	require.Greater(t, len(keys), 20, "the probe must find the upload methods")
	seen := map[string]bool{}
	var failures []string
	for _, key := range keys {
		cmd := exec.Command(os.Args[0], "-test.run=^TestZeroUploadOptions$")
		cmd.Env = append(os.Environ(), zeroUploadEnv+"="+key)
		out, runErr := cmd.CombinedOutput()
		line := ""
		for _, l := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(l, "ZEROUPLOAD ") {
				line = l
			}
		}
		if runErr != nil || line == "" {
			failures = append(failures, fmt.Sprintf("%s: the call panicked or ended the test (%v)", key, runErr))
			continue
		}
		got := strings.Fields(strings.TrimPrefix(line, "ZEROUPLOAD "))
		fields := map[string]string{}
		for _, f := range got {
			k, v, _ := strings.Cut(f, "=")
			fields[k] = v
		}
		reqs, _ := strconv.Atoi(fields["requests"])
		ex, excepted := uploadExceptions[key]
		seen[key] = true
		switch {
		case excepted && ex.ownError:
			if fields["err"] != "true" || fields["status"] != "Failed" || fields["retryable"] != "false" || fields["source"] == "true" {
				failures = append(failures, fmt.Sprintf("%s: listed as failing with its own error, got %s", key, line))
			}
		case excepted:
			if fields["err"] == "true" {
				failures = append(failures, fmt.Sprintf("%s: listed as skipping the upload, but it fails: %s", key, line))
			}
		case fields["source"] != "true" || fields["status"] != "Failed" || fields["retryable"] != "false" || reqs != 0:
			failures = append(failures, fmt.Sprintf("%s: want Failed with core.ErrNoUploadSource, not retryable, no request; got %s", key, line))
		}
	}
	assert.Empty(t, failures, "upload methods which do not fail cleanly without a source (check opt.Validate() first, or add an entry to uploadExceptions with a reason)")
	var stale []string
	for key, ex := range uploadExceptions {
		if !seen[key] {
			stale = append(stale, key)
		}
		assert.True(t, strings.HasPrefix(ex.reason, "permanent: "), "%s: the reason must start with %q", key, "permanent: ")
	}
	sort.Strings(stale)
	assert.Empty(t, stale, "uploadExceptions entries which match no method (delete them)")
}

// queryNameExceptions lists <service key>.<Method> of the methods which may send
// a query parameter named like a Go field, with the reason. It is empty.
var queryNameExceptions = map[string]string{}

// fillOptions gives every exported field of an options struct a marker value
// (strings, enums and named strings, ints, bools, slices, pointers and
// time.Time). names collects the Go names of the fields it filled.
func fillOptions(v reflect.Value, names map[string]bool) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		fv := v.Field(i)
		if !f.IsExported() || !fv.CanSet() {
			continue
		}
		if f.Anonymous && fv.Kind() == reflect.Struct {
			fillOptions(fv, names)
			continue
		}
		if fillValue(fv, "ZZ"+f.Name) {
			names[f.Name] = true
		}
	}
}

var queryTimeType = reflect.TypeOf(time.Time{})

// fillValue sets v to a value which carries marker where the kind allows it.
func fillValue(v reflect.Value, marker string) bool {
	switch v.Kind() {
	case reflect.String:
		v.SetString(marker)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(7)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(7)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Slice:
		e := reflect.New(v.Type().Elem()).Elem()
		if !fillValue(e, marker) {
			return false
		}
		v.Set(reflect.Append(reflect.MakeSlice(v.Type(), 0, 1), e))
	case reflect.Pointer:
		e := reflect.New(v.Type().Elem())
		if !fillValue(e.Elem(), marker) {
			return false
		}
		v.Set(e)
	case reflect.Struct:
		if v.Type() != queryTimeType {
			return false
		}
		v.Set(reflect.ValueOf(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
	default:
		return false
	}
	return true
}

// TestNoFieldNamesInQuery fills every field of the options of every service
// method with a marker, calls the method against a recording server and fails
// when a query key equals the Go name of an option field (the field has no url
// tag, so its name leaked). A secret, such as a password, must never be in the
// query string.
func TestNoFieldNamesInQuery(t *testing.T) {
	var mu sync.Mutex
	var queries []map[string][]string
	c := newShapeClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		queries = append(queries, r.URL.Query())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1","managedObjects":[]}`))
	})

	reached, probed := 0, 0
	hits := map[string][]string{}
	for _, svc := range statusProbeServices(c) {
		st := svc.Type()
		for i := 0; i < st.NumMethod(); i++ {
			m := st.Method(i)
			if m.Type.NumOut() != 1 || !isOpResult(m.Type.Out(0)) || m.Type.IsVariadic() ||
				strings.HasPrefix(m.Name, "Subscribe") || strings.HasPrefix(m.Name, "Realtime") {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			names := map[string]bool{}
			var args []reflect.Value
			ok := true
			for j := 1; j < m.Type.NumIn(); j++ {
				switch in := m.Type.In(j); {
				case in == ctxType:
					args = append(args, reflect.ValueOf(ctx))
				case isPlainString(in):
					args = append(args, reflect.ValueOf("1"))
				case in.Kind() == reflect.Struct:
					a := reflect.New(in).Elem()
					fillOptions(a, names)
					setUploadSource(a)
					args = append(args, a)
				default:
					ok = false
				}
			}
			if !ok {
				cancel()
				continue
			}
			probed++
			mu.Lock()
			queries = nil
			mu.Unlock()
			func() {
				defer cancel()
				defer func() { _ = recover() }()
				svc.Method(i).Call(args)
			}()
			mu.Lock()
			got := queries
			mu.Unlock()
			if len(got) > 0 {
				reached++
			}
			key := shapeKey(svc.Elem().Type(), m.Name)
			for _, q := range got {
				for k := range q {
					if names[k] {
						hits[key] = append(hits[key], fmt.Sprintf("query key %q is the Go name of an option field", k))
					}
				}
			}
		}
	}
	assert.Greater(t, probed, 300, "the probe must reach the methods with options")
	assert.Greater(t, reached, 200, "most of the probed methods must send a request")

	unlisted, stale, bad := checkExceptions(queryNameExceptions, hits)
	assert.Empty(t, unlisted, "methods which send an option field in the query string by its Go name (tag the field url:\"-\" or give it a url name)")
	assert.Empty(t, stale, "queryNameExceptions entries which match nothing (delete them)")
	assert.Empty(t, bad, "queryNameExceptions entries with a reason which is not allowed")
}
