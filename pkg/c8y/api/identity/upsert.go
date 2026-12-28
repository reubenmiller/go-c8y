package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// ExternalID is the external id.
	ExternalID string `url:"-"`

	// Type is the type of the external id. Defaults to [DefaultType].
	Type string `url:"-"`
}

// Upsert binds the external id to the managed object id, unless it is bound to
// it already. An external id which is bound to another managed object is never
// moved: the call ends with a 409 error (api.IsConflict) which names both
// managed objects, and nothing is sent.
//
// The result has Status [op.StatusCreated] or [op.StatusSkipped] (the managed
// object has the external id already), and Meta["found"] is a bool.
//
// The lookup is sent also in a dry run, the create is not. A create which fails
// with a conflict looks the external id up once more.
func (s *Service) Upsert(ctx context.Context, id string, opt UpsertOptions) op.Result[jsonmodels.Identity] {
	externalType := opt.Type
	if externalType == "" {
		externalType = DefaultType
	}
	name := externalType + "/" + opt.ExternalID
	fail := func(err error) op.Result[jsonmodels.Identity] {
		return op.Failed[jsonmodels.Identity](fmt.Errorf("upsert external id %q: %w", name, err), false)
	}
	if strings.TrimSpace(id) == "" {
		return fail(core.EmptyReference("managed object id"))
	}
	if strings.TrimSpace(opt.ExternalID) == "" {
		return fail(core.EmptyReference("external id"))
	}
	return upsert.Keyed[jsonmodels.Identity]{
		Resource: "external id",
		Key:      name,
		Find: func(ctx context.Context) (op.Result[jsonmodels.Identity], bool) {
			res, found := upsert.Get(s.Get(ctx, externalType, opt.ExternalID, GetOptions{}))
			if found && !contexthelpers.IsMockResponses(ctx) {
				switch owner := res.Data.ManagedObjectID(); owner {
				case id:
				case "":
					return op.Failed[jsonmodels.Identity](errors.New("the lookup returned an external id without a managed object"), false), false
				default:
					return op.FailedWithStatus[jsonmodels.Identity](&core.Error{
						Code:    http.StatusConflict,
						Message: fmt.Sprintf("external id %q is bound to the managed object %s and not to %s, it is not moved", name, owner, id),
					}, http.StatusConflict, false), false
				}
			}
			return res, found
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.Identity] {
			return s.Create(ctx, id, CreateOptions{Type: externalType, ExternalID: opt.ExternalID})
		},
	}.Run(ctx)
}
