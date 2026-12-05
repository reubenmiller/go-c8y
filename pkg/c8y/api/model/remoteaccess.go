package model

import (
	"encoding/json"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// remoteAccessBase contains fields common to all remote access configuration types.
type remoteAccessBase struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	Port     int    `json:"port,omitempty"`
}

// RemoteAccessPassthrough is a passthrough remote access configuration.
// Protocol is always PASSTHROUGH and CredentialsType is always NONE.
type RemoteAccessPassthrough struct {
	remoteAccessBase
}

// MarshalJSON writes the configuration with the protocol PASSTHROUGH and the
// credentials type NONE.
func (r RemoteAccessPassthrough) MarshalJSON() ([]byte, error) {
	type alias RemoteAccessPassthrough
	return json.Marshal(struct {
		alias
		Protocol        types.RemoteAccessProtocol        `json:"protocol"`
		CredentialsType types.RemoteAccessCredentialsType `json:"credentialsType"`
	}{
		alias:           alias(r),
		Protocol:        types.RemoteAccessProtocolPassthrough,
		CredentialsType: types.RemoteAccessCredentialsTypeNone,
	})
}

// RemoteAccessSSHUserPass is an SSH remote access configuration using username and password credentials.
type RemoteAccessSSHUserPass struct {
	remoteAccessBase
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// MarshalJSON writes the configuration with the protocol SSH and the
// credentials type USER_PASS.
func (r RemoteAccessSSHUserPass) MarshalJSON() ([]byte, error) {
	type alias RemoteAccessSSHUserPass
	return json.Marshal(struct {
		alias
		Protocol        types.RemoteAccessProtocol        `json:"protocol"`
		CredentialsType types.RemoteAccessCredentialsType `json:"credentialsType"`
	}{
		alias:           alias(r),
		Protocol:        types.RemoteAccessProtocolSSH,
		CredentialsType: types.RemoteAccessCredentialsTypeUserPassword,
	})
}

// RemoteAccessSSHKeyPair is an SSH remote access configuration using a key pair.
type RemoteAccessSSHKeyPair struct {
	remoteAccessBase
	Username   string `json:"username,omitempty"`
	PublicKey  string `json:"publicKey,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
	HostKey    string `json:"hostKey,omitempty"`
}

// MarshalJSON writes the configuration with the protocol SSH and the
// credentials type KEY_PAIR.
func (r RemoteAccessSSHKeyPair) MarshalJSON() ([]byte, error) {
	type alias RemoteAccessSSHKeyPair
	return json.Marshal(struct {
		alias
		Protocol        types.RemoteAccessProtocol        `json:"protocol"`
		CredentialsType types.RemoteAccessCredentialsType `json:"credentialsType"`
	}{
		alias:           alias(r),
		Protocol:        types.RemoteAccessProtocolSSH,
		CredentialsType: types.RemoteAccessCredentialsTypeKeyPair,
	})
}

// RemoteAccessVNC is a VNC remote access configuration.
// CredentialsType can be NONE or USER_PASS; set Username and Password when using USER_PASS.
type RemoteAccessVNC struct {
	remoteAccessBase
	CredentialsType types.RemoteAccessCredentialsType `json:"credentialsType,omitempty"`
	Username        string                            `json:"username,omitempty"`
	Password        string                            `json:"password,omitempty"`
}

// MarshalJSON writes the configuration with the protocol VNC.
func (r RemoteAccessVNC) MarshalJSON() ([]byte, error) {
	type alias RemoteAccessVNC
	return json.Marshal(struct {
		alias
		Protocol types.RemoteAccessProtocol `json:"protocol"`
	}{
		alias:    alias(r),
		Protocol: types.RemoteAccessProtocolVNC,
	})
}

// RemoteAccessTelnet is a Telnet remote access configuration.
// CredentialsType can be NONE or USER_PASS; set Username and Password when using USER_PASS.
type RemoteAccessTelnet struct {
	remoteAccessBase
	CredentialsType types.RemoteAccessCredentialsType `json:"credentialsType,omitempty"`
	Username        string                            `json:"username,omitempty"`
	Password        string                            `json:"password,omitempty"`
}

// MarshalJSON writes the configuration with the protocol TELNET.
func (r RemoteAccessTelnet) MarshalJSON() ([]byte, error) {
	type alias RemoteAccessTelnet
	return json.Marshal(struct {
		alias
		Protocol types.RemoteAccessProtocol `json:"protocol"`
	}{
		alias:    alias(r),
		Protocol: types.RemoteAccessProtocolTelnet,
	})
}
