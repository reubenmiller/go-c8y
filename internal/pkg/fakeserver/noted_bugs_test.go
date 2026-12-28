package fakeserver

import (
	"net/http"
	"strings"
	"testing"
)

func TestDuplicateExternalIDIsAConflict(t *testing.T) {
	fs := New(t)
	first := postJSON(t, fs, "/inventory/managedObjects", `{"name":"a"}`)
	second := postJSON(t, fs, "/inventory/managedObjects", `{"name":"b"}`)
	bind := func(mo, id string) int {
		status, _ := doRequest(t, fs, http.MethodPost, "/identity/globalIds/"+mo+"/externalIds", `{"type":"c8y_Serial","externalId":"`+id+`"}`, jsonAccept)
		return status
	}
	for _, tc := range []struct {
		mo, id string
		want   int
	}{{first, "x", http.StatusCreated}, {first, "x", http.StatusConflict}, {second, "x", http.StatusConflict}, {second, "y", http.StatusCreated}} {
		if got := bind(tc.mo, tc.id); got != tc.want {
			t.Errorf("bind %s to %s: got %d, want %d", tc.id, tc.mo, got, tc.want)
		}
	}
	if _, out := doRequest(t, fs, http.MethodGet, "/identity/externalIds/c8y_Serial/x", "", jsonAccept); !strings.Contains(out, `"id":"`+first+`"`) {
		t.Errorf("the external id moved: %s", out)
	}
}

func TestSupportedSeriesOfStoredMeasurements(t *testing.T) {
	fs := New(t)
	id := postJSON(t, fs, "/inventory/managedObjects", `{"name":"a"}`)
	other := postJSON(t, fs, "/inventory/managedObjects", `{"name":"b"}`)
	get := func(mo, kind string) string {
		_, out := doRequest(t, fs, http.MethodGet, "/inventory/managedObjects/"+mo+"/"+kind, "", jsonAccept)
		return strings.TrimSpace(out)
	}
	if got := get(id, "supportedSeries"); got != `{"c8y_SupportedSeries":[]}` {
		t.Errorf("without measurements: %s", got)
	}
	postJSON(t, fs, "/measurement/measurements", `{"source":{"id":"`+id+`"},"type":"t","time":"2026-01-01T00:00:00Z","c8y_Env":{"temp":{"value":1},"hum":{"value":2}},"c8y_T":{"T":{"value":3}}}`)
	for kind, want := range map[string]string{
		"supportedSeries":       `{"c8y_SupportedSeries":["c8y_Env.hum","c8y_Env.temp","c8y_T.T"]}`,
		"supportedMeasurements": `{"c8y_SupportedMeasurements":["c8y_Env","c8y_T"]}`,
	} {
		if got := get(id, kind); got != want {
			t.Errorf("%s: got %s, want %s", kind, got, want)
		}
		if got := get(other, kind); strings.Contains(got, "c8y_Env") {
			t.Errorf("%s of another object: %s", kind, got)
		}
	}
}
