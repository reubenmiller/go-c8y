package jsonmodels

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// A view prints its JSON document with fmt and logs it as JSON with slog.
func TestViewPrintsAsJSON(t *testing.T) {
	alarm := NewAlarm([]byte(`{"id":"1"}`))

	if got := fmt.Sprint(alarm); got != `{"id":"1"}` {
		t.Errorf("fmt.Sprint(alarm) = %q", got)
	}
	if got := fmt.Sprintf("%v", &alarm); got != `{"id":"1"}` {
		t.Errorf("%%v of a pointer = %q", got)
	}

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("m", slog.Any("alarm", alarm))
	if !strings.Contains(buf.String(), `"alarm":{"id":"1"}`) {
		t.Errorf("the JSON handler wrote %s", buf.String())
	}
}
