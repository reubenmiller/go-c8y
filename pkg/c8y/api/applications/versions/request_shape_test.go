package versions

import (
	"context"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"resty.dev/v3"
)

// The file part of an upload has the name of the file, not its local path.
func TestCreateSendsNoLocalPath(t *testing.T) {
	var filename string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			if part.FormName() == "applicationBinary" {
				_, disposition, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
				filename = disposition["filename"]
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.0.0"}`))
	}))
	defer ts.Close()

	dir := t.TempDir()
	file := filepath.Join(dir, "app.zip")
	require.NoError(t, os.WriteFile(file, []byte("zip"), 0o600))

	svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})
	res := svc.Create(context.Background(), "1", CreateOptions{Version: "1.0.0", File: UploadFileOptions{FilePath: file}})
	require.NoError(t, res.Err)
	assert.Equal(t, "app.zip", filename)
}

// An update of the tags asks for one version, as go-c8y-cli v2.60.0 did.
func TestUpdateAcceptHeader(t *testing.T) {
	var accept string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.0.0"}`))
	}))
	defer ts.Close()

	svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})
	res := svc.Update(context.Background(), "1", "1.0.0", UpdateOptions{Tags: []string{"a"}})
	require.NoError(t, res.Err)
	assert.Equal(t, "application/vnd.com.nsn.cumulocity.applicationVersion+json", accept)
}
