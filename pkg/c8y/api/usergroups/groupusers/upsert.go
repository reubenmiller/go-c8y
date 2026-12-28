package groupusers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/membership"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiUserGroups = "/user/{tenantId}/users/{userId}/groups"

const groupsResultProperty = "references.#.group"

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Tenant is the tenant the group and the user belong to. Defaults to the
	// current tenant.
	Tenant string `url:"-"`

	// Body is the user reference document, as [AssignUserOptions.Body].
	Body any `url:"-"`
}

// Upsert adds a user to a user group, unless the user is a member already.
// group and user are references as in [Service.AssignUser].
//
// The result has Status [op.StatusCreated], or [op.StatusSkipped] for a member:
// its Data is a reference of the same shape as AssignUser returns, with "self"
// and "user" ("id", "userName" and "self"). Meta["found"] is a bool.
//
// The user is added first, so a new member costs one request. Only after a 409
// are the groups of the user read, and the 409 is the result when the user is
// not a member of the group or the groups cannot be read.
//
// The lookups of the references are sent also in a dry run, the request which
// adds the user is not.
func (s *Service) Upsert(ctx context.Context, group, user string, opt UpsertOptions) op.Result[jsonmodels.UserReference] {
	return upsert.Defer(ctx, func(ctx context.Context) op.Result[jsonmodels.UserReference] {
		return s.upsert(ctx, group, user, opt)
	})
}

func (s *Service) upsert(ctx context.Context, group, user string, opt UpsertOptions) op.Result[jsonmodels.UserReference] {
	wrap := func(err error) error {
		return fmt.Errorf("upsert member %q of user group %q: %w", user, group, err)
	}
	fail := func(err error) op.Result[jsonmodels.UserReference] {
		return op.Failed[jsonmodels.UserReference](wrap(err), false)
	}
	if err := upsert.CheckName("user group", group); err != nil {
		return fail(err)
	}
	if strings.TrimSpace(user) == "" {
		return fail(core.EmptyReference("user"))
	}

	// each reference is resolved once, so AssignUser gets ids
	groupID, err := s.resolvers.ResolveGroup(ctx, opt.Tenant, group)
	if err != nil {
		return fail(err)
	}
	userID, userRef := membership.UserID(user), user
	if !membership.IsUserSelfLink(user) {
		if userID, err = s.resolvers.ResolveUser(ctx, opt.Tenant, user); err != nil {
			return fail(err)
		}
		userRef = userID
	}
	if groupID == "" || userID == "" {
		return fail(core.ErrEmptyID)
	}

	added := s.AssignUser(ctx, groupID, userRef, AssignUserOptions(opt))
	if added.Err == nil {
		if !added.DryRun {
			added.Status = op.StatusCreated
		}
		added.Meta = withFound(added.Meta, false)
		return added
	}
	if !core.ErrHasStatus(added.Err, http.StatusConflict) {
		added.Err = wrap(added.Err)
		return added
	}

	member, status, err := s.isMember(ctxhelpers.ResolutionContext(ctx), opt.Tenant, groupID, userID)
	if err != nil {
		added.Err = wrap(errors.Join(added.Err, fmt.Errorf("check the membership: %w", err)))
		return added
	}
	if !member {
		added.Err = wrap(added.Err)
		return added
	}
	reference, err := s.memberReference(ctx, opt.Tenant, groupID, userID, userRef)
	if err != nil {
		return fail(err)
	}
	skipped := op.Skipped(reference, "the user is a member of the group")
	skipped.HTTPStatus = status
	skipped.Meta["found"] = true
	return skipped
}

// isMember reports whether the group is one of the groups of the user.
func (s *Service) isMember(ctx context.Context, tenant, groupID, userID string) (bool, int, error) {
	status := 0
	groups := pagination.Paginate(
		ctx,
		pagination.PaginationOptions{PageSize: 2000},
		func(page pagination.PaginationOptions) op.Result[jsonmodels.UserGroup] {
			res := httpcore.ExecuteCollection(ctx, s.userGroupsB(tenant, userID, page), groupsResultProperty, types.ResponseFieldStatistics, jsonmodels.NewUserGroup)
			status = res.HTTPStatus
			return res
		},
		jsonmodels.NewUserGroup,
	)
	for group, err := range groups.Items() {
		if err != nil {
			return false, status, err
		}
		if group.ID() == groupID {
			return true, status, nil
		}
	}
	return false, status, nil
}

func (s *Service) userGroupsB(tenant, userID string, page pagination.PaginationOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, tenant).
		SetPathParam(paramUserID, userID).
		SetQueryParamsFromValues(httpcore.QueryParameters(page)).
		SetURL(apiUserGroups)
	return httpcore.NewTryRequest(s.svc.Client, req, groupsResultProperty)
}

// memberReference builds the reference of a member, as the platform answers
// when the user is added.
func (s *Service) memberReference(ctx context.Context, tenant, groupID, userID, userRef string) (jsonmodels.UserReference, error) {
	self, err := s.resolvers.UserSelfLink(ctx, &s.svc, tenant, userRef)
	if err != nil {
		return jsonmodels.UserReference{}, err
	}
	// the tenant of the link of the user is the one of the group
	base := strings.TrimRight(s.svc.Client.BaseURL(), "/")
	if _, path, ok := strings.Cut(self, "/user/"); ok {
		tenant, _, _ = strings.Cut(path, "/")
	}
	body, err := json.Marshal(map[string]any{
		"self": base + "/user/" + tenant + "/groups/" + url.PathEscape(groupID) + "/users/" + url.QueryEscape(userID),
		"user": map[string]any{"id": userID, "userName": userID, "self": self},
	})
	return jsonmodels.NewUserReference(body), err
}

func withFound(meta map[string]any, found bool) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["found"] = found
	return meta
}
