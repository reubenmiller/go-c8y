package contexthelpers

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

type nameLookupKey struct{}

// WithNameLookup returns a context with the name lookup mode of the call.
func WithNameLookup(ctx context.Context, mode types.NameLookup) context.Context {
	return context.WithValue(ctx, nameLookupKey{}, mode)
}

// NameLookup returns the name lookup mode of the call, or def (the mode of the
// client) when the context sets none.
func NameLookup(ctx context.Context, def types.NameLookup) types.NameLookup {
	if v, ok := ctx.Value(nameLookupKey{}).(types.NameLookup); ok {
		return v
	}
	return def
}
