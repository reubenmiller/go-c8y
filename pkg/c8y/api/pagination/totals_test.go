package pagination

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
)

// The totals are unknown before the first page and for an iterator which has
// no server behind it.
func TestIteratorTotals_UnknownBeforeThePreview(t *testing.T) {
	it := Paginate(context.Background(), PaginationOptions{}, twoPageFetch(),
		func(b []byte) string { return string(b) })

	n, ok := it.TotalCount()
	assert.False(t, ok)
	assert.Zero(t, n)
	n, ok = it.TotalPages()
	assert.False(t, ok)
	assert.Zero(t, n)

	plain := NewIterator(func(yield func(string, error) bool) { yield("a", nil) })
	_, ok = plain.TotalCount()
	assert.False(t, ok)
	_, ok = plain.TotalPages()
	assert.False(t, ok)

	failed := NewErrorIterator[string](assert.AnError)
	_, ok = failed.TotalCount()
	assert.False(t, ok)
}

func TestIteratorTotals_KnownAfterThePreview(t *testing.T) {
	it := Paginate(context.Background(), PaginationOptions{}, twoPageFetch(),
		func(b []byte) string { return string(b) })
	assert.NoError(t, it.Preview())

	n, ok := it.TotalCount()
	assert.True(t, ok)
	assert.Equal(t, int64(3), n)
	pages, ok := it.TotalPages()
	assert.True(t, ok)
	assert.Equal(t, int64(2), pages)
}

// A page without a total leaves it unknown, a total of zero is known.
func TestIteratorTotals_MissingIsNotZero(t *testing.T) {
	noTotals := func(PaginationOptions) op.Result[fakeCollection] {
		return op.WithMeta(op.OK(fakeCollection{}), "currentPage", int64(1))
	}
	it := Paginate(context.Background(), PaginationOptions{}, noTotals, func(b []byte) string { return string(b) })
	assert.NoError(t, it.Preview())
	_, ok := it.TotalCount()
	assert.False(t, ok)
	_, ok = it.TotalPages()
	assert.False(t, ok)

	zero := func(PaginationOptions) op.Result[fakeCollection] {
		return op.WithMeta(op.WithMeta(op.OK(fakeCollection{}), "totalElements", int64(0)), "totalPages", int64(0))
	}
	it = Paginate(context.Background(), PaginationOptions{}, zero, func(b []byte) string { return string(b) })
	assert.NoError(t, it.Preview())
	n, ok := it.TotalCount()
	assert.True(t, ok)
	assert.Zero(t, n)
	n, ok = it.TotalPages()
	assert.True(t, ok)
	assert.Zero(t, n)
}
