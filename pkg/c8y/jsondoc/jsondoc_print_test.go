package jsondoc

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestJSONDocString(t *testing.T) {
	d := New([]byte(`{"id":"1"}`))
	if got := d.String(); got != `{"id":"1"}` {
		t.Fatalf("String() = %q", got)
	}
	if got := fmt.Sprint(d); got != `{"id":"1"}` {
		t.Fatalf("fmt.Sprint = %q", got)
	}
	if got := fmt.Sprintf("%v", Facade{JSONDoc: d}); got != `{"id":"1"}` {
		t.Fatalf("%%v of an embedding value = %q", got)
	}
	if got := (JSONDoc{}).String(); got != "" {
		t.Fatalf("an empty document prints %q", got)
	}
}

func TestJSONDocLogValue(t *testing.T) {
	d := New([]byte(`{"id":"1"}`))

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("m", "doc", d)
	if !strings.Contains(buf.String(), `"doc":{"id":"1"}`) {
		t.Fatalf("JSON handler wrote %s", buf.String())
	}

	buf.Reset()
	slog.New(slog.NewTextHandler(&buf, nil)).Info("m", "doc", d)
	if !strings.Contains(buf.String(), `doc="{\"id\":\"1\"}"`) {
		t.Fatalf("text handler wrote %s", buf.String())
	}

	buf.Reset()
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("m", "doc", JSONDoc{})
	if !strings.Contains(buf.String(), `"doc":""`) {
		t.Fatalf("an empty document wrote %s", buf.String())
	}
}
