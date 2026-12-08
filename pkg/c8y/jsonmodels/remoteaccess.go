package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// RemoteAccessConfiguration is the response view of a remote access endpoint of a device. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type RemoteAccessConfiguration struct {
	jsondoc.JSONDoc
}

// NewRemoteAccessConfiguration wraps the JSON document b as a RemoteAccessConfiguration.
func NewRemoteAccessConfiguration(b []byte) RemoteAccessConfiguration {
	return RemoteAccessConfiguration{jsondoc.New(b)}
}

// ID returns the "id" property.
func (e RemoteAccessConfiguration) ID() string {
	return e.Get("id").String()
}

// Name returns the "name" property.
func (e RemoteAccessConfiguration) Name() string {
	return e.Get("name").String()
}

// Hostname returns the "hostname" property.
func (e RemoteAccessConfiguration) Hostname() string {
	return e.Get("hostname").String()
}

// Port returns the port of the remote access endpoint.
func (e RemoteAccessConfiguration) Port() int {
	return int(e.Get("port").Int())
}

// Protocol returns the "protocol" property.
func (e RemoteAccessConfiguration) Protocol() string {
	return e.Get("protocol").String()
}

// Credentials returns the credentials of the configuration, empty when the configuration has none.
func (e RemoteAccessConfiguration) Credentials() RemoteAccessCredentials {
	if node := e.Get("credentials"); node.Exists() {
		return RemoteAccessCredentials{jsondoc.New([]byte(node.Raw))}
	}
	return RemoteAccessCredentials{JSONDoc: jsondoc.JSONDoc{}}
}

// RemoteAccessCredentials is the response view of the credentials of a remote access endpoint. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type RemoteAccessCredentials struct {
	jsondoc.JSONDoc
}

// NewRemoteAccessCredentials wraps the JSON of the credentials of a remote access configuration.
func NewRemoteAccessCredentials(b []byte) RemoteAccessCredentials {
	return RemoteAccessCredentials{jsondoc.New(b)}
}

// Type returns the "type" property.
func (e RemoteAccessCredentials) Type() types.RemoteAccessCredentialsType {
	return types.RemoteAccessCredentialsType(e.Get("type").String())
}

// Username returns the "username" property.
func (e RemoteAccessCredentials) Username() string {
	return e.Get("username").String()
}

// Password returns the "password" property.
func (e RemoteAccessCredentials) Password() string {
	return e.Get("password").String()
}

// PublicKey returns the "publicKey" property.
func (e RemoteAccessCredentials) PublicKey() string {
	return e.Get("publicKey").String()
}

// PrivateKey returns the "privateKey" property.
func (e RemoteAccessCredentials) PrivateKey() string {
	return e.Get("privateKey").String()
}

// HostKey returns the "hostKey" property.
func (e RemoteAccessCredentials) HostKey() string {
	return e.Get("hostKey").String()
}
