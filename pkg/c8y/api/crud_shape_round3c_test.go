package api

// The requests of the request methods of round 3, part c, of the change
// one-crud-shape (SmartREST templates, tenants and its sub-services, trusted
// certificates, the UI plugins, user groups, user roles and users and its
// sub-services) are the same before and after the step: the same method, path,
// query, content type, accept header and body bytes.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartresttemplates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/currenttenant"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/devicestatistics"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/logintokens"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/restrictedroles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/usagestatistics"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificaterevocationlist"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/applicationplugins"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/plugins"
	ugusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/users"
	urusergroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/usergroups"
	urusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/users"
	usersapi "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser/totp"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/devicepermissions"
)

func drainIterator[T any](it *pagination.Iterator[T]) error {
	for _, err := range it.Items() {
		if err != nil {
			return err
		}
	}
	return nil
}

func round3cCases(t *testing.T) []restCase {
	t.Helper()
	ctx := context.Background()
	raw := json.RawMessage(`{"zeta":1,"name":"n","b":[2,1],"a":1.50}`)
	m := map[string]any{"name": "n", "x": 1}
	t.Chdir(t.TempDir())
	crl := "crl.pem"
	require.NoError(t, os.WriteFile(crl, []byte("-----BEGIN X509 CRL-----\nabc\n-----END X509 CRL-----\n"), 0o600))
	from := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	return []restCase{
		{"smartresttemplates.BindExternalID", func(c *Client) error {
			return c.SmartRestTemplates.BindExternalID(ctx, "7", "xid-1", smartresttemplates.BindExternalIDOptions{}).Err
		}},

		{"tenants.GetTFA", func(c *Client) error { return c.Tenants.GetTFA(ctx, "t2", tenants.GetTFAOptions{}).Err }},
		{"tenants.GetTFA current", func(c *Client) error { return c.Tenants.GetTFA(ctx, "", tenants.GetTFAOptions{}).Err }},
		{"tenants.UpdateTFA map", func(c *Client) error {
			return c.Tenants.UpdateTFA(ctx, "t2", tenants.UpdateTFAOptions{Body: map[string]any{"strategy": "TOTP"}}).Err
		}},
		{"tenants.UpdateTFA raw", func(c *Client) error { return c.Tenants.UpdateTFA(ctx, "t2", tenants.UpdateTFAOptions{Body: raw}).Err }},
		{"tenants.UnsubscribeApplication", func(c *Client) error {
			return c.Tenants.UnsubscribeApplication(ctx, "t2", "7", tenants.UnsubscribeApplicationOptions{}).Err
		}},
		{"currenttenant.GetVersion", func(c *Client) error { return c.Tenants.Current.GetVersion(ctx, currenttenant.GetVersionOptions{}).Err }},
		{"currenttenant.ListApplications", func(c *Client) error {
			return c.Tenants.Current.ListApplications(ctx, currenttenant.ListApplicationsOptions{}).Err
		}},
		{"devicestatistics.ListDaily", func(c *Client) error {
			return c.Tenants.DeviceStatistics.ListDaily(ctx, devicestatistics.ListDailyOptions{Tenant: "t2", Date: "2024-01-02", DeviceID: "7", PaginationOptions: pagination.PaginationOptions{PageSize: 5}}).Err
		}},
		{"devicestatistics.ListMonthly", func(c *Client) error {
			return c.Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListMonthlyOptions{Date: "2024-01-02"}).Err
		}},
		{"devicestatistics.ListAllDaily", func(c *Client) error {
			return drainIterator(c.Tenants.DeviceStatistics.ListAllDaily(ctx, devicestatistics.ListDailyOptions{Tenant: "t2", Date: "2024-01-02", PaginationOptions: pagination.PaginationOptions{PageSize: 5, MaxItems: 5}}))
		}},
		{"devicestatistics.ListAllMonthly", func(c *Client) error {
			return drainIterator(c.Tenants.DeviceStatistics.ListAllMonthly(ctx, devicestatistics.ListMonthlyOptions{Date: "2024-01-02", DeviceID: "7", PaginationOptions: pagination.PaginationOptions{PageSize: 5, MaxItems: 5}}))
		}},
		{"logintokens.CreateWithCertificate", func(c *Client) error {
			return c.Tenants.LoginTokens.CreateWithCertificate(ctx, logintokens.CreateWithCertificateOptions{Tenant: "t2", Chain: []byte("-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----\n"), TFACode: "123456"}).Err
		}},
		{"logintokens.CreateWithCertificate no tfa", func(c *Client) error {
			return c.Tenants.LoginTokens.CreateWithCertificate(ctx, logintokens.CreateWithCertificateOptions{Tenant: "t2", Chain: []byte("pem")}).Err
		}},
		{"restrictedroles.List", func(c *Client) error {
			return c.Tenants.RestrictedRoles.List(ctx, restrictedroles.Options{Tenant: "t2"}).Err
		}},
		{"restrictedroles.Replace", func(c *Client) error {
			return c.Tenants.RestrictedRoles.Replace(ctx, restrictedroles.ReplaceOptions{Tenant: "t2", Roles: []string{"ROLE_A", "ROLE_B"}}).Err
		}},
		{"restrictedroles.Replace nil", func(c *Client) error {
			return c.Tenants.RestrictedRoles.Replace(ctx, restrictedroles.ReplaceOptions{}).Err
		}},
		{"restrictedroles.Add", func(c *Client) error {
			return c.Tenants.RestrictedRoles.Add(ctx, "ROLE_A", restrictedroles.AddOptions{Tenant: "t2"}).Err
		}},
		{"restrictedroles.Remove", func(c *Client) error {
			return c.Tenants.RestrictedRoles.Remove(ctx, "ROLE_A", restrictedroles.RemoveOptions{}).Err
		}},
		{"tenantoptions.ListByCategory", func(c *Client) error {
			return c.Tenants.Options.ListByCategory(ctx, "access", tenantoptions.ListByCategoryOptions{PaginationOptions: pagination.PaginationOptions{PageSize: 5}}).Err
		}},
		{"tenantoptions.UpdateByCategory", func(c *Client) error {
			return c.Tenants.Options.UpdateByCategory(ctx, "access", tenantoptions.UpdateByCategoryOptions{Body: map[string]string{"a": "1", "b": "2"}}).Err
		}},
		{"tenantoptions.UpdateEditableFlag", func(c *Client) error {
			return c.Tenants.Options.UpdateEditableFlag(ctx, "access", "k", tenantoptions.UpdateEditableFlagOptions{TargetTenant: "t2", Editable: true}).Err
		}},
		{"tenantoptions.UpdateEditableFlag false", func(c *Client) error {
			return c.Tenants.Options.UpdateEditableFlag(ctx, "access", "k", tenantoptions.UpdateEditableFlagOptions{}).Err
		}},
		{"usagestatistics.ListTenantSummaries", func(c *Client) error {
			return c.Tenants.UsageStatistics.ListTenantSummaries(ctx, usagestatistics.ListTenantSummariesOptions{DateFrom: from, DateTo: from.Add(48 * time.Hour)}).Err
		}},
		{"usagestatistics.ListTenantSummaries empty", func(c *Client) error {
			return c.Tenants.UsageStatistics.ListTenantSummaries(ctx, usagestatistics.ListTenantSummariesOptions{}).Err
		}},

		{"trustedcertificates.Confirm", func(c *Client) error {
			return c.TrustedCertificates.Confirm(ctx, "ab12", trustedcertificates.ConfirmOptions{Tenant: "t2"}).Err
		}},
		{"trustedcertificates.CreateVerificationCode", func(c *Client) error {
			return c.TrustedCertificates.CreateVerificationCode(ctx, "ab12", trustedcertificates.CreateVerificationCodeOptions{}).Err
		}},
		{"trustedcertificates.Proof", func(c *Client) error {
			return c.TrustedCertificates.Proof(ctx, "ab12", trustedcertificates.ProofOptions{Tenant: "t2", Code: "c0de"}).Err
		}},
		{"trustedcertificates.ProofEndToEnd", func(c *Client) error {
			return c.TrustedCertificates.ProofEndToEnd(ctx, "ab12", trustedcertificates.ProofEndToEndOptions{Code: "c0de"}).Err
		}},
		{"trustedcertificates.CreateMultiple", func(c *Client) error {
			return c.TrustedCertificates.CreateMultiple(ctx, trustedcertificates.CreateMultipleOptions{Tenant: "t2", Body: map[string]any{"certificates": []any{m}}}).Err
		}},
		{"trustedcertificates.CreateMultiple raw", func(c *Client) error {
			no := false
			return c.TrustedCertificates.CreateMultiple(ctx, trustedcertificates.CreateMultipleOptions{AddToTrustStore: &no, Body: raw}).Err
		}},
		{"trustedcertificates.CreateBulk", func(c *Client) error {
			return c.TrustedCertificates.CreateBulk(ctx, trustedcertificates.CreateBulkOptions{Tenant: "t2", Body: map[string]any{"certificates": []any{m}}}).Err
		}},
		{"trustedcertificates.CreateBulk raw", func(c *Client) error {
			return c.TrustedCertificates.CreateBulk(ctx, trustedcertificates.CreateBulkOptions{Body: raw}).Err
		}},
		{"certificateauthority.Renew", func(c *Client) error {
			return c.TrustedCertificates.CertificateAuthority.Renew(ctx, certificateauthority.RenewOptions{}).Err
		}},
		{"certificaterevocationlist.Add", func(c *Client) error {
			return c.TrustedCertificates.RevocationList.Add(ctx, certificaterevocationlist.AddOptions{Body: map[string]any{"crls": []any{m}}}).Err
		}},
		{"certificaterevocationlist.Add raw", func(c *Client) error {
			return c.TrustedCertificates.RevocationList.Add(ctx, certificaterevocationlist.AddOptions{Body: raw}).Err
		}},
		{"certificaterevocationlist.AddFile", func(c *Client) error {
			return c.TrustedCertificates.RevocationList.AddFile(ctx, certificaterevocationlist.AddFileOptions{FilePath: crl, ContentType: "application/pkix-crl"}).Err
		}},

		{"applicationplugins.ListPlugins", func(c *Client) error {
			return c.UIApplicationPlugins.ListPlugins(ctx, "7", applicationplugins.ListPluginsOptions{}).Err
		}},
		{"applicationplugins.Install none", func(c *Client) error {
			return c.UIApplicationPlugins.Install(ctx, "7", applicationplugins.InstallOptions{}).Err
		}},
		{"applicationplugins.Install", func(c *Client) error {
			return c.UIApplicationPlugins.Install(ctx, "7", applicationplugins.InstallOptions{Plugins: []string{"app@1.0.0"}}).Err
		}},
		{"applicationplugins.Replace none", func(c *Client) error {
			return c.UIApplicationPlugins.Replace(ctx, "7", applicationplugins.ReplaceOptions{}).Err
		}},
		{"applicationplugins.Replace", func(c *Client) error {
			return c.UIApplicationPlugins.Replace(ctx, "7", applicationplugins.ReplaceOptions{Plugins: []string{"app", "other"}}).Err
		}},
		{"plugins.Activate", func(c *Client) error { return c.UIPlugins.Activate(ctx, "7", "b9", plugins.ActivateOptions{}).Err }},

		{"usergroups.users.AssignUser", func(c *Client) error {
			return c.UserGroups.Users.AssignUser(ctx, ugusers.AssignUserOptions{GroupID: "7", Tenant: "t2", Body: map[string]any{"user": map[string]any{"self": "http://x/user/t2/users/u1"}}}).Err
		}},
		{"usergroups.users.AssignUser raw", func(c *Client) error {
			return c.UserGroups.Users.AssignUser(ctx, ugusers.AssignUserOptions{GroupID: "7", Body: raw}).Err
		}},
		{"userroles.usergroups.AssignRole", func(c *Client) error {
			return c.UserRoles.Groups.AssignRole(ctx, urusergroups.AssignRoleOptions{GroupID: "7", Tenant: "t2", Body: map[string]any{"role": map[string]any{"self": "http://x/user/roles/ROLE_A"}}}).Err
		}},
		{"userroles.usergroups.AssignRole raw", func(c *Client) error {
			return c.UserRoles.Groups.AssignRole(ctx, urusergroups.AssignRoleOptions{GroupID: "7", Body: raw}).Err
		}},
		{"userroles.users.AssignRole", func(c *Client) error {
			return c.UserRoles.Users.AssignRole(ctx, urusers.AssignRoleOptions{UserID: "u1", Tenant: "t2", Body: map[string]any{"role": map[string]any{"self": "http://x/user/roles/ROLE_A"}}}).Err
		}},
		{"userroles.users.AssignRole raw", func(c *Client) error {
			return c.UserRoles.Users.AssignRole(ctx, urusers.AssignRoleOptions{UserID: "u1", Body: raw}).Err
		}},

		{"users.GetTFA", func(c *Client) error { return c.Users.GetTFA(ctx, "u1", usersapi.GetTFAOptions{Tenant: "t2"}).Err }},
		{"users.GetTFA current tenant", func(c *Client) error { return c.Users.GetTFA(ctx, "u1", usersapi.GetTFAOptions{}).Err }},
		{"users.ListGroupsWithUser", func(c *Client) error {
			return c.Users.ListGroupsWithUser(ctx, usersapi.ListGroupsWithUserOptions{UserID: "u1", Tenant: "t2", PaginationOptions: pagination.PaginationOptions{PageSize: 5}}).Err
		}},
		{"users.ListAllGroupsWithUser", func(c *Client) error {
			return drainIterator(c.Users.ListAllGroupsWithUser(ctx, usersapi.ListGroupsWithUserOptions{UserID: "u1", PaginationOptions: pagination.PaginationOptions{PageSize: 5, MaxItems: 5}}))
		}},
		{"users.Logout", func(c *Client) error { return c.Users.Logout(ctx, usersapi.LogoutOptions{}).Err }},
		{"users.LogoutAllUsers", func(c *Client) error { return c.Users.LogoutAllUsers(ctx, "t2", usersapi.LogoutAllUsersOptions{}).Err }},
		{"users.RevokeTOTPSecret", func(c *Client) error {
			return c.Users.RevokeTOTPSecret(ctx, "u1", usersapi.RevokeTOTPSecretOptions{Tenant: "t2"}).Err
		}},
		{"currentuser.SetRequiredAuthType", func(c *Client) error {
			return c.Users.Current.SetRequiredAuthType(ctx, "NONE", currentuser.SetRequiredAuthTypeOptions{}).Err
		}},
		{"totp.GenerateSecret", func(c *Client) error {
			return c.Users.Current.TOTP.GenerateSecret(ctx, totp.GenerateSecretOptions{}).Err
		}},
		{"totp.GetActivity", func(c *Client) error { return c.Users.Current.TOTP.GetActivity(ctx, totp.GetActivityOptions{}).Err }},
		{"totp.SetActivity true", func(c *Client) error {
			return c.Users.Current.TOTP.SetActivity(ctx, totp.SetActivityOptions{Active: true}).Err
		}},
		{"totp.SetActivity false", func(c *Client) error { return c.Users.Current.TOTP.SetActivity(ctx, totp.SetActivityOptions{}).Err }},
		{"totp.VerifyCode", func(c *Client) error {
			return c.Users.Current.TOTP.VerifyCode(ctx, "123456", totp.VerifyCodeOptions{}).Err
		}},

		{"devicepermissions.GetDevicePermissions", func(c *Client) error {
			return c.Users.DevicePermissions.GetDevicePermissions(ctx, "7", devicepermissions.GetDevicePermissionsOptions{}).Err
		}},
		{"devicepermissions.UpdateDevicePermissions", func(c *Client) error {
			return c.Users.DevicePermissions.UpdateDevicePermissions(ctx, "7", devicepermissions.UpdateDevicePermissionsOptions{Body: map[string]any{"users": []any{m}}}).Err
		}},
		{"devicepermissions.UpdateDevicePermissions raw", func(c *Client) error {
			return c.Users.DevicePermissions.UpdateDevicePermissions(ctx, "7", devicepermissions.UpdateDevicePermissionsOptions{Body: raw}).Err
		}},
		{"devicepermissions.ListInventoryRoleAssignments", func(c *Client) error {
			return c.Users.DevicePermissions.ListInventoryRoleAssignments(ctx, devicepermissions.ListInventoryRoleAssignmentsOptions{UserScopedOptions: devicepermissions.UserScopedOptions{Tenant: "t2", UserID: "u1"}, PaginationOptions: pagination.PaginationOptions{PageSize: 5}}).Err
		}},
		{"devicepermissions.ListAllInventoryRoleAssignments", func(c *Client) error {
			return drainIterator(c.Users.DevicePermissions.ListAllInventoryRoleAssignments(ctx, devicepermissions.ListInventoryRoleAssignmentsOptions{UserScopedOptions: devicepermissions.UserScopedOptions{UserID: "u1"}, PaginationOptions: pagination.PaginationOptions{PageSize: 5, MaxItems: 5}}))
		}},
		{"devicepermissions.AssignInventoryRole", func(c *Client) error {
			return c.Users.DevicePermissions.AssignInventoryRole(ctx, devicepermissions.AssignInventoryRoleOptions{UserScopedOptions: devicepermissions.UserScopedOptions{Tenant: "t2", UserID: "u1"}, Body: map[string]any{"managedObject": "7", "roles": []any{map[string]any{"id": 1}}}}).Err
		}},
		{"devicepermissions.AssignInventoryRole raw", func(c *Client) error {
			return c.Users.DevicePermissions.AssignInventoryRole(ctx, devicepermissions.AssignInventoryRoleOptions{UserScopedOptions: devicepermissions.UserScopedOptions{UserID: "u1"}, Body: raw}).Err
		}},
		{"devicepermissions.GetInventoryRoleAssignment", func(c *Client) error {
			return c.Users.DevicePermissions.GetInventoryRoleAssignment(ctx, "5", devicepermissions.GetInventoryRoleAssignmentOptions{UserScopedOptions: devicepermissions.UserScopedOptions{Tenant: "t2", UserID: "u1"}}).Err
		}},
		{"devicepermissions.UpdateInventoryRoleAssignment", func(c *Client) error {
			return c.Users.DevicePermissions.UpdateInventoryRoleAssignment(ctx, "5", devicepermissions.UpdateInventoryRoleAssignmentOptions{UserScopedOptions: devicepermissions.UserScopedOptions{UserID: "u1"}, Body: map[string]any{"managedObject": "7"}}).Err
		}},
		{"devicepermissions.UpdateInventoryRoleAssignment raw", func(c *Client) error {
			return c.Users.DevicePermissions.UpdateInventoryRoleAssignment(ctx, "5", devicepermissions.UpdateInventoryRoleAssignmentOptions{UserScopedOptions: devicepermissions.UserScopedOptions{UserID: "u1"}, Body: raw}).Err
		}},
		{"devicepermissions.DeleteInventoryRoleAssignment", func(c *Client) error {
			return c.Users.DevicePermissions.DeleteInventoryRoleAssignment(ctx, "5", devicepermissions.DeleteInventoryRoleAssignmentOptions{UserScopedOptions: devicepermissions.UserScopedOptions{Tenant: "t2", UserID: "u1"}}).Err
		}},
	}
}

