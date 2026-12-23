package childadditions

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/child"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/internal/childrefs"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// Service reads and changes the child additions of a managed object. It shares its
// implementation with the other child services (see the childrefs package).
type Service struct{ additions *childrefs.Service }

// The paths of the childAdditions of a managed object.
const (
	apiChildAdditions = "/inventory/managedObjects/{id}/childAdditions"
	apiChildAddition  = "/inventory/managedObjects/{id}/childAdditions/{child}"
)

func newService(common *httpcore.Service) *Service {
	return &Service{additions: childrefs.New(common, apiChildAdditions, apiChildAddition)}
}

// ListOptions filter the child additions of a parent.
type ListOptions child.ListOptions

// GetOptions are the options to get one of the child additions. There are none yet; the
// empty struct keeps the shape of the other services.
type GetOptions = child.GetOptions

// CreateOptions are the options to create a managed object as one of the child additions.
// The Body is the managed object.
type CreateOptions = child.CreateOptions

// AssignOptions are the options to assign an existing managed object as one of the child additions.
// The ChildID is the ID of it.
type AssignOptions = child.AssignOptions

// UnassignOptions are the options to remove one of the child additions. There are none yet.
type UnassignOptions = child.UnassignOptions

// UnassignManyOptions are the options to remove several of the child additions in one
// request. The ChildIDs are the IDs of the children.
type UnassignManyOptions = child.UnassignManyOptions

// List the child additions of a parent.
//
// Each item is a reference: ID(), Name() and Self() are always set, and other
// fragments are not guaranteed. See the package doc for how to read the full
// objects.
func (s *Service) List(ctx context.Context, parentID string, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	return s.additions.List(ctx, parentID, child.ListOptions(opt))
}

// ListAll returns an iterator for all child additions of a parent.
//
// Each item is a reference: ID(), Name() and Self() are always set, and other
// fragments are not guaranteed. See the package doc for how to read the full
// objects.
func (s *Service) ListAll(ctx context.Context, parentID string, opt ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	return s.additions.ListAll(ctx, parentID, child.ListOptions(opt))
}

// Get one of the child additions of a parent. The response is a managedObjectReference;
// its nested managedObject (the child) is returned.
func (s *Service) Get(ctx context.Context, parentID, childID string, opt GetOptions) op.Result[jsonmodels.ManagedObject] {
	return s.additions.Get(ctx, parentID, childID)
}

// Create a new managed object (opt.Body) and assign it as a child addition of an existing
// managed object.
func (s *Service) Create(ctx context.Context, parentID string, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.additions.Create(ctx, parentID, opt.Body)
}

// Assign an existing managed object as a child addition of the parent. A 409 response
// (already assigned) is an error; add .IgnoreConflict() to treat it as a
// duplicate (StatusDuplicate, Idempotent: true).
func (s *Service) Assign(ctx context.Context, parentID string, opt AssignOptions) op.Result[jsonmodels.ManagedObject] {
	return s.additions.Assign(ctx, parentID, opt.ChildID)
}

// Unassign removes a single child addition reference from the parent
// (DELETE …/childAdditions/{child}). A 404 response (already unassigned) is an
// error; add .IgnoreNotFound() to treat it as skipped (StatusSkipped,
// Idempotent: true).
func (s *Service) Unassign(ctx context.Context, parentID, childID string, opt UnassignOptions) op.Result[core.NoContent] {
	return s.additions.Unassign(ctx, parentID, childID)
}

// UnassignMany removes several child additions from the parent in one request
// (DELETE …/childAdditions with a reference collection body).
func (s *Service) UnassignMany(ctx context.Context, parentID string, opt UnassignManyOptions) op.Result[core.NoContent] {
	return s.additions.UnassignMany(ctx, parentID, opt.ChildIDs...)
}

func init() { servicefactory.Register(newService) }
