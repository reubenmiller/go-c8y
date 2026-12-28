package tenants

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// createOnlyProperties are only sent with a new tenant: an update would rename
// it, or reset the password of its administrator.
var createOnlyProperties = []string{"domain", "id", "adminName", "adminPass", "sendPasswordResetEmail"}

// platformProperties are the read-only properties of a tenant.
var platformProperties = []string{"status", "parent", "allowCreateTenants", "applications", "ownedApplications"}

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Body holds the wanted values, with the keys of [Service.Create].
	Body any `url:"-"`

	// KeepExisting returns a tenant which exists as it is, and only creates a
	// missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the tenant with the domain, and creates it when there is none.
// The domain is compared without case. An update only sends what the body has,
// and never the domain, id, adminName, adminPass, sendPasswordResetEmail or a
// read-only property such as status: a tenant is never suspended, activated or
// deleted. An "id" in the body which is not the one of the found tenant is an
// error.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (the tenant has the values already, or KeepExisting is
// set), and Meta["found"] is a bool (false when the tenant was created).
//
// The lookup is sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks the tenant up once more.
func (s *Service) Upsert(ctx context.Context, domain string, opt UpsertOptions) op.Result[jsonmodels.Tenant] {
	fail := func(err error) op.Result[jsonmodels.Tenant] {
		return op.Failed[jsonmodels.Tenant](fmt.Errorf("upsert tenant %q: %w", domain, err), false)
	}
	if err := upsert.CheckName("tenant domain", domain); err != nil {
		return fail(err)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	if given, ok := values["domain"]; ok {
		if text, _ := given.(string); !strings.EqualFold(text, domain) {
			return fail(fmt.Errorf("the body has another domain (%v), so the object would not be found again", given))
		}
	}
	wanted := upsert.Without(values, append(append([]string{}, createOnlyProperties...), platformProperties...)...)
	return upsert.Keyed[jsonmodels.Tenant]{
		Resource:     "tenant",
		Key:          domain,
		KeepExisting: opt.KeepExisting,
		Wanted:       wanted,
		Find: func(ctx context.Context) (op.Result[jsonmodels.Tenant], bool) {
			// the filter may match more than the domain, so every page is read
			list := s.ListAll(ctx, ListOptions{Domain: domain, PaginationOptions: pagination.PaginationOptions{PageSize: 2000}})
			res, found := upsert.Only("tenant", domain, list.Items(), func(tenant jsonmodels.Tenant) bool {
				return strings.EqualFold(tenant.Get("domain").String(), domain)
			})
			if found {
				if given, ok := values["id"]; ok {
					if text, _ := upsert.ScalarText(given); text != res.Data.ID() {
						return op.Failed[jsonmodels.Tenant](fmt.Errorf("the tenant with the domain has the id %s, and the body has another one (%v)", res.Data.ID(), given), false), false
					}
				}
			}
			return res, found
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.Tenant] {
			body, err := upsert.CreateValues(values, nil, map[string]any{"domain": domain})
			if err != nil {
				return op.Failed[jsonmodels.Tenant](err, false)
			}
			return s.Create(ctx, CreateOptions{Body: body})
		},
		Update: func(ctx context.Context, current jsonmodels.Tenant, body any) op.Result[jsonmodels.Tenant] {
			return s.Update(ctx, current.ID(), UpdateOptions{Body: body})
		},
	}.Run(ctx)
}
