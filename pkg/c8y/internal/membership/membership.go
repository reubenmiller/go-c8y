// Package membership holds what the membership services share: the user group
// members (usergroups/groupusers) and the roles of users and groups
// (userroles/roleusers, userroles/rolegroups). The services take the outer
// resource and the member as positional references, resolve them and build the
// reference body, so that the callers do not have to.
package membership

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Resolve turns a reference into an id. tenant is the Tenant option of the
// call; empty means the tenant of the context or of the client.
type Resolve func(ctx context.Context, tenant, ref string) (string, error)

// FromResolveID adapts the ResolveID method of a service: the tenant of the
// call is given to it with the context.
func FromResolveID(resolve func(ctx context.Context, ref string, meta map[string]any) (string, error)) Resolve {
	return func(ctx context.Context, tenant, ref string) (string, error) {
		if tenant != "" {
			ctx = withTenant(ctx, tenant)
		}
		return resolve(ctx, ref, nil)
	}
}

// Resolvers are the resolvers a membership service gets from its parent. The
// one a service does not need is nil; a nil resolver leaves the reference as it
// is (an id).
type Resolvers struct {
	User, Group, Role Resolve
}

const (
	userSegment = "/users/"
	roleSegment = "/roles/"
)

// IsUserSelfLink reports whether ref is the self link of a user.
func IsUserSelfLink(ref string) bool { return strings.Contains(ref, userSegment) }

// IsRoleSelfLink reports whether ref is the self link of a role.
func IsRoleSelfLink(ref string) bool { return strings.Contains(ref, roleSegment) }

// UserID returns the id of the user ref: a self link is reduced to its last
// segment (percent-decoded), any other value is returned as it is.
func UserID(ref string) string {
	ref = strings.TrimSpace(ref)
	if i := strings.LastIndex(ref, userSegment); i >= 0 {
		seg := strings.Trim(ref[i+len(userSegment):], "/")
		if dec, err := url.PathUnescape(seg); err == nil {
			return dec
		}
		return seg
	}
	return ref
}

// RoleID returns the id (the name) of the role ref: a role document and a self
// link are reduced to the id, any other value is returned as it is.
func RoleID(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "{") {
		doc := jsondoc.New([]byte(ref))
		for _, p := range []string{"id", "name", "role.id", "role.name"} {
			if v := doc.Get(p).String(); v != "" {
				return v
			}
		}
		return ref
	}
	if i := strings.LastIndex(ref, roleSegment); i >= 0 {
		return strings.Trim(ref[i+len(roleSegment):], "/")
	}
	return ref
}

// ResolveGroup returns the id of the user group ref ("" stays empty).
func (r Resolvers) ResolveGroup(ctx context.Context, tenant, ref string) (string, error) {
	if ref == "" || r.Group == nil {
		return ref, nil
	}
	return r.Group(ctx, tenant, ref)
}

// ResolveUser returns the id of the user ref ("" stays empty). A self link is
// reduced to the id without a request.
func (r Resolvers) ResolveUser(ctx context.Context, tenant, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if IsUserSelfLink(ref) {
		return UserID(ref), nil
	}
	if r.User == nil {
		return ref, nil
	}
	return r.User(ctx, tenant, ref)
}

// ResolveRole returns the id of the role ref ("" stays empty). A self link is
// reduced to the id without a request.
func (r Resolvers) ResolveRole(ctx context.Context, tenant, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if IsRoleSelfLink(ref) {
		return RoleID(ref), nil
	}
	if r.Role == nil {
		return ref, nil
	}
	return r.Role(ctx, tenant, ref)
}

// UserSelfLink returns the self link of the user ref for the body of a
// reference: a self link is returned as it is, any other value is resolved to a
// user id and turned into the canonical link of the user in the tenant, built
// from the base URL of the client and without a request (the user id is
// percent-encoded the way the platform stores it, "@" is "%40"). An empty ref
// gives "".
func (r Resolvers) UserSelfLink(ctx context.Context, svc *httpcore.Service, tenant, ref string) (string, error) {
	if ref == "" || IsUserSelfLink(ref) {
		return ref, nil
	}
	id, err := r.ResolveUser(ctx, tenant, ref)
	if err != nil {
		return "", err
	}
	if v, ok := tenantOfContext(ctx); ok {
		tenant = v
	} else if tenant == "" && svc.Tenant != nil {
		if tenant, err = svc.Tenant(ctx); err != nil {
			return "", err
		}
	}
	if tenant == "" {
		return "", fmt.Errorf("the self link of user %q needs the tenant, and it is not known: set the Tenant option", ref)
	}
	return strings.TrimRight(svc.Client.BaseURL(), "/") + "/user/" + tenant + "/users/" + url.QueryEscape(id), nil
}

// RoleSelfLink returns the self link of the role ref for the body of a
// reference: a self link is returned as it is, any other value is resolved to a
// role id and turned into the canonical link of the role, built from the base
// URL of the client and without a request. An empty ref gives "".
func (r Resolvers) RoleSelfLink(ctx context.Context, svc *httpcore.Service, tenant, ref string) (string, error) {
	if ref == "" || IsRoleSelfLink(ref) {
		return ref, nil
	}
	id, err := r.ResolveRole(ctx, tenant, ref)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(svc.Client.BaseURL(), "/") + "/user/roles/" + id, nil
}
