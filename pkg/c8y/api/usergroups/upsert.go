package usergroups

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Tenant is the tenant of the group. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body holds the wanted values, with the keys of [Service.Create].
	Body any `url:"-"`

	// KeepExisting returns a group which exists as it is, and only creates a
	// missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the user group with the name, and creates it when there is
// none. Calling it again with the same options changes nothing. name is the name
// or a "name:<name>" reference (see [ByName]); an id is not accepted, as a new
// group would not have it.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (the group has the values already, or KeepExisting is set),
// and Meta["found"] is a bool (false when the group was created).
//
// A group whose name differs only in the case is an error, and so is a "*". An
// update sends the values of the body with the name, which the platform needs.
//
// The lookup is sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks the group up once more.
func (s *Service) Upsert(ctx context.Context, name string, opt UpsertOptions) op.Result[jsonmodels.UserGroup] {
	fail := func(err error) op.Result[jsonmodels.UserGroup] {
		return op.Failed[jsonmodels.UserGroup](fmt.Errorf("upsert user group %q: %w", name, err), false)
	}
	if strings.HasPrefix(name, "id:") {
		return fail(fmt.Errorf("an id cannot be used, as a new group would not have it"))
	}
	groupName := strings.TrimPrefix(name, "name:")
	if err := upsert.CheckName("user group name", groupName); err != nil {
		return fail(err)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	if err := upsert.CheckGiven(values, "name", groupName); err != nil {
		return fail(err)
	}
	return upsert.Keyed[jsonmodels.UserGroup]{
		Resource:     "user group",
		Key:          groupName,
		KeepExisting: opt.KeepExisting,
		Wanted:       upsert.Without(values, "name"),
		UpdateBody: func(map[string]any) (any, error) {
			body := upsert.Without(values)
			body["name"] = groupName
			return body, nil
		},
		Find: func(ctx context.Context) (op.Result[jsonmodels.UserGroup], bool) {
			res, found := upsert.Get(s.GetByName(ctx, groupName, GetByNameOptions{Tenant: opt.Tenant}))
			if found && !contexthelpers.IsMockResponses(ctx) && (res.Data.Name() != groupName || res.Data.ID() == "") {
				return op.Failed[jsonmodels.UserGroup](fmt.Errorf("the lookup returned another group (%q)", res.Data.Name()), false), false
			}
			return res, found
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.UserGroup] {
			body, err := upsert.CreateValues(values, nil, map[string]any{"name": groupName})
			if err != nil {
				return op.Failed[jsonmodels.UserGroup](err, false)
			}
			return s.Create(ctx, CreateOptions{Tenant: opt.Tenant, Body: body})
		},
		Update: func(ctx context.Context, current jsonmodels.UserGroup, body any) op.Result[jsonmodels.UserGroup] {
			return s.Update(ctx, current.ID(), UpdateOptions{Tenant: opt.Tenant, Body: body})
		},
	}.Run(ctx)
}
