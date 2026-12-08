// Package authentication covers credentials and token sources: AuthOptions
// (basic, token, certificate, OAuth2) read from the environment or a lookup
// function, token parsing and caching, and per call credentials with WithAuth.
//
// Pass the credentials in the Auth field of api.ClientOptions.
//
// One call per kind of auth returns the options: [Password] (a token for a
// username and password), [Basic] (no token request), [Bearer], [Certificate]
// and [FromTokenSource].
//
// Example, with a client and ctx in scope:
//
//	auth := authentication.Basic("t12345", "user", "password")
//	fmt.Println(auth.Tenant)
package authentication
