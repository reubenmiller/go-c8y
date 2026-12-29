package fakeserver

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

// A sub-path of a user must not change or delete the user itself.
func TestSubPathKeepsTheUser(t *testing.T) {
	fs := New(t)

	users := "/user/t12345/users"
	postJSON(t, fs, users, `{"userName":"alice"}`)
	mustStatus(t, fs, http.MethodDelete, users+"/alice/totpSecret/revoke", "", http.StatusNoContent)
	mustStatus(t, fs, http.MethodDelete, users+"/nobody/totpSecret/revoke", "", http.StatusNotFound)
	mustStatus(t, fs, http.MethodPut, users+"/alice/tfa", `{"firstName":"x"}`, http.StatusMethodNotAllowed)
	tfa := mustStatus(t, fs, http.MethodGet, users+"/alice/tfa", "", http.StatusOK)
	if got := jsonField(t, tfa, "tfaEnabled"); got != "false" {
		t.Errorf("tfaEnabled = %q, body %s", got, tfa)
	}
	mustStatus(t, fs, http.MethodPut, users+"/alice/unknown", `{"firstName":"x"}`, http.StatusNotFound)
	mustStatus(t, fs, http.MethodDelete, users+"/alice/unknown", "", http.StatusNotFound)
	alice := mustStatus(t, fs, http.MethodGet, users+"/alice", "", http.StatusOK)
	if got := jsonField(t, alice, "firstName"); got != "" {
		t.Errorf("firstName = %q, want the user unchanged", got)
	}

}

// Deleting an unknown sub-path of an object must not delete the object itself.
func TestSubPathKeepsTheObject(t *testing.T) {
	fs := New(t)

	// every case: create the object, delete a sub-path, the object is still there
	cases := []struct{ collection, body, sub string }{
		{"/user/t12345/groups", `{"name":"g1"}`, "/unknown"},
		{"/user/inventoryroles", `{"name":"r1"}`, "/unknown"},
		{"/inventory/managedObjects", `{"name":"d1"}`, "/unknown"},
		{"/application/applications", `{"name":"a1","type":"HOSTED","key":"a1-key"}`, "/authType"},
		{"/event/events", `{"type":"t"}`, "/unknown"},
		{"/devicecontrol/operations", `{}`, "/unknown"},
		{"/devicecontrol/bulkoperations", `{}`, "/unknown"},
		{"/retention/retentions", `{}`, "/unknown"},
		{"/tenant/loginOptions", `{"type":"OAUTH2"}`, "/unknown"},
		{"/tenant/tenants", `{"domain":"sub.example.com"}`, "/unknown"},
		{"/notification2/subscriptions", `{"context":"tenant","subscription":"s1"}`, "/unknown"},
	}
	for _, c := range cases {
		t.Run(c.collection, func(t *testing.T) {
			id := postJSON(t, fs, c.collection, c.body)
			if id == "" {
				t.Fatal("no id")
			}
			path := c.collection + "/" + id
			status, body := doRequest(t, fs, http.MethodDelete, path+c.sub, "", jsonAccept)
			if status != http.StatusNotFound {
				t.Errorf("DELETE %s: status=%d want 404 body=%s", path+c.sub, status, body)
			}
			mustStatus(t, fs, http.MethodGet, path, "", http.StatusOK)
		})
	}

	// removing the value of a tenant keeps the feature
	fs.Features.CreateWithID("f1", json.RawMessage(`{"key":"f1"}`))
	mustStatus(t, fs, http.MethodDelete, "/features/f1/by-tenant", "", http.StatusNoContent)
	mustStatus(t, fs, http.MethodDelete, "/features/f1/by-tenant/t12345", "", http.StatusNoContent)
	mustStatus(t, fs, http.MethodGet, "/features/f1", "", http.StatusOK)

	// an option is addressed by category and key
	option := "/tenant/options/cat/key"
	mustStatus(t, fs, http.MethodPut, option, `{"value":"v"}`, http.StatusOK)
	mustStatus(t, fs, http.MethodDelete, option+"/editable", "", http.StatusNotFound)
	mustStatus(t, fs, http.MethodPut, option+"/editable", `{"editable":false}`, http.StatusOK)
	mustStatus(t, fs, http.MethodGet, option, "", http.StatusOK)
}

func TestInventoryQueryNumbers(t *testing.T) {
	var items []json.RawMessage
	for _, doc := range []string{
		`{"id":"1","x":5,"s":"007"}`,
		`{"id":"2","x":0}`,
		`{"id":"3","x":1.0}`,
		`{"id":"4","x":1000.0}`,
		`{"id":"5","x":1.5}`,
		`{"id":"6","big":12345678901234567}`,
		`{"id":"7","big":12345678901234568}`,
	} {
		items = append(items, json.RawMessage(doc))
	}
	cases := map[string][]string{
		"x eq 5":                             {"1"},
		"x eq '5'":                           {"1"},
		"x gt 0":                             {"1", "3", "4", "5"},
		"x lt 1":                             {"2"},
		"x le 1":                             {"2", "3"},
		"x ge 1000":                          {"4"},
		"x eq 1":                             {"3"},
		"x eq 1e3":                           {"4"},
		"x eq 1.50":                          {"5"},
		"s eq 7":                             nil,
		"s eq '007'":                         {"1"},
		"big eq 12345678901234567":           {"6"},
		"big gt 12345678901234567":           {"7"},
		"missing lt 1":                       nil,
		"missing le 'z'":                     nil,
		"$filter=(x gt 0) $orderby=x desc":   {"4", "1", "5", "3"},
		"$filter=(x le 1000) $orderby=x asc": {"2", "3", "5", "1", "4"},
	}
	for query, want := range cases {
		got := ids(applyCQLOrderBy(applyCQLFilter(items, query), query))
		if len(got) == 0 {
			got = nil
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("applyCQLFilter(%q) = %v, want %v", query, got, want)
		}
	}
	if got := getJSONPath(items[5], "big"); got != "12345678901234567" {
		t.Errorf("getJSONPath(big) = %q", got)
	}
}
