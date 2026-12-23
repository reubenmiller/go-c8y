package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
)

// A Body replaces the body made of Editable.
func Test_TenantOptions_UpdateEditableFlagBody(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	// the result depends on the server: the request is what is exercised here
	// (see TestUpdateEditableFlagBody for the body which is sent)
	client.Tenants.Options.UpdateEditableFlag(context.Background(), "category", "key", tenantoptions.UpdateEditableFlagOptions{
		Body: map[string]any{"editable": "true"},
	})
}
