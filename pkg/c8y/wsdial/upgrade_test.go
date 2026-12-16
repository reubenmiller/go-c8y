package wsdial

import (
	"fmt"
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
	assert.Len(t, message, 300)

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

// jettyPage is the error page of the platform's Jetty (the live probe of round 10).
func jettyPage(status int, message string) string {
	return fmt.Sprintf(`<html>
<head>
<meta http-equiv="Content-Type" content="text/html;charset=ISO-8859-1"/>
<title>Error %[1]d %[2]s</title>
</head>
<body><h2>HTTP ERROR %[1]d %[2]s</h2>
<table>
<tr><th>URI:</th><td>/notification2/consumer/</td></tr>
</table>
</body>
</html>
`, status, message)
}

func TestUpgradeFailure_HTMLPage(t *testing.T) {
	status, message := failure(400, jettyPage(400, "Invalid query params: JWT String argument cannot be null or empty."))
	assert.Equal(t, 400, status)
	assert.Equal(t, "Invalid query params: JWT String argument cannot be null or empty.", message)

	long := "Failed to create producer/consumer: Exception when verifying claims of Notifications 2.0 token ending validtoken : JWT strings must contain exactly 2 period characters. Found: 0 " + strings.Repeat("x", 150)
	_, message = failure(401, jettyPage(401, long))
	assert.Equal(t, long[:300], message, "the message is cut at 300 bytes")
	assert.True(t, strings.HasPrefix(message, "Failed to create producer/consumer:"), message)

	// the h2 is used when the page has no title; "HTTP ERROR <status>" is removed
	_, message = failure(403, "<html><body><h2>HTTP ERROR 403 Access &amp; denied</h2></body></html>")
	assert.Equal(t, "Access & denied", message)

	// the content type marks an HTML body that does not start with a tag
	resp := &http.Response{StatusCode: 401, Header: http.Header{"Content-Type": {"text/html;charset=iso-8859-1"}},
		Body: io.NopCloser(strings.NewReader("\n<TITLE>Error 401   Not\n allowed</TITLE>"))}
	_, message = UpgradeFailure(resp)
	assert.Equal(t, "Not allowed", message)

	// a page cut inside the title keeps the start of the text
	_, message = failure(401, "<html><head><title>Error 401 Token expir")
	assert.Equal(t, "Token expir", message)

	// a page without a title or a heading is kept as text
	_, message = failure(502, "<html>bad gateway</html>")
	assert.Equal(t, "<html>bad gateway</html>", message)
}

func TestUpgradeFailure_JSONBodyWins(t *testing.T) {
	_, message := failure(403, `{"message":"<title>x</title>"}`)
	assert.Equal(t, "<title>x</title>", message)
}
