package api

// The requests of the services of step 4c of the change one-crud-shape (users,
// user groups, user roles, trusted certificates, tenants and their options,
// identity, remote access, applications, microservices, login options, UI
// plugins, notification 2, features, retention rules, smart REST templates,
// the data services and the digital twin manager) are the same before and
// after the step: the same method, path, query, content type, accept header and
// body bytes. The identity of a resource is a positional parameter and the body
// is a field of the options.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/currentapplication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/versions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/databroker"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/datahub/jobs"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/dtm"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/remoteaccess_configurations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/retentionrules"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/logintokens"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/systemoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/usagestatisticsfiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/plugins"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
)

// restRequests runs one call against a fresh server and returns the requests it
// made as text: method, path and query, the content type and accept headers
// and the body.
func restRequests(t *testing.T, call func(c *Client) error) []string {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		lines = append(lines, r.Method+" "+r.URL.RequestURI()+" | ct="+r.Header.Get("Content-Type")+
			" | accept="+r.Header.Get("Accept")+" | "+string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/inventory/managedObjects":
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"42","name":"dev01","type":"c8y_Device"}],"statistics":{"currentPage":1,"pageSize":5}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/groupByName/"):
			_, _ = w.Write([]byte(`{"id":"77","name":"admins"}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/trusted-certificates"):
			_, _ = w.Write([]byte(`{"certificates":[{"name":"CA","fingerprint":"ab12","status":"ENABLED"}],"statistics":{"currentPage":1,"pageSize":5}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/service/dtm/assets/externalIds/"):
			_, _ = w.Write([]byte(`{"id":"9"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/application/applications/7":
			_, _ = w.Write([]byte(`{"id":"7","name":"app","config":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/application/applications":
			_, _ = w.Write([]byte(`{"applications":[{"id":"7","name":"app","contextPath":"app","type":"HOSTED"}],"statistics":{"currentPage":1,"pageSize":5}}`))
		default:
			_, _ = w.Write([]byte(`{"id":"7"}`))
		}
	}))
	defer srv.Close()
	c := mustNewClient(ClientOptions{
		BaseURL:          srv.URL,
		SkipTenantLookup: true,
		Auth: authentication.AuthOptions{
			Tenant: "t100", Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	c.Resty().SetRetryWaitTime(0).SetRetryMaxWaitTime(0)
	_ = call(c)
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), lines...)
}

type restCase struct {
	name string
	call func(c *Client) error
}

func restCases() []restCase {
	ctx := context.Background()
	// key order, nesting and numbers which a re-encoding would change
	raw := json.RawMessage(`{"zeta":1,"name":"n","b":[2,1],"a":1.50}`)
	m := map[string]any{"name": "n", "x": 1}
	yes := true
	return []restCase{
		// users
		{"users.Get", func(c *Client) error { return c.Users.Get(ctx, users.GetOptions{ID: "u1"}).Err }},
		{"users.Get tenant", func(c *Client) error {
			return c.Users.Get(ctx, users.GetOptions{ID: "u1", Tenant: "t2", WithCertificates: true}).Err
		}},
		{"users.Create raw", func(c *Client) error { return c.Users.Create(ctx, raw).Err }},
		{"users.Update", func(c *Client) error { return c.Users.Update(ctx, users.UpdateOptions{ID: "u1"}, m).Err }},
		{"users.Update tenant", func(c *Client) error {
			return c.Users.Update(ctx, users.UpdateOptions{ID: "u1", Tenant: "t2"}, raw).Err
		}},
		{"users.Delete", func(c *Client) error { return c.Users.Delete(ctx, users.DeleteOptions{ID: "u1"}).Err }},
		{"users.Delete tenant", func(c *Client) error {
			return c.Users.Delete(ctx, users.DeleteOptions{ID: "u1", Tenant: "t2"}).Err
		}},
		{"currentuser.Get", func(c *Client) error { return c.Users.Current.Get(ctx).Err }},
		{"currentuser.Update", func(c *Client) error { return c.Users.Current.Update(ctx, raw).Err }},
		// user groups
		{"usergroups.Get", func(c *Client) error { return c.UserGroups.Get(ctx, usergroups.GetOptions{ID: "7"}).Err }},
		{"usergroups.Get name", func(c *Client) error {
			return c.UserGroups.Get(ctx, usergroups.GetOptions{ID: "name:admins", Tenant: "t2"}).Err
		}},
		{"usergroups.Create raw", func(c *Client) error { return c.UserGroups.Create(ctx, raw).Err }},
		{"usergroups.Update", func(c *Client) error {
			return c.UserGroups.Update(ctx, usergroups.UpdateOptions{ID: "7", ForceLogout: true}, m).Err
		}},
		{"usergroups.Update name", func(c *Client) error {
			return c.UserGroups.Update(ctx, usergroups.UpdateOptions{ID: "name:admins"}, raw).Err
		}},
		{"usergroups.Delete", func(c *Client) error {
			return c.UserGroups.Delete(ctx, usergroups.DeleteOptions{ID: "7", ForceLogout: true}).Err
		}},
		{"usergroups.Delete name", func(c *Client) error {
			return c.UserGroups.Delete(ctx, usergroups.DeleteOptions{ID: "name:admins", Tenant: "t2"}).Err
		}},
		// user roles
		{"userroles.Get", func(c *Client) error { return c.UserRoles.Get(ctx, userroles.GetOptions{Name: "ROLE_X"}).Err }},
		{"userroles.Inventory.Create", func(c *Client) error { return c.UserRoles.Inventory.Create(ctx, raw).Err }},
		{"userroles.Inventory.Get", func(c *Client) error { return c.UserRoles.Inventory.Get(ctx, "7").Err }},
		{"userroles.Inventory.Update", func(c *Client) error { return c.UserRoles.Inventory.Update(ctx, "7", m).Err }},
		{"userroles.Inventory.Delete", func(c *Client) error { return c.UserRoles.Inventory.Delete(ctx, "7").Err }},
		// trusted certificates
		{"trustedcertificates.Create", func(c *Client) error {
			return c.TrustedCertificates.Create(ctx, trustedcertificates.CreateOptions{AddToTrustStore: &yes}, raw).Err
		}},
		{"trustedcertificates.Create tenant", func(c *Client) error {
			return c.TrustedCertificates.Create(ctx, trustedcertificates.CreateOptions{Tenant: "t2"}, m).Err
		}},
		{"trustedcertificates.Get", func(c *Client) error {
			return c.TrustedCertificates.Get(ctx, trustedcertificates.GetOptions{Fingerprint: "ab12"}).Err
		}},
		{"trustedcertificates.Get tenant", func(c *Client) error {
			return c.TrustedCertificates.Get(ctx, trustedcertificates.GetOptions{Fingerprint: "ab12", Tenant: "t2"}).Err
		}},
		{"trustedcertificates.Update", func(c *Client) error {
			return c.TrustedCertificates.Update(ctx, trustedcertificates.UpdateOptions{Fingerprint: "ab12"}, raw).Err
		}},
		{"trustedcertificates.Delete", func(c *Client) error {
			return c.TrustedCertificates.Delete(ctx, trustedcertificates.DeleteOptions{Fingerprint: "ab12", Tenant: "t2"}).Err
		}},
		{"certificateauthority.GetOrCreate", func(c *Client) error {
			return c.TrustedCertificates.CertificateAuthority.GetOrCreate(ctx, certificateauthority.GetOptions{Tenant: "t2"}).Err
		}},
		{"certificateauthority.Update", func(c *Client) error {
			return c.TrustedCertificates.CertificateAuthority.Update(ctx, certificateauthority.UpdateOptions{Tenant: "t2"}, m).Err
		}},
		// tenant options, system options
		{"tenantoptions.Create", func(c *Client) error { return c.Tenants.Options.Create(ctx, raw).Err }},
		{"tenantoptions.Get", func(c *Client) error {
			return c.Tenants.Options.Get(ctx, tenantoptions.GetOptions{Category: "c8y", Key: "key1"}).Err
		}},
		{"tenantoptions.Update", func(c *Client) error {
			return c.Tenants.Options.Update(ctx, tenantoptions.UpdateOptions{Category: "c8y", Key: "key1", Body: raw}).Err
		}},
		{"tenantoptions.Delete", func(c *Client) error {
			return c.Tenants.Options.Delete(ctx, tenantoptions.DeleteOptions{Category: "c8y", Key: "key1"}).Err
		}},
		{"systemoptions.Get", func(c *Client) error {
			return c.Tenants.SystemOptions.Get(ctx, systemoptions.GetOptions{Category: "c8y", Key: "key1"}).Err
		}},
		// identity
		{"identity.List", func(c *Client) error { return c.Identity.List(ctx, "42").Err }},
		{"identity.Get", func(c *Client) error {
			return c.Identity.Get(ctx, identity.IdentityOptions{ExternalID: "x1", Type: "c8y_Serial"}).Err
		}},
		{"identity.Get default type", func(c *Client) error {
			return c.Identity.Get(ctx, identity.IdentityOptions{ExternalID: "x1"}).Err
		}},
		{"identity.Create", func(c *Client) error {
			return c.Identity.Create(ctx, "42", identity.IdentityOptions{ExternalID: "x1", Type: "c8y_Serial"}).Err
		}},
		{"identity.Create default type", func(c *Client) error {
			return c.Identity.Create(ctx, "42", identity.IdentityOptions{ExternalID: "x1"}).Err
		}},
		{"identity.Delete", func(c *Client) error {
			return c.Identity.Delete(ctx, identity.IdentityOptions{ExternalID: "x1", Type: "c8y_Serial"}).Err
		}},
		// remote access configurations
		{"remoteaccess.Get", func(c *Client) error {
			return c.RemoteAccess.Configurations.Get(ctx, remoteaccess_configurations.GetOptions{ManagedObjectID: "42", ConfigurationID: "3"}).Err
		}},
		{"remoteaccess.Get name", func(c *Client) error {
			return c.RemoteAccess.Configurations.Get(ctx, remoteaccess_configurations.GetOptions{ManagedObjectID: "name:dev01", ConfigurationID: "3"}).Err
		}},
		{"remoteaccess.Update", func(c *Client) error {
			return c.RemoteAccess.Configurations.Update(ctx, remoteaccess_configurations.UpdateOptions{ManagedObjectID: "name:dev01", ConfigurationID: "3", Body: raw}).Err
		}},
		{"remoteaccess.Delete", func(c *Client) error {
			return c.RemoteAccess.Configurations.Delete(ctx, remoteaccess_configurations.DeleteOptions{ManagedObjectID: "42", ConfigurationID: "3"}).Err
		}},
		// tenants
		{"tenants.Create", func(c *Client) error { return c.Tenants.Create(ctx, raw).Err }},
		{"tenants.Get", func(c *Client) error { return c.Tenants.Get(ctx, "t2").Err }},
		{"tenants.Update", func(c *Client) error { return c.Tenants.Update(ctx, "t2", raw).Err }},
		{"logintokens.Create", func(c *Client) error {
			return c.Tenants.LoginTokens.Create(ctx, logintokens.CreateTokenOptions{Tenant: "t2", Username: "u", Password: "p", GrantType: "PASSWORD", TFACode: "1"}).Err
		}},
		{"usagestatisticsfiles.Create", func(c *Client) error {
			return c.Tenants.UsageStatisticsFiles.Create(ctx, usagestatisticsfiles.ListOptions{}).Err
		}},
		{"usagestatisticsfiles.Get", func(c *Client) error { return c.Tenants.UsageStatisticsFiles.Get(ctx, "7").Err }},
		// applications
		{"applications.Get", func(c *Client) error { return c.Applications.Get(ctx, "7").Err }},
		{"applications.Get name", func(c *Client) error { return c.Applications.Get(ctx, "name:app").Err }},
		{"applications.Create", func(c *Client) error { return c.Applications.Create(ctx, raw).Err }},
		{"applications.Update", func(c *Client) error { return c.Applications.Update(ctx, "7", raw).Err }},
		{"applications.Update name", func(c *Client) error { return c.Applications.Update(ctx, "name:app", m).Err }},
		{"currentapplication.Get", func(c *Client) error { return c.Applications.Current.Get(ctx).Err }},
		{"currentapplication.Update", func(c *Client) error { return c.Applications.Current.Update(ctx, raw).Err }},
		{"versions.Update", func(c *Client) error {
			return c.Applications.Versions.Update(ctx, "7", "1.0.0", []string{"latest", "stable"}).Err
		}},
		{"versions.Update nil tags", func(c *Client) error { return c.Applications.Versions.Update(ctx, "7", "1.0.0", nil).Err }},
		// microservices
		{"microservices.Get", func(c *Client) error { return c.Microservices.Get(ctx, "7").Err }},
		{"microservices.Create", func(c *Client) error { return c.Microservices.Create(ctx, raw).Err }},
		{"microservices.Update", func(c *Client) error { return c.Microservices.Update(ctx, "7", m).Err }},
		{"bootstrapuser.Get", func(c *Client) error { return c.Microservices.BootstrapUser.Get(ctx, "7").Err }},
		{"currentmicroservice.Get", func(c *Client) error { return c.Microservices.Current.Get(ctx).Err }},
		{"loggers.Get", func(c *Client) error { return c.Microservices.Loggers.Get(ctx, "ms", "log1").Err }},
		{"loggers.List", func(c *Client) error { return c.Microservices.Loggers.List(ctx, "ms").Err }},
		// login options
		{"loginoptions.Get", func(c *Client) error { return c.LoginOptions.Get(ctx, "OAUTH2").Err }},
		{"loginoptions.Create", func(c *Client) error { return c.LoginOptions.Create(ctx, raw).Err }},
		{"loginoptions.Update", func(c *Client) error { return c.LoginOptions.Update(ctx, "OAUTH2", raw).Err }},
		{"loginoptions.Delete", func(c *Client) error { return c.LoginOptions.Delete(ctx, "OAUTH2").Err }},
		{"accessmappings.List", func(c *Client) error { return c.LoginOptions.AccessMappings.List(ctx, "OAUTH2").Err }},
		{"accessmappings.Get", func(c *Client) error { return c.LoginOptions.AccessMappings.Get(ctx, "OAUTH2", "5").Err }},
		{"accessmappings.Create", func(c *Client) error { return c.LoginOptions.AccessMappings.Create(ctx, "OAUTH2", raw).Err }},
		{"accessmappings.Update", func(c *Client) error { return c.LoginOptions.AccessMappings.Update(ctx, "OAUTH2", "5", m).Err }},
		{"accessmappings.Delete", func(c *Client) error { return c.LoginOptions.AccessMappings.Delete(ctx, "OAUTH2", "5").Err }},
		{"inventoryaccessmappings.List", func(c *Client) error { return c.LoginOptions.InventoryAccessMappings.List(ctx, "OAUTH2").Err }},
		{"inventoryaccessmappings.Get", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Get(ctx, "OAUTH2", "5").Err
		}},
		{"inventoryaccessmappings.Create", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Create(ctx, "OAUTH2", raw).Err
		}},
		{"inventoryaccessmappings.Update", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Update(ctx, "OAUTH2", "5", m).Err
		}},
		{"inventoryaccessmappings.Delete", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Delete(ctx, "OAUTH2", "5").Err
		}},
		// UI plugins
		{"uiplugins.Get", func(c *Client) error { return c.UIPlugins.Get(ctx, "7").Err }},
		{"uiplugins.Create", func(c *Client) error {
			return c.UIPlugins.Create(ctx, &plugins.Plugin{Name: "p", ContextPath: "p", Key: "p-key", Manifest: (&plugins.Manifest{}).WithIsPackage(true)}).Err
		}},
		{"uiplugins.Update", func(c *Client) error { return c.UIPlugins.Update(ctx, "7", raw).Err }},
		{"uiplugins.Delete", func(c *Client) error { return c.UIPlugins.Delete(ctx, "7").Err }},
		{"uiapplicationplugins.List", func(c *Client) error { return c.UIApplicationPlugins.List(ctx, "7").Err }},
		{"uiapplicationplugins.Delete", func(c *Client) error { return c.UIApplicationPlugins.Delete(ctx, "7", "p1", "p2").Err }},
		// notification 2
		{"notification2.Get", func(c *Client) error { return c.Notification2.Get(ctx, "7").Err }},
		{"notification2.Delete", func(c *Client) error { return c.Notification2.Delete(ctx, "7").Err }},
		{"notification2.CreateRaw", func(c *Client) error {
			return c.Notification2.CreateRaw(ctx, map[string]any{"source": map[string]any{"id": "name:dev01"}, "context": "mo", "subscription": "s"}).Err
		}},
		{"notification2.CreateRaw id", func(c *Client) error { return c.Notification2.CreateRaw(ctx, raw).Err }},
		{"notification2.CreateTokenRaw", func(c *Client) error { return c.Notification2.CreateTokenRaw(ctx, raw).Err }},
		// features, retention rules, smart rest templates, data services
		{"features.List", func(c *Client) error { return c.Features.List(ctx).Err }},
		{"features.Get", func(c *Client) error { return c.Features.Get(ctx, "f1").Err }},
		{"features.Update", func(c *Client) error { return c.Features.Update(ctx, "f1", raw).Err }},
		{"features.Delete", func(c *Client) error { return c.Features.Delete(ctx, "f1").Err }},
		{"tenantoverrides.List", func(c *Client) error { return c.Features.Tenants.List(ctx, "f1").Err }},
		{"tenantoverrides.Delete", func(c *Client) error { return c.Features.Tenants.Delete(ctx, "f1").Err }},
		{"retentionrules.Get", func(c *Client) error { return c.RetentionRules.Get(ctx, "7").Err }},
		{"retentionrules.Create", func(c *Client) error { return c.RetentionRules.Create(ctx, raw).Err }},
		{"retentionrules.Update", func(c *Client) error { return c.RetentionRules.Update(ctx, "7", m).Err }},
		{"retentionrules.Delete", func(c *Client) error { return c.RetentionRules.Delete(ctx, "7").Err }},
		{"smartresttemplates.Get", func(c *Client) error { return c.SmartRestTemplates.Get(ctx, "tpl").Err }},
		{"smartresttemplates.Delete", func(c *Client) error { return c.SmartRestTemplates.Delete(ctx, "tpl").Err }},
		{"databroker.Get", func(c *Client) error { return c.DataBroker.Get(ctx, "7").Err }},
		{"databroker.Update", func(c *Client) error { return c.DataBroker.Update(ctx, "7", raw).Err }},
		{"datahub jobs.Get", func(c *Client) error { return c.DataHub.Jobs.Get(ctx, "7").Err }},
		{"datahub jobs.Create", func(c *Client) error { return c.DataHub.Jobs.Create(ctx, raw).Err }},
		{"dataprep rules.Get", func(c *Client) error { return c.DataPreparation.Rules.Get(ctx, "r1").Err }},
		{"dataprep rules.Delete", func(c *Client) error { return c.DataPreparation.Rules.Delete(ctx, "r1").Err }},
		{"dataprep diagnostics.Download", func(c *Client) error { return c.DataPreparation.Diagnostics.Download(ctx).Err }},
		// device registration
		{"registration.Get", func(c *Client) error { return c.Devices.Registration.Get(ctx, "7").Err }},
		{"registration.Delete", func(c *Client) error { return c.Devices.Registration.Delete(ctx, "7").Err }},
		{"registration.Create typed", func(c *Client) error {
			return c.Devices.Registration.Create(ctx, registration.CreateOptions{ID: "dev1", GroupID: "5", Type: "t", EnrollmentToken: "tok"}).Err
		}},
		{"registration.CreateRaw", func(c *Client) error {
			return c.Devices.Registration.CreateRaw(ctx, map[string]any{"id": "dev1", "groupId": "5"}).Err
		}},
		{"registration.CreateRaw group name", func(c *Client) error {
			return c.Devices.Registration.CreateRaw(ctx, map[string]any{"id": "dev1", "groupId": "name:grp"}).Err
		}},
		{"registration.Update typed", func(c *Client) error {
			return c.Devices.Registration.Update(ctx, "7", registration.UpdateOptions{Status: "ACCEPTED", SecurityToken: "s"}).Err
		}},
		{"registration.UpdateRaw", func(c *Client) error { return c.Devices.Registration.UpdateRaw(ctx, "7", raw).Err }},
		{"registration.CreateCredentials typed", func(c *Client) error {
			return c.Devices.Registration.CreateCredentials(ctx, registration.CreateCredentialsOptions{ID: "dev1", SecurityToken: "s"}).Err
		}},
		{"registration.CreateCredentialsRaw", func(c *Client) error {
			return c.Devices.Registration.CreateCredentialsRaw(ctx, raw).Err
		}},
		// digital twin manager
		{"dtm assets.Create", func(c *Client) error {
			return c.DigitalTwin.Assets.Create(ctx, raw, dtm.WriteOptions{FetchTypeFromSource: true}).Err
		}},
		{"dtm assets.Update", func(c *Client) error { return c.DigitalTwin.Assets.Update(ctx, "9", m, dtm.WriteOptions{}).Err }},
		{"dtm assets.GetOrCreate", func(c *Client) error {
			return c.DigitalTwin.Assets.GetOrCreate(ctx, dtm.AssetCreateOptions{ExternalID: "x1", Body: m}).Err
		}},
		{"dtm assets.Upsert", func(c *Client) error {
			return c.DigitalTwin.Assets.Upsert(ctx, dtm.AssetUpsertOptions{AssetCreateOptions: dtm.AssetCreateOptions{ExternalID: "x1", Body: m}, SkipCompare: true}).Err
		}},
		{"dtm subassets.Create", func(c *Client) error { return c.DigitalTwin.Assets.SubAssets.Create(ctx, "9", m).Err }},
		{"dtm subassets.GetOrCreate", func(c *Client) error {
			return c.DigitalTwin.Assets.SubAssets.GetOrCreate(ctx, "9", dtm.AssetCreateOptions{ExternalID: "x2", Body: m}).Err
		}},
		{"dtm linkedseries.Delete", func(c *Client) error {
			return c.DigitalTwin.Assets.LinkedSeries.Delete(ctx, "9", "frag", "ser").Err
		}},
		{"dtm definitions.Create", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Create(ctx, map[string]any{"identifier": "d1", "tags": []string{"a"}}).Err
		}},
		{"dtm definitions.Get", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Get(ctx, "d1", dtm.GetDefinitionOptions{}).Err
		}},
		{"dtm definitions.Update", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Update(ctx, "d1", map[string]any{"identifier": "d1"}, dtm.UpdateDefinitionOptions{}).Err
		}},
		{"dtm definitions.Delete", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Delete(ctx, "d1", dtm.DeleteDefinitionOptions{}).Err
		}},
		{"dtm definitions.GetOrCreate", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.GetOrCreate(ctx, map[string]any{"identifier": "d1"}).Err
		}},
		{"dtm definitions.Upsert", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Upsert(ctx, map[string]any{"identifier": "d1"}).Err
		}},
	}
}

