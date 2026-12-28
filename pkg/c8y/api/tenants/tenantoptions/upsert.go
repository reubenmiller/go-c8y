package tenantoptions

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// encryptedPrefix starts the key of an option whose value the platform encrypts.
const encryptedPrefix = "credentials."

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Body holds the wanted value, e.g. {"value": "1"}.
	Body any `url:"-"`

	// KeepExisting returns an option which exists as it is, and only creates a
	// missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the tenant option with the category and the key, and creates it
// when there is none. Calling it again with the same options changes nothing.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (the option has the value already, or KeepExisting is set),
// and Meta["found"] is a bool (false when the option was created).
//
// The platform stores a value as text, so the number 5 and the text "5" are the
// same value. The value of an encrypted option (a key which starts with
// "credentials.") cannot be compared: it is sent each time it is given.
//
// The lookup is sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks the option up once more.
func (s *Service) Upsert(ctx context.Context, category, key string, opt UpsertOptions) op.Result[jsonmodels.TenantOption] {
	name := category + "/" + key
	fail := func(err error) op.Result[jsonmodels.TenantOption] {
		return op.Failed[jsonmodels.TenantOption](fmt.Errorf("upsert tenant option %q: %w", name, err), false)
	}
	if err := upsert.CheckName("tenant option category", category); err != nil {
		return fail(err)
	}
	if err := upsert.CheckName("tenant option key", key); err != nil {
		return fail(err)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	if err := upsert.CheckGiven(values, "category", category); err != nil {
		return fail(err)
	}
	if err := upsert.CheckGiven(values, "key", key); err != nil {
		return fail(err)
	}
	wanted := upsert.Without(values, "category", "key")
	_, hasValue := wanted["value"]
	return upsert.Keyed[jsonmodels.TenantOption]{
		Resource:     "tenant option",
		Key:          name,
		KeepExisting: opt.KeepExisting,
		Wanted:       wanted,
		Always:       hasValue && strings.HasPrefix(key, encryptedPrefix),
		Scalars:      []string{"value"},
		Find: func(ctx context.Context) (op.Result[jsonmodels.TenantOption], bool) {
			res, found := upsert.Get(s.Get(ctx, category, key, GetOptions{}))
			if found && !contexthelpers.IsMockResponses(ctx) {
				for property, want := range map[string]string{"category": category, "key": key} {
					if got := res.Data.Get(property); got.Exists() && got.String() != want {
						return op.Failed[jsonmodels.TenantOption](fmt.Errorf("the lookup returned another option (%s %q)", property, got.String()), false), false
					}
				}
			}
			return res, found
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.TenantOption] {
			body, err := upsert.CreateValues(values, nil, map[string]any{"category": category, "key": key})
			if err != nil {
				return op.Failed[jsonmodels.TenantOption](err, false)
			}
			return s.Create(ctx, CreateOptions{Body: body})
		},
		Update: func(ctx context.Context, _ jsonmodels.TenantOption, body any) op.Result[jsonmodels.TenantOption] {
			return s.Update(ctx, category, key, UpdateOptions{Body: body})
		},
	}.Run(ctx)
}
