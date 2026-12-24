package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
)

// An upload of a path of white space is an error and not a panic
func Test_UploadBlankFilePath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL})
	require.NoError(t, err)

	result := client.Binaries.Create(context.Background(), binaries.CreateOptions{FilePath: " "})
	assert.Error(t, result.Err)
	event := client.Events.Binaries.Create(context.Background(), "1", eventbinaries.CreateOptions{FilePath: " "})
	assert.Error(t, event.Err)
}
