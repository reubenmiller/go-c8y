// Package mqtt publishes and subscribes on the MQTT Service of Cumulocity with
// the certificate of an enrolled device.
package mqtt

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/reubenmiller/example/pkg/cli"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/mqtt"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
)

// connect connects to the MQTT Service with the device certificate. The client
// ID is the common name of the certificate.
func connect(ctx context.Context, c *cli.Context) (*mqtt.Conn, error) {
	certPEM, err := os.ReadFile(c.CertFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read certificate file. %w", err)
	}
	cert, err := certutil.ParseCertificatePEM(certPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to parse certificate. %w", err)
	}
	fmt.Fprintf(os.Stderr, "\n📣 Using existing device certificate: externalID=%s\n", cert.Subject.CommonName)

	host := c.Host
	if _, after, found := strings.Cut(host, "://"); found {
		host = after
	}
	host = strings.TrimSuffix(host, "/")

	opts := api.ClientOptions{BaseURL: "https://" + host}
	var roots *x509.CertPool // nil trusts the certificates of the system
	if c.CAPath != "" {
		// Trust the certificates of the file only
		roots = x509.NewCertPool()
		pem, err := os.ReadFile(c.CAPath)
		if err != nil {
			return nil, err
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("no certificate in the CA file")
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	opts.Transport = transport
	client, err := api.NewClient(opts)
	if err != nil {
		return nil, err
	}
	if roots != nil {
		// After NewClient, which replaces the TLS settings of a transport
		transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	}

	return mqtt.Connect(ctx, client, mqtt.Options{
		Endpoint: mqtt.Service,
		ClientID: cert.Subject.CommonName,
		Auth:     mqtt.CertificateFiles(c.CertFile, c.KeyFile),
		URL:      "mqtts://" + net.JoinHostPort(client.BaseURL().Hostname(), strconv.Itoa(c.Port)),
	})
}