var _ = []any{applications.DeleteOptions{}, currentapplication.Service{}, versions.Service{}, databroker.Service{}, jobs.Service{}, features.Service{}, loginoptions.Service{}, microservices.Service{}, retentionrules.Service{}, tenants.Service{}}

// TestCRUDShape_RestRequestsUnchanged compares the requests of every changed
// call with the ones recorded from the API before the step (restGolden).
func TestCRUDShape_RestRequestsUnchanged(t *testing.T) {
	cases := restCases()
	got := map[string][]string{}
	for _, tc := range cases {
		got[tc.name] = restRequests(t, tc.call)
	}
	if path := os.Getenv("REST_GOLDEN_DUMP"); path != "" {
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		b.WriteString("package api\n\n// restGolden are the requests of restCases recorded before step 4c of the change one-crud-shape.\nvar restGolden = map[string][]string{\n")
		for _, n := range names {
			fmt.Fprintf(&b, "\t%q: {\n", n)
			for _, l := range got[n] {
				fmt.Fprintf(&b, "\t\t%q,\n", l)
			}
			b.WriteString("\t},\n")
		}
		b.WriteString("}\n")
		require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o644))
		return
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want, ok := restGolden[tc.name]
			require.True(t, ok, "no recorded requests")
			assert.Equal(t, want, got[tc.name])
		})
	}
	assert.Len(t, restGolden, len(cases))
}
