package fakeserver

import (
	"net/http"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

// The answers are the ones of a real tenant (go-c8y-cli issue 130, 2026-12-29).
func TestUserGroupApplications(t *testing.T) {
	fs := New(t)
	first := postJSON(t, fs, "/application/applications", `{"name":"app1","type":"HOSTED","key":"k1"}`)
	second := postJSON(t, fs, "/application/applications", `{"name":"app2","type":"MICROSERVICE","key":"k2"}`)
	group := "/user/t12345/groups/" + postJSON(t, fs, "/user/t12345/groups", `{"name":"g1"}`)

	names := func() string {
		t.Helper()
		applications := gjson.Get(mustStatus(t, fs, http.MethodGet, group, "", http.StatusOK), "applications")
		if !applications.IsArray() {
			t.Fatalf("applications = %s, want a list", applications.Raw)
		}
		var out []string
		for _, app := range applications.Array() {
			out = append(out, app.Get("name").String())
		}
		return strings.Join(out, ",")
	}
	expect := func(want string) {
		t.Helper()
		if got := names(); got != want {
			t.Errorf("applications = %q, want %q", got, want)
		}
	}
	reference := func(id, kind string) string { return `{"id":"` + id + `","type":"` + kind + `"}` }
	put := func(applications string, status int) {
		t.Helper()
		mustStatus(t, fs, http.MethodPut, group, `{"name":"g1"`+applications+`}`, status)
	}

	expect("")
	put(`,"applications":[`+reference(first, "HOSTED")+`]`, http.StatusOK)
	expect("app1")
	// the type is needed, but it is not compared
	put(`,"applications":[`+reference(second, "HOSTED")+`]`, http.StatusOK)
	expect("app2")
	put(`,"applications":[{"id":"`+first+`"}]`, http.StatusInternalServerError)
	// the refused request has replaced the list up to the unknown application
	put(`,"applications":[`+reference(first, "HOSTED")+`,`+reference("999999", "HOSTED")+`,`+reference(second, "HOSTED")+`]`, http.StatusUnprocessableEntity)
	expect("app1")
	put(`,"description":"new"`, http.StatusOK)
	expect("")
}
