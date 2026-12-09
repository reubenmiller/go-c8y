package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	ugusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	urgroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/rolegroups"
	urusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	usersapi "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/devicepermissions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The membership services (usergroups/groupusers, userroles/roleusers and
// userroles/rolegroups) take the outer resource and the member as positional
// references, resolve them and build the reference body (openspec/changes/shape-residue-and-docs,
// design D1). The tests send each call in a dry run, so what the platform
// would receive is what the test reads, and record the requests which really
// go out (the lookups of the references).

// membershipRecorder answers the group lookup and counts the requests which
// are sent.
type membershipRecorder struct {
	mu    sync.Mutex
	paths []string
	url   string
}

func (r *membershipRecorder) sent() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.paths...)
}

func newMembershipClient(t *testing.T, tenant string) (*Client, *membershipRecorder) {
	t.Helper()
	rec := &membershipRecorder{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.mu.Lock()
		rec.paths = append(rec.paths, r.Method+" "+r.URL.Path)
		rec.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/groupByName/mygroup"):
			_, _ = w.Write([]byte(`{"id":"42","name":"mygroup"}`))
		case strings.Contains(r.URL.Path, "/groupByName/"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"general/internalError","message":"no such group"}`))
		case strings.HasSuffix(r.URL.Path, "/tenant/currentTenant"):
			_, _ = w.Write([]byte(`{"name":"looked-up"}`))
		case strings.HasSuffix(r.URL.Path, "/user/roles"):
			_, _ = w.Write([]byte(`{"roles":[{"id":"ROLE_ALARM_ADMIN","name":"ROLE_ALARM_ADMIN"},{"id":"ROLE_ALARM_READ","name":"ROLE_ALARM_READ"}]}`))
		case strings.HasSuffix(r.URL.Path, "/user/"+tenant+"/users"):
			_, _ = w.Write([]byte(`{"users":[{"id":"alice@example.com","userName":"alice@example.com"}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(ts.Close)
	rec.url = ts.URL
	c := mustNewClient(ClientOptions{
		BaseURL: ts.URL,
		Auth: authentication.AuthOptions{
			Tenant: tenant, Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	t.Cleanup(func() { _ = c.Close() })
	return c, rec
}

// sentRequest is what a dry run would have sent.
type sentRequest struct {
	method, path, body string
}

// dryRun returns a context which hands the dry-run request to the returned
// function.
func dryRun(ctx context.Context) (context.Context, func() sentRequest) {
	var got sentRequest
	ctx = WithDryRun(ctx, true)
	ctx = WithDryRunHandler(ctx, func(r *http.Request) {
		got = sentRequest{method: r.Method, path: r.URL.Path}
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			got.body = string(b)
		}
	})
	return ctx, func() sentRequest { return got }
}

func TestMembership_AssignUser(t *testing.T) {
	ctx := context.Background()

	t.Run("a user id becomes the self link of the user, escaped, without a lookup", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		res := c.UserGroups.Users.AssignUser(dctx, "7", "peterpi@example.com", ugusers.AssignUserOptions{})
		require.NoError(t, res.Err)
		assert.Equal(t, http.MethodPost, got().method)
		assert.Equal(t, "/user/t100/groups/7/users", got().path)
		assert.JSONEq(t, `{"user":{"self":"`+rec.url+`/user/t100/users/peterpi%40example.com"}}`, got().body)
		assert.Empty(t, rec.sent(), "an id and a user id need no request")
	})

	t.Run("a self link is sent unchanged", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		self := "https://other.example.com/user/t2/users/peterpi%40example.com"
		require.NoError(t, c.UserGroups.Users.AssignUser(dctx, "7", self, ugusers.AssignUserOptions{}).Err)
		assert.JSONEq(t, `{"user":{"self":"`+self+`"}}`, got().body)
		assert.Empty(t, rec.sent())
	})

	t.Run("a name: group is resolved with one lookup", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.Users.AssignUser(dctx, "name:mygroup", "alice", ugusers.AssignUserOptions{}).Err)
		assert.Equal(t, "/user/t100/groups/42/users", got().path)
		assert.Equal(t, []string{"GET /user/t100/groupByName/mygroup"}, rec.sent())
	})

	t.Run("a group which matches nothing is an error and nothing is sent", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		res := c.UserGroups.Users.AssignUser(dctx, "name:nogroup", "alice", ugusers.AssignUserOptions{})
		require.Error(t, res.Err)
		assert.ErrorIs(t, res.Err, ErrNameNotFound)
		assert.Empty(t, got().method, "no request was built")
		assert.Equal(t, []string{"GET /user/t100/groupByName/nogroup"}, rec.sent())
	})

	t.Run("a user name with a wildcard is resolved to the first match", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.Users.AssignUser(dctx, "7", "ali*", ugusers.AssignUserOptions{}).Err)
		assert.JSONEq(t, `{"user":{"self":"`+rec.url+`/user/t100/users/alice%40example.com"}}`, got().body)
		assert.Equal(t, []string{"GET /user/t100/users"}, rec.sent())
	})

	t.Run("an empty user sends the body as it is", func(t *testing.T) {
		c, _ := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		body := `{"user":{"self":"http://x/user/t100/users/u1"}}`
		require.NoError(t, c.UserGroups.Users.AssignUser(dctx, "7", "", ugusers.AssignUserOptions{Body: []byte(body)}).Err)
		assert.Equal(t, body, got().body)
	})

	t.Run("the body of the template keeps its other keys", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.Users.AssignUser(dctx, "7", "u1", ugusers.AssignUserOptions{Body: map[string]any{"note": "x"}}).Err)
		assert.JSONEq(t, `{"note":"x","user":{"self":"`+rec.url+`/user/t100/users/u1"}}`, got().body)
	})

	t.Run("the Tenant option is the tenant of the self link and of the path", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.Users.AssignUser(dctx, "7", "u1", ugusers.AssignUserOptions{Tenant: "t2"}).Err)
		assert.Equal(t, "/user/t2/groups/7/users", got().path)
		assert.JSONEq(t, `{"user":{"self":"`+rec.url+`/user/t2/users/u1"}}`, got().body)
	})

	t.Run("a client without a tenant looks it up once, unless nothing is sent", func(t *testing.T) {
		c, rec := newMembershipClient(t, "")
		res := c.UserGroups.Users.AssignUser(WithDryRun(ctx, true), "7", "u1", ugusers.AssignUserOptions{})
		require.Error(t, res.Err, "a dry run looks nothing up, so the tenant of the self link is not known")
		assert.Contains(t, res.Err.Error(), "tenant")
		assert.Empty(t, rec.sent())

		// a call which sends looks the tenant up (GET /tenant/currentTenant) once
		// before it builds the link
		dctx, got := dryRun(ctx)
		require.NoError(t, c.ResolveTenant(ctx))
		require.NoError(t, c.UserGroups.Users.AssignUser(dctx, "7", "u1", ugusers.AssignUserOptions{}).Err)
		assert.JSONEq(t, `{"user":{"self":"`+rec.url+`/user/looked-up/users/u1"}}`, got().body)
		assert.Equal(t, []string{"GET /tenant/currentTenant"}, rec.sent())
	})
}

