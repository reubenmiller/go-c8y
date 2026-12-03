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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/dataprep"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/dtm"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features/tenantoverrides"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions/accessmappings"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions/inventoryaccessmappings"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices/bootstrapuser"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices/currentmicroservice"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices/loggers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/remoteaccess_configurations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/retentionrules"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartresttemplates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/logintokens"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/systemoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/usagestatisticsfiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/applicationplugins"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/plugins"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles"
	inventoryroles "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/inventory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser"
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
		{"users.Get", func(c *Client) error { return c.Users.Get(ctx, "u1", users.GetOptions{}).Err }},
		{"users.Get tenant", func(c *Client) error {
			return c.Users.Get(ctx, "u1", users.GetOptions{Tenant: "t2", WithCertificates: true}).Err
		}},
		{"users.Create raw", func(c *Client) error { return c.Users.Create(ctx, users.CreateOptions{Body: raw}).Err }},
		{"users.Update", func(c *Client) error { return c.Users.Update(ctx, "u1", users.UpdateOptions{Body: m}).Err }},
		{"users.Update tenant", func(c *Client) error {
			return c.Users.Update(ctx, "u1", users.UpdateOptions{Tenant: "t2", Body: raw}).Err
		}},
		{"users.Delete", func(c *Client) error { return c.Users.Delete(ctx, "u1", users.DeleteOptions{}).Err }},
		{"users.Delete tenant", func(c *Client) error {
			return c.Users.Delete(ctx, "u1", users.DeleteOptions{Tenant: "t2"}).Err
		}},
		{"currentuser.Get", func(c *Client) error { return c.Users.Current.Get(ctx, currentuser.GetOptions{}).Err }},
		{"currentuser.Update", func(c *Client) error { return c.Users.Current.Update(ctx, currentuser.UpdateOptions{Body: raw}).Err }},
		// user groups
		{"usergroups.Get", func(c *Client) error { return c.UserGroups.Get(ctx, "7", usergroups.GetOptions{}).Err }},
		{"usergroups.Get name", func(c *Client) error {
			return c.UserGroups.Get(ctx, "name:admins", usergroups.GetOptions{Tenant: "t2"}).Err
		}},
		{"usergroups.Create raw", func(c *Client) error { return c.UserGroups.Create(ctx, usergroups.CreateOptions{Body: raw}).Err }},
		{"usergroups.Update", func(c *Client) error {
			return c.UserGroups.Update(ctx, "7", usergroups.UpdateOptions{ForceLogout: true, Body: m}).Err
		}},
		{"usergroups.Update name", func(c *Client) error {
			return c.UserGroups.Update(ctx, "name:admins", usergroups.UpdateOptions{Body: raw}).Err
		}},
		{"usergroups.Delete", func(c *Client) error {
			return c.UserGroups.Delete(ctx, "7", usergroups.DeleteOptions{ForceLogout: true}).Err
		}},
		{"usergroups.Delete name", func(c *Client) error {
			return c.UserGroups.Delete(ctx, "name:admins", usergroups.DeleteOptions{Tenant: "t2"}).Err
		}},
		// user roles
		{"userroles.Get", func(c *Client) error { return c.UserRoles.Get(ctx, "ROLE_X", userroles.GetOptions{}).Err }},
		{"userroles.Inventory.Create", func(c *Client) error {
			return c.UserRoles.Inventory.Create(ctx, inventoryroles.CreateOptions{Body: raw}).Err
		}},
		{"userroles.Inventory.Get", func(c *Client) error { return c.UserRoles.Inventory.Get(ctx, "7", inventoryroles.GetOptions{}).Err }},
		{"userroles.Inventory.Update", func(c *Client) error {
			return c.UserRoles.Inventory.Update(ctx, "7", inventoryroles.UpdateOptions{Body: m}).Err
		}},
		{"userroles.Inventory.Delete", func(c *Client) error {
			return c.UserRoles.Inventory.Delete(ctx, "7", inventoryroles.DeleteOptions{}).Err
		}},
		// trusted certificates
		{"trustedcertificates.Create", func(c *Client) error {
			return c.TrustedCertificates.Create(ctx, trustedcertificates.CreateOptions{AddToTrustStore: &yes, Body: raw}).Err
		}},
		{"trustedcertificates.Create tenant", func(c *Client) error {
			return c.TrustedCertificates.Create(ctx, trustedcertificates.CreateOptions{Tenant: "t2", Body: m}).Err
		}},
		{"trustedcertificates.Get", func(c *Client) error {
			return c.TrustedCertificates.Get(ctx, "ab12", trustedcertificates.GetOptions{}).Err
		}},
		{"trustedcertificates.Get tenant", func(c *Client) error {
			return c.TrustedCertificates.Get(ctx, "ab12", trustedcertificates.GetOptions{Tenant: "t2"}).Err
		}},
		{"trustedcertificates.Update", func(c *Client) error {
			return c.TrustedCertificates.Update(ctx, "ab12", trustedcertificates.UpdateOptions{Body: raw}).Err
		}},
		{"trustedcertificates.Delete", func(c *Client) error {
			return c.TrustedCertificates.Delete(ctx, "ab12", trustedcertificates.DeleteOptions{Tenant: "t2"}).Err
		}},
		{"certificateauthority.GetOrCreate", func(c *Client) error {
			return c.TrustedCertificates.CertificateAuthority.GetOrCreate(ctx, certificateauthority.CreateOptions{Tenant: "t2"}).Err
		}},
		{"certificateauthority.Update", func(c *Client) error {
			return c.TrustedCertificates.CertificateAuthority.Update(ctx, certificateauthority.UpdateOptions{Tenant: "t2", Body: m}).Err
		}},
		// tenant options, system options
		{"tenantoptions.Create", func(c *Client) error {
			return c.Tenants.Options.Create(ctx, tenantoptions.CreateOptions{Body: raw}).Err
		}},
		{"tenantoptions.Get", func(c *Client) error {
			return c.Tenants.Options.Get(ctx, "c8y", "key1", tenantoptions.GetOptions{}).Err
		}},
		{"tenantoptions.Update", func(c *Client) error {
			return c.Tenants.Options.Update(ctx, "c8y", "key1", tenantoptions.UpdateOptions{Body: raw}).Err
		}},
		{"tenantoptions.Delete", func(c *Client) error {
			return c.Tenants.Options.Delete(ctx, "c8y", "key1", tenantoptions.DeleteOptions{}).Err
		}},
		{"systemoptions.Get", func(c *Client) error {
			return c.Tenants.SystemOptions.Get(ctx, "c8y", "key1", systemoptions.GetOptions{}).Err
		}},
		// identity
		{"identity.List", func(c *Client) error { return c.Identity.List(ctx, "42", identity.ListOptions{}).Err }},
		{"identity.Get", func(c *Client) error {
			return c.Identity.Get(ctx, "c8y_Serial", "x1", identity.GetOptions{}).Err
		}},
		{"identity.Get default type", func(c *Client) error {
			return c.Identity.Get(ctx, "", "x1", identity.GetOptions{}).Err
		}},
		{"identity.Create", func(c *Client) error {
			return c.Identity.Create(ctx, "42", identity.CreateOptions{ExternalID: "x1", Type: "c8y_Serial"}).Err
		}},
		{"identity.Create default type", func(c *Client) error {
			return c.Identity.Create(ctx, "42", identity.CreateOptions{ExternalID: "x1"}).Err
		}},
		{"identity.Delete", func(c *Client) error {
			return c.Identity.Delete(ctx, "c8y_Serial", "x1", identity.DeleteOptions{}).Err
		}},
		// remote access configurations
		{"remoteaccess.Get", func(c *Client) error {
			return c.RemoteAccess.Configurations.Get(ctx, "42", "3", remoteaccess_configurations.GetOptions{}).Err
		}},
		{"remoteaccess.Get name", func(c *Client) error {
			return c.RemoteAccess.Configurations.Get(ctx, "name:dev01", "3", remoteaccess_configurations.GetOptions{}).Err
		}},
		{"remoteaccess.Update", func(c *Client) error {
			return c.RemoteAccess.Configurations.Update(ctx, "name:dev01", "3", remoteaccess_configurations.UpdateOptions{Body: raw}).Err
		}},
		{"remoteaccess.Delete", func(c *Client) error {
			return c.RemoteAccess.Configurations.Delete(ctx, "42", "3", remoteaccess_configurations.DeleteOptions{}).Err
		}},
		// tenants
		{"tenants.Create", func(c *Client) error { return c.Tenants.Create(ctx, tenants.CreateOptions{Body: raw}).Err }},
		{"tenants.Get", func(c *Client) error { return c.Tenants.Get(ctx, "t2", tenants.GetOptions{}).Err }},
		{"tenants.Update", func(c *Client) error { return c.Tenants.Update(ctx, "t2", tenants.UpdateOptions{Body: raw}).Err }},
		{"logintokens.Create", func(c *Client) error {
			return c.Tenants.LoginTokens.Create(ctx, logintokens.CreateOptions{Tenant: "t2", Username: "u", Password: "p", GrantType: "PASSWORD", TFACode: "1"}).Err
		}},
		{"usagestatisticsfiles.Create", func(c *Client) error {
			return c.Tenants.UsageStatisticsFiles.Create(ctx, usagestatisticsfiles.CreateOptions{}).Err
		}},
		{"usagestatisticsfiles.Get", func(c *Client) error {
			return c.Tenants.UsageStatisticsFiles.Get(ctx, "7", usagestatisticsfiles.GetOptions{}).Err
		}},
		// applications
		{"applications.Get", func(c *Client) error { return c.Applications.Get(ctx, "7", applications.GetOptions{}).Err }},
		{"applications.Get name", func(c *Client) error { return c.Applications.Get(ctx, "name:app", applications.GetOptions{}).Err }},
		{"applications.Create", func(c *Client) error { return c.Applications.Create(ctx, applications.CreateOptions{Body: raw}).Err }},
		{"applications.Update", func(c *Client) error {
			return c.Applications.Update(ctx, "7", applications.UpdateOptions{Body: raw}).Err
		}},
		{"applications.Update name", func(c *Client) error {
			return c.Applications.Update(ctx, "name:app", applications.UpdateOptions{Body: m}).Err
		}},
		{"currentapplication.Get", func(c *Client) error { return c.Applications.Current.Get(ctx, currentapplication.GetOptions{}).Err }},
		{"currentapplication.Update", func(c *Client) error {
			return c.Applications.Current.Update(ctx, currentapplication.UpdateOptions{Body: raw}).Err
		}},
		{"versions.Update", func(c *Client) error {
			return c.Applications.Versions.Update(ctx, "7", "1.0.0", versions.UpdateOptions{Tags: []string{"latest", "stable"}}).Err
		}},
		{"versions.Update nil tags", func(c *Client) error {
			return c.Applications.Versions.Update(ctx, "7", "1.0.0", versions.UpdateOptions{}).Err
		}},
		// microservices
		{"microservices.Get", func(c *Client) error { return c.Microservices.Get(ctx, "7", microservices.GetOptions{}).Err }},
		{"microservices.Create", func(c *Client) error { return c.Microservices.Create(ctx, microservices.CreateOptions{Body: raw}).Err }},
		{"microservices.Update", func(c *Client) error {
			return c.Microservices.Update(ctx, "7", microservices.UpdateOptions{Body: m}).Err
		}},
		{"bootstrapuser.Get", func(c *Client) error {
			return c.Microservices.BootstrapUser.Get(ctx, "7", bootstrapuser.GetOptions{}).Err
		}},
		{"currentmicroservice.Get", func(c *Client) error { return c.Microservices.Current.Get(ctx, currentmicroservice.GetOptions{}).Err }},
		{"loggers.Get", func(c *Client) error { return c.Microservices.Loggers.Get(ctx, "ms", "log1", loggers.GetOptions{}).Err }},
		{"loggers.List", func(c *Client) error { return c.Microservices.Loggers.List(ctx, "ms", loggers.ListOptions{}).Err }},
		// login options
		{"loginoptions.Get", func(c *Client) error { return c.LoginOptions.Get(ctx, "OAUTH2", loginoptions.GetOptions{}).Err }},
		{"loginoptions.Create", func(c *Client) error { return c.LoginOptions.Create(ctx, loginoptions.CreateOptions{Body: raw}).Err }},
		{"loginoptions.Update", func(c *Client) error {
			return c.LoginOptions.Update(ctx, "OAUTH2", loginoptions.UpdateOptions{Body: raw}).Err
		}},
		{"loginoptions.Delete", func(c *Client) error { return c.LoginOptions.Delete(ctx, "OAUTH2", loginoptions.DeleteOptions{}).Err }},
		{"accessmappings.List", func(c *Client) error {
			return c.LoginOptions.AccessMappings.List(ctx, "OAUTH2", accessmappings.ListOptions{}).Err
		}},
		{"accessmappings.Get", func(c *Client) error {
			return c.LoginOptions.AccessMappings.Get(ctx, "OAUTH2", "5", accessmappings.GetOptions{}).Err
		}},
		{"accessmappings.Create", func(c *Client) error {
			return c.LoginOptions.AccessMappings.Create(ctx, "OAUTH2", accessmappings.CreateOptions{Body: raw}).Err
		}},
		{"accessmappings.Update", func(c *Client) error {
			return c.LoginOptions.AccessMappings.Update(ctx, "OAUTH2", "5", accessmappings.UpdateOptions{Body: m}).Err
		}},
		{"accessmappings.Delete", func(c *Client) error {
			return c.LoginOptions.AccessMappings.Delete(ctx, "OAUTH2", "5", accessmappings.DeleteOptions{}).Err
		}},
		{"inventoryaccessmappings.List", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.List(ctx, "OAUTH2", inventoryaccessmappings.ListOptions{}).Err
		}},
		{"inventoryaccessmappings.Get", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Get(ctx, "OAUTH2", "5", inventoryaccessmappings.GetOptions{}).Err
		}},
		{"inventoryaccessmappings.Create", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Create(ctx, "OAUTH2", inventoryaccessmappings.CreateOptions{Body: raw}).Err
		}},
		{"inventoryaccessmappings.Update", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Update(ctx, "OAUTH2", "5", inventoryaccessmappings.UpdateOptions{Body: m}).Err
		}},
		{"inventoryaccessmappings.Delete", func(c *Client) error {
			return c.LoginOptions.InventoryAccessMappings.Delete(ctx, "OAUTH2", "5", inventoryaccessmappings.DeleteOptions{}).Err
		}},
		// UI plugins
		{"uiplugins.Get", func(c *Client) error { return c.UIPlugins.Get(ctx, "7", plugins.GetOptions{}).Err }},
		{"uiplugins.Create", func(c *Client) error {
			return c.UIPlugins.Create(ctx, plugins.CreateOptions{Body: &plugins.Plugin{Name: "p", ContextPath: "p", Key: "p-key", Manifest: (&plugins.Manifest{}).WithIsPackage(true)}}).Err
		}},
		{"uiplugins.Update", func(c *Client) error { return c.UIPlugins.Update(ctx, "7", plugins.UpdateOptions{Body: raw}).Err }},
		{"uiplugins.Delete", func(c *Client) error { return c.UIPlugins.Delete(ctx, "7", plugins.DeleteOptions{}).Err }},
		{"uiapplicationplugins.List", func(c *Client) error {
			return c.UIApplicationPlugins.List(ctx, "7", applicationplugins.ListOptions{}).Err
		}},
		{"uiapplicationplugins.Delete", func(c *Client) error {
			return c.UIApplicationPlugins.Delete(ctx, "7", applicationplugins.DeleteOptions{Plugins: []string{"p1", "p2"}}).Err
		}},
		// notification 2
		{"notification2.Get", func(c *Client) error { return c.Notification2.Get(ctx, "7", notification2.GetOptions{}).Err }},
		{"notification2.Delete", func(c *Client) error { return c.Notification2.Delete(ctx, "7", notification2.DeleteOptions{}).Err }},
		{"notification2.CreateRaw", func(c *Client) error {
			return c.Notification2.Create(ctx, notification2.CreateOptions{Body: map[string]any{"source": map[string]any{"id": "name:dev01"}, "context": "mo", "subscription": "s"}}).Err
		}},
		{"notification2.CreateRaw id", func(c *Client) error { return c.Notification2.Create(ctx, notification2.CreateOptions{Body: raw}).Err }},
		{"notification2.CreateTokenRaw", func(c *Client) error {
			return c.Notification2.CreateToken(ctx, notification2.CreateTokenOptions{Body: raw}).Err
		}},
		// features, retention rules, smart rest templates, data services
		{"features.List", func(c *Client) error { return c.Features.List(ctx, features.ListOptions{}).Err }},
		{"features.Get", func(c *Client) error { return c.Features.Get(ctx, "f1", features.GetOptions{}).Err }},
		{"features.Update", func(c *Client) error { return c.Features.Update(ctx, "f1", features.UpdateOptions{Body: raw}).Err }},
		{"features.Delete", func(c *Client) error { return c.Features.Delete(ctx, "f1", features.DeleteOptions{}).Err }},
		{"tenantoverrides.List", func(c *Client) error { return c.Features.Tenants.List(ctx, "f1", tenantoverrides.ListOptions{}).Err }},
		{"tenantoverrides.Delete", func(c *Client) error {
			return c.Features.Tenants.Delete(ctx, "f1", tenantoverrides.DeleteOptions{}).Err
		}},
		{"retentionrules.Get", func(c *Client) error { return c.RetentionRules.Get(ctx, "7", retentionrules.GetOptions{}).Err }},
		{"retentionrules.Create", func(c *Client) error {
			return c.RetentionRules.Create(ctx, retentionrules.CreateOptions{Body: raw}).Err
		}},
		{"retentionrules.Update", func(c *Client) error {
			return c.RetentionRules.Update(ctx, "7", retentionrules.UpdateOptions{Body: m}).Err
		}},
		{"retentionrules.Delete", func(c *Client) error { return c.RetentionRules.Delete(ctx, "7", retentionrules.DeleteOptions{}).Err }},
		{"smartresttemplates.Get", func(c *Client) error {
			return c.SmartRestTemplates.Get(ctx, "tpl", smartresttemplates.GetOptions{}).Err
		}},
		{"smartresttemplates.Delete", func(c *Client) error {
			return c.SmartRestTemplates.Delete(ctx, "tpl", smartresttemplates.DeleteOptions{}).Err
		}},
		{"databroker.Get", func(c *Client) error { return c.DataBroker.Get(ctx, "7", databroker.GetOptions{}).Err }},
		{"databroker.Update", func(c *Client) error { return c.DataBroker.Update(ctx, "7", databroker.UpdateOptions{Body: raw}).Err }},
		{"datahub jobs.Get", func(c *Client) error { return c.DataHub.Jobs.Get(ctx, "7", jobs.GetOptions{}).Err }},
		{"datahub jobs.Create", func(c *Client) error { return c.DataHub.Jobs.Create(ctx, jobs.CreateOptions{Body: raw}).Err }},
		{"dataprep rules.Get", func(c *Client) error { return c.DataPreparation.Rules.Get(ctx, "r1", dataprep.GetOptions{}).Err }},
		{"dataprep rules.Delete", func(c *Client) error { return c.DataPreparation.Rules.Delete(ctx, "r1", dataprep.DeleteOptions{}).Err }},
		{"dataprep diagnostics.Download", func(c *Client) error {
			return c.DataPreparation.Diagnostics.Download(ctx, dataprep.DownloadOptions{}).Err
		}},
		// device registration
		{"registration.Get", func(c *Client) error { return c.Devices.Registration.Get(ctx, "7", registration.GetOptions{}).Err }},
		{"registration.Delete", func(c *Client) error {
			return c.Devices.Registration.Delete(ctx, "7", registration.DeleteOptions{}).Err
		}},
		{"registration.Create typed", func(c *Client) error {
			return c.Devices.Registration.Create(ctx, registration.CreateOptions{ID: "dev1", GroupID: "5", Type: "t", EnrollmentToken: "tok"}).Err
		}},
		{"registration.CreateRaw", func(c *Client) error {
			return c.Devices.Registration.Create(ctx, registration.CreateOptions{Body: map[string]any{"id": "dev1", "groupId": "5"}}).Err
		}},
		{"registration.CreateRaw group name", func(c *Client) error {
			return c.Devices.Registration.Create(ctx, registration.CreateOptions{Body: map[string]any{"id": "dev1", "groupId": "name:grp"}}).Err
		}},
		{"registration.Update typed", func(c *Client) error {
			return c.Devices.Registration.Update(ctx, "7", registration.UpdateOptions{Status: "ACCEPTED", SecurityToken: "s"}).Err
		}},
		{"registration.UpdateRaw", func(c *Client) error {
			return c.Devices.Registration.Update(ctx, "7", registration.UpdateOptions{Body: raw}).Err
		}},
		{"registration.CreateCredentials typed", func(c *Client) error {
			return c.Devices.Registration.CreateCredentials(ctx, "dev1", registration.CreateCredentialsOptions{SecurityToken: "s"}).Err
		}},
		{"registration.CreateCredentialsRaw", func(c *Client) error {
			return c.Devices.Registration.CreateCredentials(ctx, "", registration.CreateCredentialsOptions{Body: raw}).Err
		}},
		// digital twin manager
		{"dtm assets.Create", func(c *Client) error {
			return c.DigitalTwin.Assets.Create(ctx, dtm.CreateOptions{Body: raw, WriteOptions: dtm.WriteOptions{FetchTypeFromSource: true}}).Err
		}},
		{"dtm assets.Update", func(c *Client) error { return c.DigitalTwin.Assets.Update(ctx, "9", dtm.UpdateOptions{Body: m}).Err }},
		{"dtm assets.GetOrCreate", func(c *Client) error {
			return c.DigitalTwin.Assets.GetOrCreate(ctx, "x1", dtm.CreateOptions{Body: m}).Err
		}},
		{"dtm assets.Upsert", func(c *Client) error {
			return c.DigitalTwin.Assets.Upsert(ctx, "x1", dtm.CreateOptions{Body: m, SkipCompare: true}).Err
		}},
		{"dtm subassets.Create", func(c *Client) error {
			return c.DigitalTwin.Assets.SubAssets.Create(ctx, "9", dtm.CreateOptions{Body: m}).Err
		}},
		{"dtm subassets.GetOrCreate", func(c *Client) error {
			return c.DigitalTwin.Assets.SubAssets.GetOrCreate(ctx, "9", "x2", dtm.CreateOptions{Body: m}).Err
		}},
		{"dtm linkedseries.Delete", func(c *Client) error {
			return c.DigitalTwin.Assets.LinkedSeries.Delete(ctx, "9", "frag", "ser", dtm.DeleteOptions{}).Err
		}},
		{"dtm definitions.Create", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Create(ctx, dtm.CreateOptions{Body: map[string]any{"identifier": "d1", "tags": []string{"a"}}}).Err
		}},
		{"dtm definitions.Get", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Get(ctx, "d1", dtm.GetDefinitionOptions{}).Err
		}},
		{"dtm definitions.Update", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Update(ctx, "d1", dtm.UpdateDefinitionOptions{Body: map[string]any{"identifier": "d1"}}).Err
		}},
		{"dtm definitions.Delete", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Delete(ctx, "d1", dtm.DeleteDefinitionOptions{}).Err
		}},
		{"dtm definitions.GetOrCreate", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.GetOrCreate(ctx, dtm.CreateOptions{Body: map[string]any{"identifier": "d1"}}).Err
		}},
		{"dtm definitions.Upsert", func(c *Client) error {
			return c.DigitalTwin.Definitions.Assets.Upsert(ctx, dtm.CreateOptions{Body: map[string]any{"identifier": "d1"}}).Err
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

// A typed field which is set is written over the Body, a reference in the Body
// is resolved, and the tenant of a create comes from the options.
func TestRestBody_TypedFieldsOverBody(t *testing.T) {
	ctx := context.Background()
	body := func(lines []string) map[string]any {
		t.Helper()
		require.NotEmpty(t, lines)
		last := lines[len(lines)-1]
		_, raw, ok := strings.Cut(last, " | accept=application/json | ")
		require.True(t, ok, last)
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &m), raw)
		return m
	}

	t.Run("device request", func(t *testing.T) {
		lines := restRequests(t, func(c *Client) error {
			return c.Devices.Registration.Create(ctx, registration.CreateOptions{
				Body:    map[string]any{"id": "dev1", "groupId": "name:grp", "extra": "kept"},
				GroupID: "name:other", Type: "t",
			}).Err
		})
		// the typed group replaces the one of the body, and is resolved
		assert.Equal(t, map[string]any{"id": "dev1", "groupId": "42", "extra": "kept", "type": "t"}, body(lines))
		assert.Contains(t, lines[0], "other")
	})
	t.Run("device request update", func(t *testing.T) {
		lines := restRequests(t, func(c *Client) error {
			return c.Devices.Registration.Update(ctx, "7", registration.UpdateOptions{
				Body: map[string]any{"securityToken": "a", "extra": "kept"}, Status: "ACCEPTED", SecurityToken: "b",
			}).Err
		})
		assert.Equal(t, map[string]any{"securityToken": "b", "extra": "kept", "status": "ACCEPTED"}, body(lines))
	})
	t.Run("subscription", func(t *testing.T) {
		lines := restRequests(t, func(c *Client) error {
			return c.Notification2.Create(ctx, notification2.CreateOptions{
				Body:    map[string]any{"source": map[string]any{"id": "name:dev01"}, "context": "mo", "subscription": "s"},
				Context: "tenant",
			}).Err
		})
		assert.Equal(t, map[string]any{"source": map[string]any{"id": "42"}, "context": "tenant", "subscription": "s"}, body(lines))
	})
	t.Run("token without the default subscriber", func(t *testing.T) {
		lines := restRequests(t, func(c *Client) error {
			return c.Notification2.CreateToken(ctx, notification2.CreateTokenOptions{
				Body: map[string]any{"subscription": "s", "type": "mqtt"}, ExpiresInMinutes: 5,
			}).Err
		})
		assert.Equal(t, map[string]any{"subscription": "s", "type": "mqtt", "expiresInMinutes": float64(5)}, body(lines))
	})
	t.Run("credentials", func(t *testing.T) {
		lines := restRequests(t, func(c *Client) error {
			return c.Devices.Registration.CreateCredentials(ctx, "dev1", registration.CreateCredentialsOptions{
				Body: map[string]any{"id": "a"},
			}).Err
		})
		assert.Equal(t, map[string]any{"id": "dev1"}, body(lines))
	})
}

