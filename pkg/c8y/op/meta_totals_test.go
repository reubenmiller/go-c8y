package op

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMetaTotals_MissingIsNotZero(t *testing.T) {
	meta := Meta{"currentPage": int64(1), "pageSize": int64(5)}

	n, ok := meta.TotalElements()
	assert.False(t, ok)
	assert.Zero(t, n)
	n, ok = meta.TotalPages()
	assert.False(t, ok)
	assert.Zero(t, n)
	assert.Equal(t, int64(1), meta.CurrentPage())
	assert.Equal(t, int64(5), meta.PageSize())
}

func TestMetaTotals_ZeroIsKnown(t *testing.T) {
	meta := Meta{"totalPages": int64(0), "totalElements": int64(7)}

	n, ok := meta.TotalPages()
	assert.True(t, ok)
	assert.Zero(t, n)
	n, ok = meta.TotalElements()
	assert.True(t, ok)
	assert.Equal(t, int64(7), n)

	var none Meta
	_, ok = none.TotalElements()
	assert.False(t, ok)
}
