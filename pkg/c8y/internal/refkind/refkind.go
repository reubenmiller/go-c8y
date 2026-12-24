// Package refkind resolves an "ext:" reference to an object of one kind. An
// external id says nothing about the object it belongs to, so the object is
// read and checked after the identity.
package refkind

import (
	"context"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// Scheme is the prefix of a reference by external id.
const Scheme = "ext"

// IsExternal reports whether the reference is an external id.
func IsExternal(ref string) bool { return strings.HasPrefix(ref, Scheme+":") }

// Kind is a kind of managed object, e.g. a device group.
type Kind struct {
	// Name is the singular noun used in error messages, e.g. "device group".
	Name string

	// Is reports whether the managed object is of the kind.
	Is func(mo jsonmodels.ManagedObject) bool
}

// HasFragment returns the kind of the managed objects which have a fragment.
func HasFragment(name, fragment string) Kind {
	return Kind{Name: name, Is: func(mo jsonmodels.ManagedObject) bool { return mo.Get(fragment).Exists() }}
}

// HasType returns the kind of the managed objects of a type.
func HasType(name, typ string) Kind {
	return Kind{Name: name, Is: func(mo jsonmodels.ManagedObject) bool { return mo.Type() == typ }}
}

// Resolve returns the id of the managed object of an "ext:" reference. An object
// of another kind is a [core.WrongKindError]. resolve looks the external id up and
// get reads the object.
//
// With mock responses (api.WithMockResponses) the kind is not checked: the
// canned object is the same for any id.
func Resolve(ctx context.Context, ref string, kind Kind,
	resolve func(ctx context.Context, ref string) (string, error),
	get func(ctx context.Context, id string) op.Result[jsonmodels.ManagedObject],
) (string, error) {
	id, err := resolve(ctx, ref)
	if err != nil || contexthelpers.IsMockResponses(ctx) {
		return id, err
	}
	found := get(ctx, id)
	if found.Err != nil {
		return "", found.Err
	}
	if !kind.Is(found.Data) {
		return "", &core.WrongKindError{Resource: kind.Name, Reference: ref, ID: id}
	}
	return id, nil
}
