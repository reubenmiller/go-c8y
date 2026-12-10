package child

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/tidwall/gjson"
)

// ListOptions are the options of the list methods of the child services: a query
// to filter the children, what to return besides them (parents, children and the
// number of children) and the pagination.
type ListOptions struct {
	Query             string `url:"query,omitempty"`
	WithParents       bool   `url:"withParents,omitempty"`
	WithChildren      bool   `url:"withChildren,omitempty"`
	WithChildrenCount bool   `url:"withChildrenCount,omitempty"`

	// Pagination options
	pagination.PaginationOptions
}

// NewReferencedManagedObject parses a single managedObjectReference response
// ({"self":…,"managedObject":{…}}) returned by GET …/{childType}/{child} and
// returns its nested managedObject (the child). It falls back to the whole body
// when no managedObject wrapper is present, so a plain managed-object response
// still parses.
func NewReferencedManagedObject(b []byte) jsonmodels.ManagedObject {
	if mo := gjson.GetBytes(b, "managedObject"); mo.Exists() {
		return jsonmodels.NewManagedObject([]byte(mo.Raw))
	}
	return jsonmodels.NewManagedObject(b)
}

// GetOptions are the options to get one child reference. There are none yet.
type GetOptions struct{}

// CreateOptions are the options to create a managed object as a child.
type CreateOptions struct {
	// Body is the managed object to create: a map, a json.RawMessage or any
	// value which marshals to a JSON object.
	Body any
}

// AssignOptions are the options to assign an existing managed object as a child.
type AssignOptions struct {
	// ChildID is the ID of the managed object to assign. It is required: an empty
	// ChildID fails before a request is sent (errors.Is(err, core.ErrEmptyID)).
	// Resolve a name or an external ID first, with
	// client.ManagedObjects.ResolveID. The request body is
	// {"managedObject":{"id":"<ChildID>"}}.
	ChildID string
}

// UnassignOptions are the options to remove one child reference. There are none yet.
type UnassignOptions struct{}

// UnassignManyOptions are the options to remove several child references in one request.
type UnassignManyOptions struct {
	// ChildIDs are the IDs of the managed objects to remove from the parent.
	ChildIDs []string
}
