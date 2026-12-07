package certutil

import (
	"bytes"
	"crypto/tls"
	"encoding/pem"
)

// CertificateChain is the list of certificates which a device presents, the
// certificate of the device first.
type CertificateChain []tls.Certificate

// Header returns the intermediate certificates of the chain (every certificate
// after the first of each entry) as PEM text on one line, the form used to send
// the chain of a client certificate to the platform.
func (o CertificateChain) Header() ([]byte, error) {
	pemCerts := bytes.Buffer{}
	for _, cert := range o {
		for i := 1; i < len(cert.Certificate); i++ {
			if _, writeErr := pemCerts.Write(bytes.ReplaceAll(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[i]}), []byte("\n"), []byte(" "))); writeErr != nil {
				return nil, writeErr
			}
		}
	}
	return pemCerts.Bytes(), nil
}
