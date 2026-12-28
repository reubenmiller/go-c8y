package users

import (
	"context"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// createOnlyFields are not sent with the update of an upsert: they would reset
// the password which the user has chosen, or ask for a new one after each run.
var createOnlyFields = []string{"password", "sendPasswordResetEmail", "shouldResetPassword"}

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Tenant is the tenant of the user. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body holds the wanted values, with the keys of [Service.Create].
	Body any `url:"-"`

	// KeepExisting returns a user which exists as it is, and only creates a
	// missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the user with the user name, and creates it when there is none.
// Calling it again with the same options changes nothing.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (the user has the values already, or KeepExisting is set),
// and Meta["found"] is a bool (false when the user was created).
//
// The user name is taken as it is: a user whose name differs only in the case is
// an error, and so is a "*". password, sendPasswordResetEmail and
// shouldResetPassword are only sent when the user is created; use
// [Service.Update] to change them. An update sends the other values of the body,
// and a fragment such as customProperties replaces the whole fragment.
//
// The lookup is sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks the user up once more.
func (s *Service) Upsert(ctx context.Context, userName string, opt UpsertOptions) op.Result[jsonmodels.User] {
	fail := func(err error) op.Result[jsonmodels.User] {
		return op.Failed[jsonmodels.User](fmt.Errorf("upsert user %q: %w", userName, err), false)
	}
	if err := upsert.CheckName("user name", userName); err != nil {
		return fail(err)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	if err := upsert.CheckGiven(values, "userName", userName); err != nil {
		return fail(err)
	}
	customProperties, _ := values["customProperties"].(map[string]any)
	return upsert.Keyed[jsonmodels.User]{
		Resource:     "user",
		Key:          userName,
		KeepExisting: opt.KeepExisting,
		Wanted:       upsert.Without(values, append(createOnlyFields, "userName")...),
		// the platform adds customProperties.userOrigin, and keeps it in an update
		Normalize: func(current map[string]any) map[string]any {
			if stored, ok := current["customProperties"].(map[string]any); ok {
				if _, given := customProperties["userOrigin"]; !given {
					delete(stored, "userOrigin")
				}
			}
			return current
		},
		Find: func(ctx context.Context) (op.Result[jsonmodels.User], bool) {
			res, found := upsert.Get(s.GetByUsername(ctx, userName, GetByUsernameOptions{Tenant: opt.Tenant}))
			if found && !contexthelpers.IsMockResponses(ctx) && (res.Data.Username() != userName || res.Data.ID() == "") {
				return op.Failed[jsonmodels.User](fmt.Errorf("the lookup returned another user (%q)", res.Data.Username()), false), false
			}
			return res, found
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.User] {
			body, err := upsert.CreateValues(values, nil, map[string]any{"userName": userName})
			if err != nil {
				return op.Failed[jsonmodels.User](err, false)
			}
			return s.Create(ctx, CreateOptions{Tenant: opt.Tenant, Body: body})
		},
		Update: func(ctx context.Context, current jsonmodels.User, body any) op.Result[jsonmodels.User] {
			return s.Update(ctx, current.ID(), UpdateOptions{Tenant: opt.Tenant, Body: body})
		},
	}.Run(ctx)
}
