package managedobjects_test

import (
	"context"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CreateWithBinary does not panic when arguments are left empty.
func TestCreateWithBinaryEmptyArguments(t *testing.T) {
	srv := fakeserver.New(t)
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: srv.URL(),
		Auth:    authentication.Basic("t12345", "admin", "admin-pass"),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	file := core.UploadFileOptions{Reader: strings.NewReader("x"), Name: "a.txt"}
	cases := map[string]managedobjects.CreateWithBinaryOptions{
		"nothing":           {},
		"url without body":  {File: file, SetURLField: true},
		"link without body": {File: core.UploadFileOptions{Reader: strings.NewReader("x"), Name: "b.txt"}, AddChildAddition: true},
	}
	for name, opt := range cases {
		t.Run(name, func(t *testing.T) {
			assert.NotPanics(t, func() {
				_ = client.ManagedObjects.CreateWithBinary(context.Background(), opt)
			})
		})
	}
	assert.NotPanics(t, func() {
		_ = client.ManagedObjects.CreateWithBinary(api.WithDryRun(context.Background(), true), cases["url without body"])
	})
}
