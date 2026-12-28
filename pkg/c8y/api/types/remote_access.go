package types

// RemoteAccessProtocol is the protocol of a Cloud Remote Access configuration.
type RemoteAccessProtocol string

// The protocols of a remote access configuration.
const (
	RemoteAccessProtocolPassthrough RemoteAccessProtocol = "PASSTHROUGH"
	RemoteAccessProtocolSSH         RemoteAccessProtocol = "SSH"
	RemoteAccessProtocolVNC         RemoteAccessProtocol = "VNC"
	RemoteAccessProtocolTelnet      RemoteAccessProtocol = "TELNET"
)

// RemoteAccessCredentialsType is the type of the credentials of a Cloud Remote
// Access configuration.
type RemoteAccessCredentialsType string

// The credentials types of a remote access configuration.
const (
	RemoteAccessCredentialsTypeNone         RemoteAccessCredentialsType = "NONE"
	RemoteAccessCredentialsTypeUserPassword RemoteAccessCredentialsType = "USER_PASS"
	RemoteAccessCredentialsTypePassword     RemoteAccessCredentialsType = "PASS_ONLY"
	RemoteAccessCredentialsTypeKeyPair      RemoteAccessCredentialsType = "KEY_PAIR"
	RemoteAccessCredentialsTypeCertificate  RemoteAccessCredentialsType = "CERTIFICATE"
)
