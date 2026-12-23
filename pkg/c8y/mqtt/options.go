package mqtt

import (
	"crypto/tls"
	"fmt"
	"log/slog"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/mqttmsg"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

// Message is one MQTT message. It is the same type as [mqttmsg.Message], so
// smartrest.Message builds one that [Conn.Publish] accepts.
type Message = mqttmsg.Message

// AtMostOnce is the Message.QoS value that publishes with QoS 0.
const AtMostOnce = -1

// Endpoint is the MQTT broker of the platform to connect to.
type Endpoint int

const (
	// Core is Core MQTT: port 8883, MQTT 3.1.1, SmartREST and JSON topics.
	Core Endpoint = iota
	// Service is the MQTT Service: port 9883, MQTT 5, any topic.
	Service
)

// String returns "core" or "service".
func (e Endpoint) String() string {
	switch e {
	case Core:
		return "core"
	case Service:
		return "service"
	}
	return fmt.Sprintf("endpoint(%d)", int(e))
}

// Options of a connection.
type Options struct {
	// Endpoint is the broker, [Core] (default) or [Service].
	Endpoint Endpoint
	// ClientID is required. On Core MQTT it names the device. A client ID can
	// be connected once per endpoint.
	ClientID string
	// Auth is the login. The default is the credentials of the client.
	Auth Auth
	// URL replaces the address: mqtts://host:port, mqtt://host:port or
	// wss://host/mqtt (Core only). The default is the host of the client.
	URL string
	// OnStateChange is called when the connection changes its state, one call
	// at a time and in order. It must not block.
	OnStateChange func(state stream.State, err error)
}

type authKind int

const (
	authClient authKind = iota
	authPassword
	authCertificate
	authCertificateFiles
)

// Auth is how a connection logs in. The zero value uses the credentials of the
// API client. Its text forms never contain a password or a key.
type Auth struct {
	kind     authKind
	username string
	password string
	cert     tls.Certificate
	certFile string
	keyFile  string
}

// Password logs in with a username and password, for example a device user. A
// username without "<tenant>/" gets the tenant of the client.
func Password(username, password string) Auth {
	return Auth{kind: authPassword, username: username, password: password}
}

// Certificate logs in with a device certificate. Its common name must be the
// client ID.
func Certificate(cert tls.Certificate) Auth {
	return Auth{kind: authCertificate, cert: cert}
}

// CertificateFiles logs in with a device certificate and key in PEM files,
// which [Connect] reads.
func CertificateFiles(certFile, keyFile string) Auth {
	return Auth{kind: authCertificateFiles, certFile: certFile, keyFile: keyFile}
}

// String describes the login without secrets.
func (a Auth) String() string {
	switch a.kind {
	case authPassword:
		return fmt.Sprintf("password of user %q", a.username)
	case authCertificate:
		return "certificate"
	case authCertificateFiles:
		return fmt.Sprintf("certificate %q with key file %q", a.certFile, a.keyFile)
	}
	return "credentials of the client"
}

// GoString describes the login without secrets.
func (a Auth) GoString() string { return "mqtt.Auth(" + a.String() + ")" }

// LogValue describes the login without secrets.
func (a Auth) LogValue() slog.Value { return slog.StringValue(a.String()) }
