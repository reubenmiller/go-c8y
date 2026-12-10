package wsdial

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func respond(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

// failure is UpgradeFailure, which closes the body of the response.
func failure(resp *http.Response) (int, string) {
	return UpgradeFailure(resp) //nolint:bodyclose // UpgradeFailure closes the body
}

func TestUpgradeFailure(t *testing.T) {
	status, message := failure(respond(403, `{"error":"general/internalError","message":"Access denied"}`))
	assert.Equal(t, 403, status)
	assert.Equal(t, "Access denied", message)

	status, message = failure(respond(502, "  <html>bad gateway</html> \n"))
	assert.Equal(t, 502, status)
	assert.Equal(t, "<html>bad gateway</html>", message, "a body that is not JSON is kept as text")

	_, message = failure(respond(500, strings.Repeat("x", 1000)))
	assert.Len(t, message, 200)

	status, message = failure(respond(404, ""))
	assert.Equal(t, 404, status)
	assert.Empty(t, message)

	status, message = failure(&http.Response{StatusCode: 401})
	assert.Equal(t, 401, status)
	assert.Empty(t, message)

	status, message = failure(nil)
	assert.Zero(t, status)
	assert.Empty(t, message)
}