func TestMembership_UnassignAndList(t *testing.T) {
	ctx := context.Background()
	c, _ := newMembershipClient(t, "t100")

	t.Run("UnassignUser reduces a self link to the user id", func(t *testing.T) {
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.Users.UnassignUser(dctx, "7", "http://x/user/t100/users/peterpi%40example.com", ugusers.UnassignUserOptions{}).Err)
		assert.Equal(t, http.MethodDelete, got().method)
		assert.Equal(t, "/user/t100/groups/7/users/peterpi@example.com", got().path)
	})

	t.Run("UnassignUser resolves the group name", func(t *testing.T) {
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.Users.UnassignUser(dctx, "name:mygroup", "alice", ugusers.UnassignUserOptions{}).Err)
		assert.Equal(t, "/user/t100/groups/42/users/alice", got().path)
	})

	t.Run("a group which matches nothing stops List, ListAll and UnassignUser", func(t *testing.T) {
		dctx, _ := dryRun(ctx)
		assert.Error(t, c.UserGroups.Users.List(dctx, "name:nogroup", ugusers.ListOptions{}).Err)
		assert.Error(t, c.UserGroups.Users.UnassignUser(dctx, "name:nogroup", "u1", ugusers.UnassignUserOptions{}).Err)
		assert.Error(t, drainIterator(c.UserGroups.Users.ListAll(dctx, "name:nogroup", ugusers.ListOptions{})))
	})

	t.Run("List takes the group", func(t *testing.T) {
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.Users.List(dctx, "name:mygroup", ugusers.ListOptions{}).Err)
		assert.Equal(t, "/user/t100/groups/42/users", got().path)
	})

	t.Run("ListByUser and ListGroupsWithUser take the user", func(t *testing.T) {
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserGroups.ListByUser(dctx, "http://x/user/t100/users/peterpi%40example.com", usergroups.ListByUserOptions{}).Err)
		assert.Equal(t, "/user/t100/users/peterpi@example.com/groups", got().path)
		require.NoError(t, c.Users.ListGroupsWithUser(dctx, "peterpi@example.com", usersapi.ListGroupsWithUserOptions{}).Err)
		assert.Equal(t, "/user/t100/users/peterpi@example.com/groups", got().path)
		require.NoError(t, drainIterator(c.Users.ListAllGroupsWithUser(dctx, "peterpi@example.com", usersapi.ListGroupsWithUserOptions{})))
	})

	t.Run("the inventory role methods of the device permissions take the user", func(t *testing.T) {
		dctx, got := dryRun(ctx)
		require.NoError(t, c.Users.DevicePermissions.ListInventoryRoleAssignments(dctx, "http://x/user/t100/users/peterpi%40example.com", devicepermissions.ListInventoryRoleAssignmentsOptions{}).Err)
		assert.Equal(t, "/user/t100/users/peterpi@example.com/roles/inventory", got().path)
		require.NoError(t, c.Users.DevicePermissions.DeleteInventoryRoleAssignment(dctx, "alice", "5", devicepermissions.DeleteInventoryRoleAssignmentOptions{}).Err)
		assert.Equal(t, "/user/t100/users/alice/roles/inventory/5", got().path)
	})
}

