package identity

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// ListOptions are the options to list the external identities of a managed
// object. It has no fields yet.
type ListOptions struct{}

// List returns all external identities for a managed object. id is the id of
// the managed object.
func (s *Service) List(ctx context.Context, id string, opt ListOptions) op.Result[jsonmodels.Identity] {
	return httpcore.ExecuteCollection(ctx, s.listB(id), "externalIds", "", jsonmodels.NewIdentity)
}

// GetOptions are the options to get an external identity. It has no fields yet.
type GetOptions struct{}

// Get retrieves a specific external identity. externalType is the type of the
// external id; empty is [DefaultType].
func (s *Service) Get(ctx context.Context, externalType, externalID string, opt GetOptions) op.Result[jsonmodels.Identity] {
	return httpcore.Execute(ctx, s.getB(IdentityOptions{Type: externalType, ExternalID: externalID}), jsonmodels.NewIdentity)
}

// CreateOptions are the options to create an external identity. The fields are
// the whole request body, so there is no Body field.
type CreateOptions struct {
	// ExternalID is the external id.
	ExternalID string

	// Type is the type of the external id. Defaults to [DefaultType].
	Type string
}

// Create creates a new external identity for a managed object. id is the id
// of the managed object. A 409 (the external id exists) is an error; add .IgnoreConflict()
// to treat it as a duplicate.
//
// IgnoreConflict also accepts an external id which is bound to another managed
// object, because the 409 is the same. To make sure the external id is bound to
// the managed object id, read it with [Service.Get] and compare its
// ManagedObjectID() with id.
func (s *Service) Create(ctx context.Context, id string, opt CreateOptions) op.Result[jsonmodels.Identity] {
	return httpcore.Execute(ctx, s.createB(id, IdentityOptions(opt)), jsonmodels.NewIdentity)
}

// DeleteOptions are the options to delete an external identity. It has no
// fields yet.
type DeleteOptions struct{}

// Delete removes an external identity. externalType is the type of the
// external id; empty is [DefaultType]. A 404 is an error; add .IgnoreNotFound()
// to treat it as done.
func (s *Service) Delete(ctx context.Context, externalType, externalID string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(IdentityOptions{Type: externalType, ExternalID: externalID}))
}

// Search looks up the global identifiers matching a list of external identifiers
// (POST /identity/search). It returns the external-ID mappings as a collection.
//
//	result := client.Identity.Search(ctx, identity.SearchOptions{
//	    ExternalIDs: []identity.IdentityOptions{
//	        {ExternalID: "device-001", Type: "c8y_Serial"},
//	    },
//	})
func (s *Service) Search(ctx context.Context, opt SearchOptions) op.Result[jsonmodels.Identity] {
	return httpcore.ExecuteCollection(ctx, s.searchB(opt), resultProperty, "", jsonmodels.NewIdentity)
}
