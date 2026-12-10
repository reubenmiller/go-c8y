package wsdial

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// failure is UpgradeFailure of a response with the status and the body.
func failure(status int, body string) (int, string) {
	return UpgradeFailure(&http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))})
}

func TestUpgradeFailure(t *testing.T) {
	status, message := failure(403, `{"error":"general/internalError","message":"Access denied"}`)
	assert.Equal(t, 403, status)
	assert.Equal(t, "Access denied", message)

	status, message = failure(502, "  <html>bad gateway</html> \n")
	assert.Equal(t, 502, status)
	assert.Equal(t, "<html>bad gateway</html>", message, "a body that is not JSON is kept as text")

	_, message = failure(500, strings.Repeat("x", 1000))
	assert.Len(t, message, 200)

	status, message = failure(404, "")
	assert.Equal(t, 404, status)
	assert.Empty(t, message)

	status, message = UpgradeFailure(&http.Response{StatusCode: 401})
	assert.Equal(t, 401, status)
	assert.Empty(t, message)

	status, message = UpgradeFailure(nil)
	assert.Zero(t, status)
	assert.Empty(t, message)
}
