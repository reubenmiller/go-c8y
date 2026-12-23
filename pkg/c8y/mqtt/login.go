package mqtt

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/currenttenant"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
)

// keyPair loads a certificate and a key, given as file paths or PEM text.
func keyPair(certificate, key string) (tls.Certificate, error) {
	if _, err := os.Stat(key); err == nil {
		return tls.LoadX509KeyPair(certificate, key)
	}
	return tls.X509KeyPair([]byte(certificate), []byte(key))
}

// resolveLogin returns the login of Options.Auth, else of the credentials of
// the context, else of the client: a certificate when there is one, else a
// username and password.
func resolveLogin(ctx context.Context, client *api.Client, opts Options) (login, error) {
	l := login{clientID: opts.ClientID}
	auth, fromContext := authentication.AuthFromContext(ctx)
	if !fromContext {
		auth = client.Auth()
	}
	tenant := auth.Tenant
	if t, ok := ctxhelpers.TenantFromContext(ctx); ok && t != "" {
		tenant = t
	}

	var cert *tls.Certificate
	username, password := opts.Auth.username, opts.Auth.password
	switch opts.Auth.kind {
	case authPassword:
		if username == "" || password == "" {
			return l, wrap(ErrNoCredentials, errors.New("mqtt.Password needs a username and a password"))
		}
	case authCertificate:
		cert = &opts.Auth.cert
	case authCertificateFiles:
		c, err := tls.LoadX509KeyPair(opts.Auth.certFile, opts.Auth.keyFile)
		if err != nil {
			return l, fmt.Errorf("load the certificate: %w", err)
		}
		cert = &c
	default:
		var configured []tls.Certificate
		if cfg := client.WebsocketDialer().TLSClientConfig; cfg != nil && !fromContext {
			configured = cfg.Certificates
		}
		switch {
		case auth.Certificate != "" && auth.CertificateKey != "":
			c, err := keyPair(auth.Certificate, auth.CertificateKey)
			if err != nil {
				return l, fmt.Errorf("load the certificate of the client: %w", err)
			}
			cert = &c
		case len(configured) > 0:
			cert = &configured[0]
		case auth.Username != "" && auth.Password != "":
			username, password = auth.Username, auth.Password
		default:
			return l, ErrNoCredentials
		}
	}

	if cert != nil {
		// A password is never sent with a certificate: Core MQTT refuses that.
		leaf := cert.Leaf
		if leaf == nil {
			if len(cert.Certificate) == 0 {
				return l, wrap(ErrNoCredentials, errors.New("the certificate is empty"))
			}
			var err error
			if leaf, err = x509.ParseCertificate(cert.Certificate[0]); err != nil {
				return l, fmt.Errorf("parse the certificate: %w", err)
			}
		}
		l.certificate, l.commonName, l.username = cert, leaf.Subject.CommonName, tenant
		return l, nil
	}

	if !strings.Contains(username, "/") {
		if tenant == "" {
			current := client.Tenants.Current.Get(ctxhelpers.WithDryRun(ctx, false), currenttenant.GetOptions{})
			if current.Err != nil {
				return l, fmt.Errorf("the tenant of user %q is not known, give the username as <tenant>/<user>: %w", username, current.Err)
			}
			tenant = current.Data.Name()
		}
		username = authentication.JoinTenantUser(tenant, username)
	}
	l.username, l.password = username, password
	return l, nil
}
