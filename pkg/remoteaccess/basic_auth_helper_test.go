package remoteaccess

import (
	"encoding/base64"
	"fmt"
)

// testBasicAuth returns the Basic Authorization header value of a user, with
// the tenant prefix when the tenant is not empty.
func testBasicAuth(tenant, username, password string) string {
	auth := fmt.Sprintf("%s:%s", username, password)
	if tenant != "" {
		auth = fmt.Sprintf("%s/%s:%s", tenant, username, password)
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(auth))
}
