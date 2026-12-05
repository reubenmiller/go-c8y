package membership

import (
	"context"
	"errors"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"resty.dev/v3"
)

func TestUserID(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		"peterpi@example.com": "peterpi@example.com",
		" alice ":             "alice",
		"http://x/user/t1/users/peterpi%40example.com":  "peterpi@example.com",
		"http://x/user/t1/users/peterpi%40example.com/": "peterpi@example.com",
		"http://x/user/t1/users/bad%zz":                 "bad%zz",
	}
	for in, want := range cases {
		if got := UserID(in); got != want {
			t.Errorf("UserID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRoleID(t *testing.T) {
	cases := map[string]string{
		"":                                    "",
		"ROLE_ALARM_READ":                     "ROLE_ALARM_READ",
		"http://x/user/roles/ROLE_ALARM_READ": "ROLE_ALARM_READ",
		`{"id":"ROLE_ALARM_READ","name":"ROLE_ALARM_READ"}`: "ROLE_ALARM_READ",
		`{"role":{"id":"ROLE_ALARM_READ"}}`:                 "ROLE_ALARM_READ",
		`{"other":1}`:                                       `{"other":1}`,
	}
	for in, want := range cases {
		if got := RoleID(in); got != want {
			t.Errorf("RoleID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSelfLinks(t *testing.T) {
	svc := &httpcore.Service{Client: resty.New().SetBaseURL("https://c8y.example.com/")}
	r := Resolvers{}

	got, err := r.UserSelfLink(context.Background(), svc, "t1", "peterpi@example.com")
	if err != nil || got != "https://c8y.example.com/user/t1/users/peterpi%40example.com" {
		t.Errorf("UserSelfLink(id) = %q, %v", got, err)
	}
	if got, err := r.UserSelfLink(context.Background(), svc, "t1", "http://x/user/t9/users/u"); err != nil || got != "http://x/user/t9/users/u" {
		t.Errorf("UserSelfLink(self) = %q, %v: a self link is returned unchanged", got, err)
	}
	if got, err := r.UserSelfLink(context.Background(), svc, "t1", ""); err != nil || got != "" {
		t.Errorf("UserSelfLink(\"\") = %q, %v, want empty", got, err)
	}
	if _, err := r.UserSelfLink(context.Background(), svc, "", "u"); err == nil {
		t.Error("UserSelfLink without a tenant: want an error")
	}

	svc.Tenant = func(context.Context) (string, error) { return "from-client", nil }
	if got, _ := r.UserSelfLink(context.Background(), svc, "", "u"); got != "https://c8y.example.com/user/from-client/users/u" {
		t.Errorf("UserSelfLink with the tenant of the client = %q", got)
	}
	svc.Tenant = func(context.Context) (string, error) { return "", errors.New("lookup failed") }
	if _, err := r.UserSelfLink(context.Background(), svc, "", "u"); err == nil {
		t.Error("UserSelfLink: the error of the tenant lookup is returned")
	}

	if got, err := r.RoleSelfLink(context.Background(), svc, "", "ROLE_ALARM_READ"); err != nil || got != "https://c8y.example.com/user/roles/ROLE_ALARM_READ" {
		t.Errorf("RoleSelfLink(id) = %q, %v", got, err)
	}
	if got, err := r.RoleSelfLink(context.Background(), svc, "", "http://x/user/roles/R"); err != nil || got != "http://x/user/roles/R" {
		t.Errorf("RoleSelfLink(self) = %q, %v", got, err)
	}
	if got, err := r.RoleSelfLink(context.Background(), svc, "", ""); err != nil || got != "" {
		t.Errorf("RoleSelfLink(\"\") = %q, %v", got, err)
	}
}

// The resolvers are used for a reference which is not a self link, and a nil
// resolver leaves the reference as it is.
func TestResolvers(t *testing.T) {
	ctx := context.Background()
	r := Resolvers{
		User:  func(_ context.Context, tenant, ref string) (string, error) { return "user:" + tenant + ":" + ref, nil },
		Group: func(_ context.Context, tenant, ref string) (string, error) { return "group:" + tenant + ":" + ref, nil },
		Role:  func(_ context.Context, tenant, ref string) (string, error) { return "", errors.New("no role " + ref) },
	}
	if got, _ := r.ResolveUser(ctx, "t1", "a"); got != "user:t1:a" {
		t.Errorf("ResolveUser = %q", got)
	}
	if got, _ := r.ResolveUser(ctx, "t1", "http://x/user/t1/users/a%40b"); got != "a@b" {
		t.Errorf("ResolveUser(self link) = %q: a self link is reduced without a resolver", got)
	}
	if got, _ := r.ResolveGroup(ctx, "t1", "g"); got != "group:t1:g" {
		t.Errorf("ResolveGroup = %q", got)
	}
	if got, _ := r.ResolveGroup(ctx, "t1", ""); got != "" {
		t.Errorf("ResolveGroup(\"\") = %q", got)
	}
	if _, err := r.ResolveRole(ctx, "", "ROLE_X"); err == nil {
		t.Error("ResolveRole: the error of the resolver is returned")
	}
	if got, err := r.ResolveRole(ctx, "", "http://x/user/roles/ROLE_X"); err != nil || got != "ROLE_X" {
		t.Errorf("ResolveRole(self link) = %q, %v", got, err)
	}

	var none Resolvers
	for _, got := range []func() (string, error){
		func() (string, error) { return none.ResolveUser(ctx, "", "u") },
		func() (string, error) { return none.ResolveGroup(ctx, "", "u") },
		func() (string, error) { return none.ResolveRole(ctx, "", "u") },
	} {
		if v, err := got(); err != nil || v != "u" {
			t.Errorf("a nil resolver returns the reference: %q, %v", v, err)
		}
	}
}

// FromResolveID gives the tenant of the call to the resolver with the context.
func TestFromResolveID(t *testing.T) {
	var seen string
	resolve := FromResolveID(func(ctx context.Context, ref string, meta map[string]any) (string, error) {
		seen, _ = tenantOfContext(ctx)
		if meta != nil {
			t.Error("the meta of a resolution of the membership services is nil")
		}
		return "id-of-" + ref, nil
	})
	if got, _ := resolve(context.Background(), "t7", "x"); got != "id-of-x" || seen != "t7" {
		t.Errorf("got %q with tenant %q", got, seen)
	}
	seen = "unset"
	_, _ = resolve(context.Background(), "", "x")
	if seen != "" {
		t.Errorf("without a tenant none is put in the context, got %q", seen)
	}
}
