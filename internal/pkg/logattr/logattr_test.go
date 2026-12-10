package logattr

import (
	"bytes"
	"log/slog"
	"testing"
	"time"
)

func TestDuration_JSONAndTextHandlers(t *testing.T) {
	var js, tx bytes.Buffer
	slog.New(slog.NewJSONHandler(&js, nil)).Info("m", Duration("retryIn", time.Second))
	slog.New(slog.NewTextHandler(&tx, nil)).Info("m", Duration("retryIn", 1500*time.Millisecond))
	if !bytes.Contains(js.Bytes(), []byte(`"retryIn":"1s"`)) {
		t.Fatalf("json record = %s", js.String())
	}
	if !bytes.Contains(tx.Bytes(), []byte(`retryIn=1.5s`)) {
		t.Fatalf("text record = %s", tx.String())
	}
}