// TestRound3c_RequestsUnchanged compares the requests of every changed call
// with the ones recorded from the API before the step (round3cGolden).
func TestRound3c_RequestsUnchanged(t *testing.T) {
	cases := round3cCases(t)
	got := map[string][]string{}
	for _, tc := range cases {
		got[tc.name] = round3aRequests(t, tc.call)
	}
	if path := os.Getenv("ROUND3C_GOLDEN_DUMP"); path != "" {
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		b.WriteString("package api\n\n// round3cGolden are the requests of round3cCases recorded before round 3, part c, of the change one-crud-shape.\nvar round3cGolden = map[string][]string{\n")
		for _, n := range names {
			fmt.Fprintf(&b, "\t%q: {\n", n)
			for _, l := range got[n] {
				fmt.Fprintf(&b, "\t\t%q,\n", l)
			}
			b.WriteString("\t},\n")
		}
		b.WriteString("}\n")
		require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o600))
		return
	}
	for _, tc := range cases {
		want, ok := round3cGolden[tc.name]
		if assert.True(t, ok, "no golden for %s", tc.name) {
			assert.Equal(t, want, got[tc.name], tc.name)
		}
	}
	assert.Len(t, round3cGolden, len(cases))
}

// TestRound3c_DevicePermissionsResolvesDevice checks that the managed object of
// the device permissions is resolved like the Source of the other services: an
// id is used as it is, a resolver form is looked up first.
func TestRound3c_DevicePermissionsResolvesDevice(t *testing.T) {
	ctx := context.Background()
	lines := restRequests(t, func(c *Client) error {
		return c.Users.DevicePermissions.GetDevicePermissions(ctx, "name:dev01", devicepermissions.GetDevicePermissionsOptions{}).Err
	})
	require.Len(t, lines, 2)
	assert.True(t, strings.HasPrefix(lines[0], "GET /inventory/managedObjects?"), lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "GET /user/devicePermissions/42 |"), lines[1])

	lines = restRequests(t, func(c *Client) error {
		return c.Users.DevicePermissions.UpdateDevicePermissions(ctx, "name:dev01", devicepermissions.UpdateDevicePermissionsOptions{Body: map[string]any{"users": []any{}}}).Err
	})
	require.Len(t, lines, 2)
	assert.True(t, strings.HasPrefix(lines[1], "PUT /user/devicePermissions/42 |"), lines[1])
	assert.True(t, strings.HasSuffix(lines[1], "{\"users\":[]}\n"), lines[1])
}

