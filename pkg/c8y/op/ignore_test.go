package op_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
)

func TestIgnoreNotFound(t *testing.T) {
	t.Run("a 404 response", func(t *testing.T) {
		r := op.WithHTTPStatus(op.Failed[core.NoContent](core.ErrNotFound("gone"), false), http.StatusNotFound)
		got := r.IgnoreNotFound()
		assert.NoError(t, got.Err)
		assert.Equal(t, op.StatusSkipped, got.Status)
		assert.Equal(t, http.StatusNotFound, got.HTTPStatus)
		assert.True(t, got.Idempotent)
		assert.Equal(t, 404, got.Meta["ignoredStatus"])
	})

	t.Run("a lookup error which is not found", func(t *testing.T) {
		lookup := core.NewNameNotFoundError("managed object", "gone", "managed object not found with name: gone")
		got := op.Failed[core.NoContent](lookup, false).IgnoreNotFound()
		assert.NoError(t, got.Err)
		assert.Equal(t, op.StatusSkipped, got.Status)
		assert.True(t, got.Idempotent)
	})

	t.Run("another error stays", func(t *testing.T) {
		boom := errors.New("boom")
		got := op.Failed[core.NoContent](boom, false).IgnoreNotFound()
		assert.ErrorIs(t, got.Err, boom)
		assert.Equal(t, op.StatusFailed, got.Status)

		forbidden := op.WithHTTPStatus(op.Failed[core.NoContent](&core.Error{Code: 403}, false), http.StatusForbidden)
		assert.Error(t, forbidden.IgnoreNotFound().Err)
	})

	t.Run("a success is unchanged", func(t *testing.T) {
		got := op.NoContent(core.NoContent{}).IgnoreNotFound()
		assert.Equal(t, op.StatusNoContent, got.Status)
	})
}

func TestIgnoreConflict(t *testing.T) {
	r := op.WithHTTPStatus(op.Failed[core.NoContent](&core.Error{Code: 409}, false), http.StatusConflict)
	got := r.IgnoreConflict()
	assert.NoError(t, got.Err)
	assert.Equal(t, op.StatusDuplicate, got.Status)
	assert.True(t, got.Idempotent)

	notFound := op.WithHTTPStatus(op.Failed[core.NoContent](core.ErrNotFound("x"), false), http.StatusNotFound)
	assert.Error(t, notFound.IgnoreConflict().Err)
}
