package namelookup

import (
	"context"
	"errors"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

func page() jsondoc.JSONDoc {
	return jsondoc.New([]byte(`[{"id":"1"},{"id":"2"}]`))
}

func TestPageSize(t *testing.T) {
	ctx := context.Background()
	if got := PageSize(ctx, types.NameLookupStrict); got != 2 {
		t.Errorf("strict: %d", got)
	}
	if got := PageSize(ctx, types.NameLookupFirstMatch); got != 1 {
		t.Errorf("first match: %d", got)
	}
	// the call wins over the client
	call := contexthelpers.WithNameLookup(ctx, types.NameLookupStrict)
	if got := PageSize(call, types.NameLookupFirstMatch); got != 2 {
		t.Errorf("call: %d", got)
	}
	// canned mock data lists the same items for any name: take the first
	mock := contexthelpers.WithMockResponses(ctx, true)
	if got := PageSize(mock, types.NameLookupStrict); got != 1 {
		t.Errorf("mock responses: %d", got)
	}
}

func TestFirst(t *testing.T) {
	ctx := context.Background()
	_, err := First(ctx, types.NameLookupStrict, "device", "dev01", page().Iter())
	var amb *core.AmbiguousError
	if !errors.As(err, &amb) || len(amb.Matches) != 2 {
		t.Fatalf("strict: want an ambiguous error with two ids, got %v", err)
	}
	// The page has two items and more objects may match, so the text claims no count.
	if want := `ambiguous device "dev01": matches more than one (1, 2)`; err.Error() != want {
		t.Errorf("text: got %q, want %q", err.Error(), want)
	}

	// A server which ignores the page size does not make a first-match lookup ambiguous.
	id, err := First(ctx, types.NameLookupFirstMatch, "device", "dev01", page().Iter())
	if err != nil || id != "1" {
		t.Errorf("first match: id=%q err=%v", id, err)
	}

	id, err = First(ctx, types.NameLookupStrict, "device", "dev01", jsondoc.New([]byte(`[]`)).Iter())
	if err != nil || id != "" {
		t.Errorf("empty: id=%q err=%v", id, err)
	}
}
