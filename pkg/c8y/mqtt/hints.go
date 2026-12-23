package mqtt

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
)

// The hints of the errors, in one place.
const (
	hintToken          = "MQTT does not accept tokens (also after SSO). Use the username and password of a device, or a device certificate."
	hintCoreLogin      = "The username (<tenant>/<user>) or password is wrong, or a permission is missing: the platform does not say which."
	hintServiceLogin   = `The username or password is wrong, or the user lacks the permission ADMIN for "Mqtt service" (device users do not need it).`
	hintCoreVersion    = "Core MQTT supports MQTT 3.1.1 only: use mqtt.Core for this address."
	hintNoDevice       = `There is no device for this client ID yet. Send template 100 first ("100,<name>,<type>" to s/us), then subscribe.`
	hintCoreTopics     = "Core MQTT supports SmartREST and JSON via MQTT topics only. Free topics need the MQTT Service (mqtt.Service)."
	hintServiceTopics  = "A user may only use SmartREST topics here. Use a device certificate for other topics."
	hintReplaced       = "Another client connected with the same client ID. Use one connection per client ID, or another client ID."
	hintOrderlyClose   = "The platform closed the connection. Probably another client connected with the client ID (or the platform restarted). Call Connect again after a pause of at least 30 s."
	hintNothingSent    = "The connection is being restored, nothing was sent."
	hintMayHaveArrived = "The message may have arrived."
	hintTLS            = "The certificate of the server is not trusted, or the port does not speak TLS."
	hintCoreNetwork    = "The port is closed or blocked. Core MQTT also works on port 443 with the URL wss://<host>/mqtt."
	hintServiceNetwork = "The port is closed or blocked, or the tenant is not subscribed to the MQTT Service."
)

// reasonNames are the names of the MQTT 5 reason codes of the brokers, and of
// the return codes of MQTT 3.1.1.
var reasonNames = map[int]string{
	0x01: "unacceptable protocol version",
	0x02: "identifier rejected",
	0x03: "server unavailable",
	0x04: "bad username or password",
	0x05: "not authorized",
	0x80: "unspecified error",
	0x83: "implementation specific error",
	0x85: "client identifier not valid",
	0x86: "bad username or password",
	0x87: "not authorized",
	0x88: "server unavailable",
	0x89: "server busy",
	0x8B: "server shutting down",
	0x8E: "session taken over",
	0x95: "packet too large",
	0x97: "quota exceeded",
	0x98: "session taken over",
	0x9B: "QoS not supported",
	0x9C: "use another server",
	0x9D: "server moved",
	0x9F: "connection rate exceeded",
}

func reasonName(code int, reason string) string {
	if reason != "" {
		return reason
	}
	if name, ok := reasonNames[code]; ok {
		return name
	}
	return fmt.Sprintf("reason code 0x%02X", code)
}

// connectRefusal returns the hint and the sentinel of a refused CONNECT.
func connectRefusal(endpoint Endpoint, code int, l login) (string, error) {
	cert := l.certificate != nil
	certHint := "The certificate is not trusted"
	if l.commonName != l.clientID {
		certHint += fmt.Sprintf(", or its common name (%q) is not the client ID (%q)", l.commonName, l.clientID)
	}
	certHint += "."
	switch {
	case code == 0x01:
		return hintCoreVersion, ErrNotSupported
	case code == 0x04 || code == 0x05 || code == 0x86 || code == 0x87 || (cert && (code == 0x02 || code == 0x85)):
		switch {
		case cert:
			return certHint, ErrNotAuthorized
		case endpoint == Service:
			return hintServiceLogin, ErrNotAuthorized
		}
		return hintCoreLogin, ErrNotAuthorized
	}
	return "", nil
}

// finalRefusal reports whether a refused CONNECT will be refused again: all
// but the codes of a server which is busy or down.
func finalRefusal(code int) bool {
	switch code {
	case 0x03, 0x88, 0x89, 0x8B, 0x9F:
		return false
	}
	return true
}

// networkHint returns the hint of an error which is not a reason code.
func networkHint(endpoint Endpoint, err error) string {
	var (
		verify    *tls.CertificateVerificationError
		unknownCA x509.UnknownAuthorityError
		record    tls.RecordHeaderError
		netErr    net.Error
		opErr     *net.OpError
	)
	switch {
	case errors.Is(err, context.Canceled):
		return "" // by the caller
	case errors.As(err, &verify), errors.As(err, &unknownCA), errors.As(err, &record):
		return hintTLS
	case errors.As(err, &opErr), errors.As(err, &netErr), errors.Is(err, context.DeadlineExceeded):
		if endpoint == Service {
			return hintServiceNetwork
		}
		return hintCoreNetwork
	}
	return ""
}

// subscribeRefusal returns the hint of a refused subscription.
func subscribeRefusal(endpoint Endpoint, filter string) string {
	switch {
	case endpoint == Service:
		return hintServiceTopics
	case filter == "s/ds" || filter == "s/dt" || strings.HasPrefix(filter, "s/dc/"):
		return hintNoDevice
	}
	return hintCoreTopics
}