// TestRound3c_ProofEndToEndSignsWithKey checks the requests of the proof of
// possession with a private key: the certificate is read, a new verification
// code is requested (its usable time has passed) and the signed code is sent.
func TestRound3c_ProofEndToEndSignsWithKey(t *testing.T) {
	ctx := context.Background()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	keyFile := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600))

	lines := restRequests(t, func(c *Client) error {
		return c.TrustedCertificates.ProofEndToEnd(ctx, "ab12", trustedcertificates.ProofEndToEndOptions{Tenant: "t2", PrivateKey: keyFile}).Err
	})
	require.Len(t, lines, 3)
	assert.True(t, strings.HasPrefix(lines[0], "GET /tenant/tenants/t2/trusted-certificates/ab12 |"), lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "POST /tenant/tenants/t2/trusted-certificates-pop/ab12/verification-code |"), lines[1])
	assert.True(t, strings.HasPrefix(lines[2], "POST /tenant/tenants/t2/trusted-certificates-pop/ab12/pop |"), lines[2])
	assert.Contains(t, lines[2], `"proofOfPossessionSignedVerificationCode":"`)
}

// TestRound3c_CreateBodyIsOption checks that CreateMultiple and CreateBulk send
// the body of their options, and that the body of CreateOptions is not used by
// them.
func TestRound3c_CreateBodyIsOption(t *testing.T) {
	ctx := context.Background()
	lines := restRequests(t, func(c *Client) error {
		return c.TrustedCertificates.CreateMultiple(ctx, trustedcertificates.CreateMultipleOptions{Body: map[string]any{"certificates": []any{}}}).Err
	})
	require.Len(t, lines, 1)
	assert.True(t, strings.HasSuffix(lines[0], `{"certificates":[]}`+"\n"), lines[0])

	lines = restRequests(t, func(c *Client) error {
		return c.TrustedCertificates.CreateBulk(ctx, trustedcertificates.CreateBulkOptions{Body: json.RawMessage(`{"certificates":[]}`)}).Err
	})
	require.Len(t, lines, 1)
	assert.True(t, strings.HasPrefix(lines[0], "POST /tenant/tenants/t100/trusted-certificates/bulk |"), lines[0])
	assert.True(t, strings.HasSuffix(lines[0], `{"certificates":[]}`+"\n"), lines[0])
}
