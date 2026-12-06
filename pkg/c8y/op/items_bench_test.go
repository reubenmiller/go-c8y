package op_test

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

var benchSink int

// BenchmarkResultItems measures Result.Items over a three item collection.
// Items and Documents are //go:noinline (see pkg/c8y/internal/compilecost), so
// each call allocates its closure; the benchmark shows that this stays small
// next to an HTTP request.
func BenchmarkResultItems(b *testing.B) {
	r := op.OK(jsonmodels.NewAlarm([]byte(`[{"id":"1","text":"a"},{"id":"2","text":"b"},{"id":"3","text":"c"}]`)))
	b.ReportAllocs()
	for b.Loop() {
		for a, err := range r.Items() {
			if err == nil {
				benchSink += len(a.ID())
			}
		}
	}
}

// BenchmarkResultDocuments measures Result.Documents over a three item collection.
func BenchmarkResultDocuments(b *testing.B) {
	r := op.OK(jsonmodels.NewAlarm([]byte(`[{"id":"1","text":"a"},{"id":"2","text":"b"},{"id":"3","text":"c"}]`)))
	b.ReportAllocs()
	for b.Loop() {
		for d, err := range r.Documents() {
			if err == nil {
				benchSink += len(d.Raw())
			}
		}
	}
}
