package authentication

// Password returns the options to log in with a username and a password. The
// client exchanges them for a token, as the login options of the tenant say.
// To send them as Basic auth on every request instead, use Basic.
func Password(tenant, username, password string) AuthOptions {
	return AuthOptions{Tenant: tenant, Username: username, Password: password}
}

// Basic returns the options to send the username and the password as Basic auth
// on every request, with no token exchange (AuthTypeBasic). Use it for tests
// and for tenants that allow Basic auth. To log in for a token, use Password.
func Basic(tenant, username, password string) AuthOptions {
	return AuthOptions{
		Tenant:   tenant,
		Username: username,
		Password: password,
		AuthType: []AuthType{AuthTypeBasic},
	}
}

// Bearer returns the options to send token as a bearer token (AuthTypeBearer).
// The token is not renewed. To renew it, use FromTokenSource.
func Bearer(token string) AuthOptions {
	return AuthOptions{Token: token, AuthType: []AuthType{AuthTypeBearer}}
}

// Certificate returns the options to log in with a device certificate. Each
// argument is a file path or PEM content, as AuthOptions.Certificate and
// AuthOptions.CertificateKey are.
func Certificate(certificate, key string) AuthOptions {
	return AuthOptions{Certificate: certificate, CertificateKey: key}
}

// FromTokenSource returns the options to take bearer tokens from ts
// (AuthTypeBearer), for example an OAuth2 client (package
// pkg/oauth/clientcredentials) wrapped in NewCachedTokenSource.
func FromTokenSource(ts TokenSource) AuthOptions {
	return AuthOptions{TokenSource: ts, AuthType: []AuthType{AuthTypeBearer}}
}
