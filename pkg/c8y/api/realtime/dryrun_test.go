package realtime

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/wsdial"
)

func TestDryRunLogsToClientLogger(t *testing.T) {
	var buf bytes.Buffer
	client := &Client{}
	client.SetLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	result, ok := DryRunStream[StreamData[jsondoc.JSONDoc]](context.Background(), client, wsdial.ErrDryRun, Alarms("1"))
	if !ok {
		t.Fatal("a dry-run error must give a dry-run result")
	}
	if result.Status != "Skipped" {
		t.Errorf("status = %q, want Skipped", result.Status)
	}
	if got := buf.String(); !strings.Contains(got, "DRY RUN subscribe") || !strings.Contains(got, "/alarms/1") {
		t.Errorf("the client logger did not get the dry-run line: %q", got)
	}

	buf.Reset()
	out := make(chan *Message)
	if _, ok := DryRunSubscribe(context.Background(), client, wsdial.ErrDryRun, out, Events("2")); !ok {
		t.Fatal("a dry-run error must give a dry-run result")
	}
	if got := buf.String(); !strings.Contains(got, "/events/2") {
		t.Errorf("the client logger did not get the dry-run line: %q", got)
	}

	// without a client the default logger is used
	if _, ok := DryRunStream[StreamData[jsondoc.JSONDoc]](context.Background(), nil, wsdial.ErrDryRun); !ok {
		t.Fatal("a dry-run error must give a dry-run result")
	}
}

// A dry-run subscribe is logged at Debug, with or without a dry-run handler.
func TestDryRunSubscribeLogsAtDebug(t *testing.T) {
	var info, debug bytes.Buffer
	client := &Client{}
	client.SetLogger(slog.New(slog.NewTextHandler(&info, nil)))
	_, ok := DryRunStream[StreamData[jsondoc.JSONDoc]](context.Background(), client, wsdial.ErrDryRun, Alarms("1"))
	if !ok {
		t.Fatal("a dry-run error must give a dry-run result")
	}
	if info.Len() != 0 {
		t.Errorf("an Info logger got %q", info.String())
	}

	client.SetLogger(slog.New(slog.NewJSONHandler(&debug, &slog.HandlerOptions{Level: slog.LevelDebug})))
	if _, ok := DryRunStream[StreamData[jsondoc.JSONDoc]](context.Background(), client, wsdial.ErrDryRun, Alarms("1")); !ok {
		t.Fatal("a dry-run error must give a dry-run result")
	}
	if got := debug.String(); !strings.Contains(got, `"level":"DEBUG","msg":"DRY RUN subscribe"`) {
		t.Errorf("record = %q", got)
	}
}
