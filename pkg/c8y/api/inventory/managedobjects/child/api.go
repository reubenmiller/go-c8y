package child

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/tidwall/gjson"
)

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
