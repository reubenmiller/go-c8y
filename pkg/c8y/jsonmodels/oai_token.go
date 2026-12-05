package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// OAIToken is the response view of an OAI secure token. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type OAIToken struct {
	jsondoc.JSONDoc
}

// NewOAIToken wraps the JSON document b as an OAIToken.
func NewOAIToken(b []byte) OAIToken {
	return OAIToken{jsondoc.New(b)}
}

// AccessToken returns the OAI-Secure access token
func (t OAIToken) AccessToken() string {
	return t.Get("access_token").String()
}
