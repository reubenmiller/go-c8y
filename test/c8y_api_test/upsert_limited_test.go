package api_test

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_IdentityUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	device := testcore.CreateDevice(t, client).Data.ID()
	other := testcore.CreateDevice(t, client).Data.ID()
	opt := identity.UpsertOptions{Type: "c8y_Serial", ExternalID: "ci_upsert_" + testingutils.RandomString(12)}
	t.Cleanup(func() {
		client.Identity.Delete(context.Background(), opt.Type, opt.ExternalID, identity.DeleteOptions{})
	})

	requireUpsert(t, op.StatusCreated, client.Identity.Upsert(ctx, device, opt))
	requireUpsert(t, op.StatusSkipped, client.Identity.Upsert(ctx, device, opt))

	moved := client.Identity.Upsert(ctx, other, opt)
	assert.ErrorIs(t, moved.Err, api.ErrConflict)
	got := client.Identity.Get(ctx, opt.Type, opt.ExternalID, identity.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, device, got.Data.ManagedObjectID())
}

func Test_TrustedCertificatesUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	keyPEM, err := certutil.MakeEllipticPrivateKeyPEM()
	require.NoError(t, err)
	key, err := certutil.ParsePrivateKeyPEM(keyPEM)
	require.NoError(t, err)
	name := "ci_upsert_" + testingutils.RandomString(12)
	cert, err := certutil.NewSelfSignedCertificate(key, name)
	require.NoError(t, err)
	fingerprint := fmt.Sprintf("%x", sha1.Sum(cert.Raw))
	upsert := func(name, status string) op.Result[string] {
		res := client.TrustedCertificates.Upsert(ctx, trustedcertificates.UpsertOptions{Body: map[string]any{
			"certInPemFormat":         base64.StdEncoding.EncodeToString(cert.Raw),
			"name":                    name,
			"status":                  status,
			"autoRegistrationEnabled": false,
		}})
		return op.Result[string]{Status: res.Status, Err: res.Err, Data: res.Data.Fingerprint()}
	}
	t.Cleanup(func() {
		client.TrustedCertificates.Delete(context.Background(), fingerprint, trustedcertificates.DeleteOptions{})
	})

	created := upsert(name, "DISABLED")
	require.NoError(t, created.Err)
	assert.Equal(t, op.StatusCreated, created.Status)
	assert.Equal(t, fingerprint, created.Data, "the fingerprint of the platform")

	skipped := upsert(name, "DISABLED")
	require.NoError(t, skipped.Err)
	assert.Equal(t, op.StatusSkipped, skipped.Status)

	updated := upsert(name+"_b", "DISABLED")
	require.NoError(t, updated.Err)
	assert.Equal(t, op.StatusUpdated, updated.Status)
	got := client.TrustedCertificates.Get(ctx, fingerprint, trustedcertificates.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, name+"_b", got.Data.Name())

	require.NoError(t, client.TrustedCertificates.Delete(ctx, fingerprint, trustedcertificates.DeleteOptions{}).Err)
}

func Test_SubscriptionsUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	device := testcore.CreateDevice(t, client).Data.ID()
	// a subscription name is letters and digits
	opt := notification2.UpsertOptions{CreateOptions: notification2.CreateOptions{
		Context:            "mo",
		Subscription:       "ciupsert" + testingutils.RandomString(12),
		Source:             device,
		SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarms", "events"}},
	}}
	t.Cleanup(func() {
		client.Notification2.DeleteBySource(context.Background(), notification2.DeleteBySourceOptions{Context: "mo", Source: device})
	})

	created := requireUpsert(t, op.StatusCreated, client.Notification2.Upsert(ctx, opt))
	opt.SubscriptionFilter.APIs = []string{"events", "alarms"}
	requireUpsert(t, op.StatusSkipped, client.Notification2.Upsert(ctx, opt))

	opt.SubscriptionFilter.APIs = []string{"measurements"}
	assert.ErrorIs(t, client.Notification2.Upsert(ctx, opt).Err, notification2.ErrSubscriptionDiffers)

	opt.Replace = true
	replaced := requireUpsert(t, op.StatusUpdated, client.Notification2.Upsert(ctx, opt))
	assert.NotEqual(t, created.Data.ID(), replaced.Data.ID())
	assert.Equal(t, []string{"measurements"}, replaced.Data.SubscriptionFilterAPIs())
	requireUpsert(t, op.StatusSkipped, client.Notification2.Upsert(ctx, opt))

	// the platform has to return each value as it was sent, else a repeated call
	// would replace the subscription again
	opt.Subscription += "b"
	opt.SubscriptionFilter = notification2.SubscriptionFilter{APIs: []string{"events"}, TypeFilter: "'c8y_B' or 'c8y_A'"}
	opt.FragmentsToCopy = []string{"c8y_Two", "c8y_One"}
	opt.Body = map[string]any{"nonPersistent": true}
	full := requireUpsert(t, op.StatusCreated, client.Notification2.Upsert(ctx, opt))
	again := client.Notification2.Upsert(ctx, opt)
	require.NoError(t, again.Err)
	assert.Equal(t, op.StatusSkipped, again.Status, "stored as %s", again.Data.Bytes())
	assert.Equal(t, full.Data.ID(), again.Data.ID())
}

