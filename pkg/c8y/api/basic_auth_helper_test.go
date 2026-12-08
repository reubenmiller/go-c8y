package api

import (
	"encoding/base64"
	"fmt"
)

// headerAuthorization is the name of the HTTP header which carries the credentials.
const headerAuthorization = "Authorization"

// newBasicAuthString returns the Basic Authorization header value of a user,
// with the tenant prefix when the tenant is not empty.
func newBasicAuthString(tenant, username, password string) string {
	auth := fmt.Sprintf("%s:%s", username, password)
	if tenant != "" {
		auth = fmt.Sprintf("%s/%s:%s", tenant, username, password)
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(auth))
}