func TestRestIdentity_TenantFromOptions(t *testing.T) {
	ctx := context.Background()
	path := func(lines []string) string {
		require.NotEmpty(t, lines)
		method, rest, _ := strings.Cut(lines[len(lines)-1], " ")
		p, _, _ := strings.Cut(rest, " ")
		return method + " " + p
	}
	for _, tc := range []struct {
		name string
		call func(c *Client) error
		want string
	}{
		{"users.Get", func(c *Client) error { return c.Users.Get(ctx, "jdoe", users.GetOptions{Tenant: "t2"}).Err }, "GET /user/t2/users/jdoe"},
		{"users.Create", func(c *Client) error {
			return c.Users.Create(ctx, users.CreateOptions{Tenant: "t2", Body: map[string]any{"userName": "x"}}).Err
		}, "POST /user/t2/users"},
		{"usergroups.Create", func(c *Client) error {
			return c.UserGroups.Create(ctx, usergroups.CreateOptions{Tenant: "t2", Body: map[string]any{"name": "x"}}).Err
		}, "POST /user/t2/groups"},
		{"usergroups.Delete", func(c *Client) error {
			return c.UserGroups.Delete(ctx, "7", usergroups.DeleteOptions{Tenant: "t2"}).Err
		}, "DELETE /user/t2/groups/7"},
		{"trustedcertificates.Get", func(c *Client) error {
			return c.TrustedCertificates.Get(ctx, "ab12", trustedcertificates.GetOptions{Tenant: "t2"}).Err
		}, "GET /tenant/tenants/t2/trusted-certificates/ab12"},
		{"tenantoptions.Get", func(c *Client) error {
			return c.Tenants.Options.Get(ctx, "c8y", "key1", tenantoptions.GetOptions{}).Err
		}, "GET /tenant/options/c8y/key1"},
		{"identity.Get", func(c *Client) error {
			return c.Identity.Get(ctx, "c8y_Serial", "ABC", identity.GetOptions{}).Err
		}, "GET /identity/externalIds/c8y_Serial/ABC"},
		{"remoteaccess.Get", func(c *Client) error {
			return c.RemoteAccess.Configurations.Get(ctx, "42", "3", remoteaccess_configurations.GetOptions{}).Err
		}, "GET /service/remoteaccess/devices/42/configurations/3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, path(restRequests(t, tc.call)))
		})
	}
}