func Test_GroupUsersUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	userName := "ci_upsert_" + strings.ToLower(testingutils.RandomString(12))
	user := client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{
		"userName": userName,
		"enabled":  false,
		"email":    userName + "@example.com",
		"password": "Aa1!" + testingutils.RandomString(16),
	}})
	require.NoError(t, user.Err)
	t.Cleanup(func() { client.Users.Delete(context.Background(), user.Data.ID(), users.DeleteOptions{}) })
	group := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{
		"name": "ci_upsert_" + testingutils.RandomString(12),
	}})
	require.NoError(t, group.Err)
	t.Cleanup(func() {
		client.UserGroups.Delete(context.Background(), group.Data.ID(), usergroups.DeleteOptions{})
	})

	for _, want := range []op.Status{op.StatusCreated, op.StatusSkipped} {
		member := requireUpsert(t, want, client.UserGroups.Users.Upsert(ctx, group.Data.ID(), userName, groupusers.UpsertOptions{}))
		assert.Equal(t, userName, member.Data.ID())
		assert.Equal(t, userName, member.Data.Name())
		assert.Contains(t, member.Data.User().Self(), "/users/"+userName)
		assert.Contains(t, member.Data.Self(), "/groups/"+group.Data.ID()+"/users/"+userName)
	}
}

// The tenant is shared by the live tests, so tenants and the certificate
// authority are only upserted on the fake server.
func Test_TenantsUpsert(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	domain := "ci-upsert-" + strings.ToLower(testingutils.RandomString(8)) + ".example.com"
	body := func(company string) tenants.UpsertOptions {
		return tenants.UpsertOptions{Body: map[string]any{
			"company": company, "adminName": "admin", "adminPass": "Aa1!" + testingutils.RandomString(16),
		}}
	}

	created := requireUpsert(t, op.StatusCreated, client.Tenants.Upsert(ctx, domain, body("a")))
	requireUpsert(t, op.StatusSkipped, client.Tenants.Upsert(ctx, domain, body("a")))
	updated := requireUpsert(t, op.StatusUpdated, client.Tenants.Upsert(ctx, domain, body("b")))
	assert.Equal(t, created.Data.ID(), updated.Data.ID())
}

func Test_CertificateAuthorityUpsert(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	authority := client.TrustedCertificates.CertificateAuthority
	require.NoError(t, authority.Delete(ctx, certificateauthority.DeleteOptions{}).IgnoreNotFound().Err)
	disabled := certificateauthority.UpsertOptions{Status: types.TrustedCertificateStatusDisabled}

	created := requireUpsert(t, op.StatusCreated, authority.Upsert(ctx, disabled))
	assert.Equal(t, types.TrustedCertificateStatusDisabled, created.Data.Status())
	requireUpsert(t, op.StatusSkipped, authority.Upsert(ctx, disabled))
	updated := requireUpsert(t, op.StatusUpdated, authority.Upsert(ctx, certificateauthority.UpsertOptions{Status: types.TrustedCertificateStatusEnabled}))
	assert.Equal(t, types.TrustedCertificateStatusEnabled, updated.Data.Status())
}
