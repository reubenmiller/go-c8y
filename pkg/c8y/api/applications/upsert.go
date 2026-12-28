package applications

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Body holds the wanted values, with the keys of an application (key, type,
	// contextPath, ...).
	Body any `url:"-"`

	// Owner is the tenant ID which owns the application. Defaults to the current
	// tenant.
	Owner string `url:"-"`

	// KeepExisting returns an application which exists as it is, and only
	// creates a missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the application which ref names, and creates it when there is
// none. ref is "name:<name>" or [Service.ByName] with a type; without a type in
// ref the one of the body counts. Calling it again with the same options changes
// nothing.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (the application has the values already, or KeepExisting is
// set), and Meta["found"] is a bool (false when it was created).
//
// Only an application which opt.Owner owns is used, so a subscribed application
// of another tenant with the same name is never changed. The name must match
// exactly, and more than one match is an error ([core.ErrAmbiguous]). A new
// application needs a name, a key and a type. An update sends the values of the
// body without name, type and owner. The platform does not return
// resourcesPassword, so it is sent each time it is given.
//
// The lookup is sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks the application up once more.
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.Application] {
	fail := func(err error) op.Result[jsonmodels.Application] {
		return op.Failed[jsonmodels.Application](fmt.Errorf("upsert application %q: %w", ref, err), false)
	}
	name, typ, err := parseUpsertRef(ref)
	if err != nil {
		return fail(err)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	if err := upsert.CheckGiven(values, "name", name); err != nil {
		return fail(err)
	}
	if given, ok := values["type"]; ok {
		text, _ := given.(string)
		if err := upsert.CheckName("application type", text); err != nil {
			return fail(err)
		}
		if typ != "" && !strings.EqualFold(typ, text) {
			return fail(fmt.Errorf("the body has another type (%v), so the object would not be found again", given))
		}
		typ = text
	}
	wanted := upsert.Without(values, "name", "type", "owner")
	_, hasPassword := wanted["resourcesPassword"]

	return upsert.Defer(ctx, func(ctx context.Context) op.Result[jsonmodels.Application] {
		owner := opt.Owner
		if owner == "" && s.svc.Tenant != nil {
			if owner, err = s.svc.Tenant(ctxhelpers.ResolutionContext(ctx)); err != nil {
				return fail(fmt.Errorf("failed to get the current tenant. %w", err))
			}
		}
		if owner == "" {
			return fail(errors.New("the current tenant is not known, set UpsertOptions.Owner"))
		}
		return upsert.Keyed[jsonmodels.Application]{
			Resource:     "application",
			Key:          name,
			KeepExisting: opt.KeepExisting,
			Wanted:       wanted,
			Always:       hasPassword,
			Find: func(ctx context.Context) (op.Result[jsonmodels.Application], bool) {
				list := ListOptions{Name: name, Owner: owner, PaginationOptions: pagination.PaginationOptions{PageSize: 2000}}
				if typ != "" {
					list.Type = []types.ApplicationType{types.ApplicationType(typ)}
				}
				res, found := upsert.Only("application", name, s.ListAll(ctx, list).Items(), func(a jsonmodels.Application) bool {
					return a.Name() == name && a.OwnerTenantID() == owner &&
						(typ == "" || strings.EqualFold(string(a.Type()), typ))
				})
				if !found {
					return res, false
				}
				// a list can leave out properties
				current := s.Get(ctx, res.Data.ID(), GetOptions{})
				return current, current.Err == nil
			},
			Create: func(ctx context.Context) op.Result[jsonmodels.Application] {
				if key, _ := values["key"].(string); strings.TrimSpace(key) == "" || typ == "" {
					return op.Failed[jsonmodels.Application](errors.New("a new application needs a name, a key and a type"), false)
				}
				body, err := upsert.CreateValues(values, nil, map[string]any{"name": name, "type": typ})
				if err != nil {
					return op.Failed[jsonmodels.Application](err, false)
				}
				return s.Create(ctx, CreateOptions{Body: body})
			},
			Update: func(ctx context.Context, current jsonmodels.Application, body any) op.Result[jsonmodels.Application] {
				return s.Update(ctx, current.ID(), UpdateOptions{Body: body})
			},
		}.Exec(ctx)
	})
}

// parseUpsertRef returns the name and the type of "name:<name>" or
// "nameType:<type>:<name>".
func parseUpsertRef(ref string) (name, typ string, err error) {
	scheme, value, _ := strings.Cut(ref, ":")
	switch scheme {
	case "name":
		name = value
	case refpart.TypedName:
		var ok bool
		if name, typ, ok = refpart.SplitTypedName(value); !ok {
			return "", "", fmt.Errorf("invalid application reference, expected %s:type:name", refpart.TypedName)
		}
		if err := upsert.CheckName("application type", typ); err != nil {
			return "", "", err
		}
	default:
		return "", "", errors.New(`expected "name:<name>" (see ByName), as a new application would not have an id`)
	}
	return name, typ, upsert.CheckName("application name", name)
}
