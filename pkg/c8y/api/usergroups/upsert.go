package usergroups

import (
	"cmp"
	"context"
	"fmt"
	"slices"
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
// It also sends the applications of the group when the body has none, as the
// platform removes all of them otherwise. Given applications need an "id" and a
// "type"; they are compared by their ids.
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
		Wanted:       withApplicationIDs(upsert.Without(values, "name")),
		Normalize:    withApplicationIDs,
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
			if body, ok := body.(map[string]any); ok {
				keepApplications(body, current)
			}
			return s.Update(ctx, current.ID(), UpdateOptions{Tenant: opt.Tenant, Body: body})
		},
	}.Run(ctx)
}

const propertyApplications = "applications"

// keepApplications adds the applications of the current group to the body of an
// update, unless the body has some.
func keepApplications(body map[string]any, current jsonmodels.UserGroup) {
	if _, given := body[propertyApplications]; given {
		return
	}
	if references := ApplicationReferences(current); len(references) > 0 {
		body[propertyApplications] = references
	}
}

// ApplicationReference is an application in the body of a user group.
type ApplicationReference struct {
	ID string `json:"id"`

	// Type is the type of the application, e.g. HOSTED. The platform refuses a
	// reference without it.
	Type string `json:"type,omitempty"`
}

// ApplicationReferences returns the applications of a group in the form of a
// request. The platform returns the complete applications, and an update of the
// group which does not send them removes all of them.
func ApplicationReferences(group jsonmodels.UserGroup) []ApplicationReference {
	applications := group.Get(propertyApplications).Array()
	references := make([]ApplicationReference, 0, len(applications))
	for _, application := range applications {
		if id := application.Get("id").String(); id != "" {
			references = append(references, ApplicationReference{ID: id, Type: application.Get("type").String()})
		}
	}
	return references
}

// withApplicationIDs returns the values with the sorted ids of the applications
// in place of the applications, for a comparison: the platform returns complete
// applications, in any order. Values which are not a list of applications stay.
func withApplicationIDs(values map[string]any) map[string]any {
	value, given := values[propertyApplications]
	applications, isList := value.([]any)
	if !given || !isList && value != nil {
		return values
	}
	ids := make([]any, 0, len(applications))
	for _, item := range applications {
		application, _ := item.(map[string]any)
		id, ok := upsert.ScalarText(application["id"])
		if !ok {
			return values
		}
		if !slices.Contains(ids, any(id)) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b any) int { return cmp.Compare(a.(string), b.(string)) })
	out := upsert.Without(values)
	out[propertyApplications] = ids
	return out
}
