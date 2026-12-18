package fakeserver

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestNotification2Matches(t *testing.T) {
	tests := []struct {
		name string
		sub  string
		api  string
		src  string
		want bool
	}{
		{"tenant with the api", `{"context":"tenant","subscriptionFilter":{"apis":["alarms"]}}`, "alarms", "7", true},
		{"tenant with another api", `{"context":"tenant","subscriptionFilter":{"apis":["events"]}}`, "alarms", "7", false},
		{"tenant with star", `{"context":"tenant","subscriptionFilter":{"apis":["*"]}}`, "operations", "7", true},
		{"tenant without a filter", `{"context":"tenant"}`, "alarms", "7", false},
		{"mo with the source", `{"context":"mo","source":{"id":"7"},"subscriptionFilter":{"apis":["alarms"]}}`, "alarms", "7", true},
		{"mo with another source", `{"context":"mo","source":{"id":"8"},"subscriptionFilter":{"apis":["alarms"]}}`, "alarms", "7", false},
		{"mo with an empty filter", `{"context":"mo","source":{"id":"7"}}`, "measurements", "7", true},
		{"mo with another api", `{"context":"mo","source":{"id":"7"},"subscriptionFilter":{"apis":["events"]}}`, "alarms", "7", false},
		{"the api name ignores the case", `{"context":"mo","source":{"id":"7"},"subscriptionFilter":{"apis":["managedObjects"]}}`, "managedobjects", "7", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := notification2Matches(json.RawMessage(tt.sub), tt.api, tt.src, "", nil); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// The forms of typeFilter that the platform accepted or refused (live check L1).
func TestParseTypeFilter_LiveForms(t *testing.T) {
	ok := map[string][]string{
		"":                              nil,
		"c8y_A":                         {"c8y_A"},
		"'c8y_A'":                       {"c8y_A"},
		"'c8y_A' or 'c8y_B'":            {"c8y_A", "c8y_B"},
		"c8y_A or c8y_B":                {"c8y_A", "c8y_B"},
		"'c8y_A' or 'c8y_B' or 'c8y_C'": {"c8y_A", "c8y_B", "c8y_C"},
		`"c8y_A" or "c8y_B"`:            {"c8y_A", "c8y_B"},
		"c8y_*":                         {"c8y_*"},
		"'c8y_A' OR 'c8y_B'":            {"c8y_A", "c8y_B"},
		"'type with space' or 'c8y_B'":  {"type with space", "c8y_B"},
	}
	for expr, want := range ok {
		got, valid := parseTypeFilter(expr)
		if !valid || !slices.Equal(got, want) {
			t.Errorf("%q: got %v, %v; want %v", expr, got, valid, want)
		}
	}
	for _, expr := range []string{"'c8y_A' and 'c8y_B'", "c8y_A and c8y_B", "'c8y_A' or", "'c8y_A' 'c8y_B'"} {
		if _, valid := parseTypeFilter(expr); valid {
			t.Errorf("%q should be refused", expr)
		}
	}
}

// The platform answers "and" with its own error type and message (L1 fact 5).
func TestNotification2_TypeFilterWithAndIsRefusedAsOnThePlatform(t *testing.T) {
	fs := New(t)
	device := postJSON(t, fs, "/inventory/managedObjects", `{"name":"d","c8y_IsDevice":{}}`)
	status, body := doRequest(t, fs, "POST", "/notification2/subscriptions",
		`{"context":"mo","subscription":"tfand","source":{"id":"`+device+`"},"subscriptionFilter":{"apis":["alarms"],"typeFilter":"'c8y_A' and 'c8y_B'"}}`, jsonAccept)
	if status != 422 {
		t.Fatalf("status = %d, want 422: %s", status, body)
	}
	var answer struct{ Error, Message string }
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Error != "reliable-notification/Invalid Data" || answer.Message != "Invalid typeFilter expression: Unsupported operator: and : Unsupported operator: and" {
		t.Errorf("answer = %+v, want the platform's error and message", answer)
	}
	errorType, _ := typeFilterRefusal("'c8y_A' 'c8y_B'")
	if errorType != "notification2/Invalid Data" {
		t.Errorf("an expression without and gets the fake's answer, got %q", errorType)
	}
}

func TestInvalidMeasurement(t *testing.T) {
	item := func(s string) json.RawMessage { return json.RawMessage(s) }
	valid := `{"source":{"id":"1"},"type":"t","time":"2026-01-01T00:00:00Z"}`
	if i, _ := invalidMeasurement([]json.RawMessage{item(valid), item(valid)}); i != -1 {
		t.Errorf("valid items: index %d", i)
	}
	if i, msg := invalidMeasurement([]json.RawMessage{item(valid), item(`{"source":{"id":"1"},"time":"x"}`)}); i != 1 || msg == "" {
		t.Errorf("missing type: index %d, message %q", i, msg)
	}
	if i, _ := invalidMeasurement([]json.RawMessage{item(`{"type":"t","time":"x"}`)}); i != 0 {
		t.Errorf("missing source: index %d", i)
	}
	if i, _ := invalidMeasurement([]json.RawMessage{item(`{"source":{"id":"1"},"type":"t"}`)}); i != 0 {
		t.Errorf("missing time: index %d", i)
	}
}

func TestMemberships_ForgetOnDelete(t *testing.T) {
	fs := New(t)
	group := postJSON(t, fs, "/user/t12345/groups", `{"name":"ops"}`)
	postJSON(t, fs, "/user/t12345/users", `{"userName":"alice","password":"Passw0rd!x"}`)
	self := fs.URL() + "/user/t12345/users/alice"
	postJSON(t, fs, "/user/t12345/groups/"+group+"/users", `{"user":{"self":"`+self+`"}}`)

	if status, _ := doRequest(t, fs, "DELETE", "/user/t12345/users/alice", "", jsonAccept); status != 204 {
		t.Fatalf("delete user: %d", status)
	}
	if got := len(fs.GroupMembers[group]); got != 0 {
		t.Errorf("a deleted user is still a member: %d", got)
	}
}
