// Package lookup holds the reference resolution shared by the services whose
// resources are stored as managed objects: agents, device groups, smart groups
// and device profiles. Each of them resolves "name:<name>" and "query:<q>"
// references with an inventory query scoped to its own kind of managed object.
package lookup

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refkind"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// Item is a resource with an id and a name.
type Item interface {
	ID() string
	Name() string
}

// Scoped describes how the references of one managed-object backed resource
// are resolved.
type Scoped[T Item] struct {
	// Resource is the singular noun used in error messages, e.g. "device group".
	Resource string

	// NameQuery builds the inventory query which finds the resource with the
	// given name, scoped to the kind of resource.
	NameQuery func(name string) string

	// ScopeQuery builds the inventory query which combines the scope of the
	// resource with the raw filter of a "query:" reference.
	ScopeQuery func(filter string) string

	// First lists the first pageSize resources matching an inventory query.
	First func(ctx context.Context, query string, pageSize int) op.Result[T]

	// MO and Is resolve an "ext:" reference: the managed objects service finds
	// the object, and Is reports whether it is of the kind of the resource.
	MO *managedobjects.Service
	Is func(mo jsonmodels.ManagedObject) bool

	// NameLookup is the lookup mode of the client; a context set with
	// api.WithNameLookup wins over it.
	NameLookup types.NameLookup
}

// ResolveID resolves a reference to an id. A plain string is used as-is;
// "id:<id>", "name:<name>", "ext:<type>:<external id>" and "query:<q>" are
// supported. The metadata of the lookup (id, name and source) is added to meta
// when it is not nil.
//
// A query, and in the strict lookup mode (the default) also a name, which
// matches more than one resource fails with a [core.AmbiguousError]; with
// [types.NameLookupFirstMatch] the first match of a name is used.
//
// An external id of an object of another kind is a [core.WrongKindError].
//
// A reference which finds nothing fails with an error which wraps a 404
// [core.Error]; for a name it is a [core.NameNotFoundError]. Every error is a
// [core.LookupError].
func (s Scoped[T]) ResolveID(ctx context.Context, ref string, meta map[string]any) (_ string, resolveErr error) {
	defer func() { resolveErr = core.WrapLookup(s.Resource, ref, resolveErr) }()
	if ref == "" {
		return "", core.EmptyReference(s.Resource + " reference")
	}
	scheme, value, hasScheme := strings.Cut(ref, ":")
	if !hasScheme {
		return ref, nil
	}
	// a lookup without a name or a query would match any object
	if strings.TrimSpace(value) == "" && (value == "" || scheme == "id") {
		return "", core.EmptyReference(s.Resource + " reference")
	}
	// Resolve for real even under dry run / deferred execution.
	ctx = contexthelpers.ResolutionContext(ctx)
	switch scheme {
	case "id":
		return value, nil
	case "name":
		return s.first(ctx, s.NameQuery(value), value, "name", meta)
	case refkind.Scheme:
		return ResolveExternal(ctx, s.MO, refkind.Kind{Name: s.Resource, Is: s.Is}, ref, meta)
	case "query":
		return s.first(namelookup.Strict(ctx), s.ScopeQuery(value), value, "query", meta)
	default:
		return "", fmt.Errorf("unknown %s resolver scheme: %q", s.Resource, scheme)
	}
}

// ResolveExternal returns the id of the managed object of an "ext:" reference
// when it is of the given kind (see [refkind.Resolve]).
func ResolveExternal(ctx context.Context, mo *managedobjects.Service, kind refkind.Kind, ref string, meta map[string]any) (string, error) {
	return refkind.Resolve(ctx, ref, kind,
		func(ctx context.Context, ref string) (string, error) { return mo.ResolveID(ctx, ref, meta) },
		func(ctx context.Context, id string) op.Result[jsonmodels.ManagedObject] {
			return mo.Get(ctx, id, managedobjects.GetOptions{})
		})
}

// first returns the id of the first resource matching query. label is the
// original reference, for error messages and metadata.
func (s Scoped[T]) first(ctx context.Context, query, label, source string, meta map[string]any) (string, error) {
	pageSize := namelookup.PageSize(ctx, s.NameLookup)
	result := s.First(ctx, query, pageSize)
	if result.Err != nil {
		return "", result.Err
	}
	var ids []string
	var first T
	for item := range op.Seq(result) {
		if len(ids) == 0 {
			first = item
		}
		ids = append(ids, item.ID())
		if len(ids) == pageSize {
			break
		}
	}
	if len(ids) == 2 {
		return "", core.NewAmbiguousError(s.Resource, label, ids, namelookup.AmbiguousFormat, s.Resource, label, strings.Join(ids, ", "))
	}
	if len(ids) == 1 {
		if meta != nil {
			meta["id"] = first.ID()
			meta["name"] = first.Name()
			meta["source"] = source
		}
		return first.ID(), nil
	}
	if source == "name" {
		return "", core.NewNameNotFoundError(s.Resource, label, "%s not found: %s", s.Resource, label)
	}
	return "", queryNotFoundError{
		msg: fmt.Sprintf("%s not found: %s", s.Resource, label),
		err: core.ErrNotFound("%s not found: %s", s.Resource, label),
	}
}

// queryNotFoundError is the error of a "query:" reference which matches nothing.
// It keeps the plain message such a reference has always reported, while
// [core.IsNotFound] recognizes it as a 404 like the not found error of a name.
type queryNotFoundError struct {
	msg string
	err *core.Error
}

func (e queryNotFoundError) Error() string { return e.msg }

// Unwrap gives access to the 404 error, so errors.As and core.IsNotFound work.
func (e queryNotFoundError) Unwrap() error { return e.err }
