package logintokens

const (
	// GrantTypePassword is the grant type of a login with a username and password.
	GrantTypePassword = "PASSWORD"
	// GrantTypeAuthorizationCode is the grant type of a login with an authorization
	// code, which an external OAuth2 provider issued.
	GrantTypeAuthorizationCode = "AUTHORIZATION_CODE"
)