func TestMembership_Roles(t *testing.T) {
	ctx := context.Background()

	t.Run("a role id becomes the self link of the role, without a lookup", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserRoles.Users.AssignRole(dctx, "alice", "ROLE_ALARM_READ", urusers.AssignRoleOptions{}).Err)
		assert.Equal(t, "/user/t100/users/alice/roles", got().path)
		assert.JSONEq(t, `{"role":{"self":"`+rec.url+`/user/roles/ROLE_ALARM_READ"}}`, got().body)
		assert.Empty(t, rec.sent())
	})

	t.Run("a self link of the role is sent unchanged", func(t *testing.T) {
		c, _ := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		self := "http://x/user/roles/ROLE_ALARM_READ"
		require.NoError(t, c.UserRoles.Groups.AssignRole(dctx, "7", self, urgroups.AssignRoleOptions{}).Err)
		assert.JSONEq(t, `{"role":{"self":"`+self+`"}}`, got().body)
	})

	t.Run("a role name with a wildcard resolves to the first match, the group name is resolved", func(t *testing.T) {
		c, rec := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserRoles.Groups.AssignRole(dctx, "name:mygroup", "ROLE_ALARM_*", urgroups.AssignRoleOptions{}).Err)
		assert.Equal(t, "/user/t100/groups/42/roles", got().path)
		assert.JSONEq(t, `{"role":{"self":"`+rec.url+`/user/roles/ROLE_ALARM_ADMIN"}}`, got().body)
		assert.Equal(t, []string{"GET /user/t100/groupByName/mygroup", "GET /user/roles"}, rec.sent())
	})

	t.Run("a role which matches nothing is an error", func(t *testing.T) {
		c, _ := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		res := c.UserRoles.Users.AssignRole(dctx, "alice", "ROLE_NOTHING_*", urusers.AssignRoleOptions{})
		require.Error(t, res.Err)
		assert.Empty(t, got().method)
	})

	t.Run("an empty role sends the body as it is", func(t *testing.T) {
		c, _ := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		body := `{"role":{"self":"http://x/user/roles/ROLE_A"}}`
		require.NoError(t, c.UserRoles.Users.AssignRole(dctx, "alice", "", urusers.AssignRoleOptions{Body: []byte(body)}).Err)
		assert.Equal(t, body, got().body)
	})

	t.Run("UnassignRole reduces a self link to the role id", func(t *testing.T) {
		c, _ := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserRoles.Users.UnassignRole(dctx, "alice", "http://x/user/roles/ROLE_ALARM_READ", urusers.UnassignRoleOptions{}).Err)
		assert.Equal(t, "/user/t100/users/alice/roles/ROLE_ALARM_READ", got().path)
		require.NoError(t, c.UserRoles.Groups.UnassignRole(dctx, "name:mygroup", "ROLE_ALARM_READ", urgroups.UnassignRoleOptions{}).Err)
		assert.Equal(t, "/user/t100/groups/42/roles/ROLE_ALARM_READ", got().path)
	})

	t.Run("List and ListAll take the user and the group", func(t *testing.T) {
		c, _ := newMembershipClient(t, "t100")
		dctx, got := dryRun(ctx)
		require.NoError(t, c.UserRoles.Users.List(dctx, "alice", urusers.ListOptions{}).Err)
		assert.Equal(t, "/user/t100/users/alice/roles", got().path)
		require.NoError(t, drainIterator(c.UserRoles.Groups.ListAll(dctx, "name:mygroup", urgroups.ListOptions{})))
		assert.Equal(t, "/user/t100/groups/42/roles", got().path)
		assert.Error(t, c.UserRoles.Groups.List(dctx, "name:nogroup", urgroups.ListOptions{}).Err)
		assert.Error(t, c.UserRoles.Groups.UnassignRole(dctx, "name:nogroup", "R", urgroups.UnassignRoleOptions{}).Err)
		assert.Error(t, c.UserRoles.Users.UnassignRole(dctx, "alice", "ROLE_NOTHING_*", urusers.UnassignRoleOptions{}).Err)
	})

}

// The by-name lookups send one request, whatever the name.
func TestMembership_ByNameSendsOneRequest(t *testing.T) {
	ctx := context.Background()
	c, rec := newMembershipClient(t, "t100")

	require.NoError(t, c.Users.GetByUsername(ctx, "jdoe", usersapi.GetByUsernameOptions{}).Err)
	assert.Equal(t, []string{"GET /user/t100/userByName/jdoe"}, rec.sent())

	require.NoError(t, c.UserGroups.GetByName(ctx, "mygroup", usergroups.GetByNameOptions{}).Err)
	assert.Equal(t, []string{"GET /user/t100/userByName/jdoe", "GET /user/t100/groupByName/mygroup"}, rec.sent())
}
