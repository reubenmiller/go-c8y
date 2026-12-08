package authentication

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConstructorsSetOnlyTheirFields(t *testing.T) {
	ts := TokenSourceFunc(func() (*Token, error) { return &Token{AccessToken: "abc"}, nil })

	assert.Equal(t, AuthOptions{Tenant: "t1", Username: "alice", Password: "secret"}, Password("t1", "alice", "secret"))
	assert.Equal(t, AuthOptions{
		Tenant: "t1", Username: "alice", Password: "secret",
		AuthType: []AuthType{AuthTypeBasic},
	}, Basic("t1", "alice", "secret"))
	assert.Equal(t, AuthOptions{Token: "abc", AuthType: []AuthType{AuthTypeBearer}}, Bearer("abc"))
	assert.Equal(t, AuthOptions{Certificate: "c.pem", CertificateKey: "k.pem"}, Certificate("c.pem", "k.pem"))

	got := FromTokenSource(ts)
	assert.Equal(t, []AuthType{AuthTypeBearer}, got.AuthType)
	assert.NotNil(t, got.TokenSource)
	assert.Empty(t, got.Token)
	assert.Empty(t, got.Username)
}

func TestConstructorResultCanBeChanged(t *testing.T) {
	opt := Certificate("c.pem", "k.pem")
	opt.CertificateTransport = CertificateTransportMTLS
	assert.Equal(t, CertificateTransportMTLS, opt.CertificateTransport)
}
