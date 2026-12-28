package api_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/configurations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/retentionrules"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
)

// Temporary: prints what the platform answers. Always fails, so that the log is shown.
func Test_UpsertProbe(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	suffix := strings.ToLower(testingutils.RandomString(12))
	secret := testingutils.RandomString(16)
	hide := func(b []byte) string {
		s := strings.ReplaceAll(string(b), secret, "THE-SECRET")
		return regexp.MustCompile(`https?://[^/"]+|t\d{4,}`).ReplaceAllString(s, "HOST")
	}

	device := testcore.CreateDevice(t, client).Data.ID()
	conf := client.RemoteAccess.Configurations
	body := map[string]any{"name": "p" + suffix, "hostname": "127.0.0.1", "port": 22, "protocol": "SSH", "credentialsType": "USER_PASS", "username": "ci", "password": secret}
	created := conf.Create(ctx, device, configurations.CreateOptions{Body: body})
	t.Logf("remote create: %d %s %v", created.HTTPStatus, hide(created.Data.Bytes()), created.Err)
	id := created.Data.ID()
	got := conf.Get(ctx, device, id, configurations.GetOptions{})
	t.Logf("remote get: %d %s %v", got.HTTPStatus, hide(got.Data.Bytes()), got.Err)
	list := conf.List(ctx, device, configurations.ListOptions{})
	for item := range list.Items() {
		t.Logf("remote list item: %s", hide(item.Bytes()))
	}
	delete(body, "password")
	body["port"] = 23
	put := conf.Update(ctx, device, id, configurations.UpdateOptions{Body: body})
	t.Logf("remote put without password: %d %s %v", put.HTTPStatus, hide(put.Data.Bytes()), put.Err)
	conf.Delete(ctx, device, id, configurations.DeleteOptions{})

	user := client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{"userName": "ci_probe_" + suffix, "enabled": false, "email": "CI.Probe@Example.com"}})
	t.Logf("user create: %d %s %v", user.HTTPStatus, hide(user.Data.Bytes()), user.Err)
	upper := client.Users.GetByUsername(ctx, "CI_PROBE_"+strings.ToUpper(suffix), users.GetByUsernameOptions{})
	t.Logf("user in upper case: %d %q %v", upper.HTTPStatus, upper.Data.Username(), upper.Err)
	if user.Err == nil {
		client.Users.Delete(ctx, user.Data.ID(), users.DeleteOptions{})
	}

	group := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{"name": "ci_probe_" + suffix, "description": "a"}})
	other := client.UserGroups.GetByName(ctx, "CI_PROBE_"+strings.ToUpper(suffix), usergroups.GetByNameOptions{})
	t.Logf("group in upper case: %d %q %v", other.HTTPStatus, other.Data.Name(), other.Err)
	if group.Err == nil {
		client.UserGroups.Delete(ctx, group.Data.ID(), usergroups.DeleteOptions{})
	}

	for _, key := range []string{"p" + suffix, "credentials.p" + suffix} {
		option := func(v string) tenantoptions.CreateOptions {
			return tenantoptions.CreateOptions{Body: map[string]any{"category": "ci_upsert", "key": key, "value": v}}
		}
		client.Tenants.Options.Create(ctx, option("1"))
		again := client.Tenants.Options.Create(ctx, option("2"))
		read := client.Tenants.Options.Get(ctx, "ci_upsert", key, tenantoptions.GetOptions{})
		t.Logf("option %s: second create %d %v, value now %q (%d)", key, again.HTTPStatus, again.Err, read.Data.Value(), read.HTTPStatus)
		client.Tenants.Options.Delete(ctx, "ci_upsert", key, tenantoptions.DeleteOptions{})
	}

	rule := client.RetentionRules.Create(ctx, retentionrules.CreateOptions{Body: map[string]any{"dataType": "EVENT", "type": "ci_probe_" + suffix, "maximumAge": 30}})
	t.Logf("rule create: %d %s %v", rule.HTTPStatus, hide(rule.Data.Bytes()), rule.Err)
	if rule.Err == nil {
		twice := client.RetentionRules.Create(ctx, retentionrules.CreateOptions{Body: map[string]any{"dataType": "EVENT", "type": "ci_probe_" + suffix, "maximumAge": 30}})
		t.Logf("same rule again: %d %v", twice.HTTPStatus, twice.Err)
		if twice.Err == nil {
			client.RetentionRules.Delete(ctx, twice.Data.ID(), retentionrules.DeleteOptions{})
		}
		client.RetentionRules.Delete(ctx, rule.Data.ID(), retentionrules.DeleteOptions{})
	}
	t.Error("probe")
}
