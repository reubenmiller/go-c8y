// Package certutil reads, writes and creates the keys and certificates which
// the SDK uses for certificate authentication and device enrollment.
//
// It parses and marshals PEM private keys (RSA and EC), public keys,
// certificates and certificate signing requests, loads a key from a file or
// generates and saves one ([LoadOrGenerateKeyFile]), creates a signing request
// ([CreateCertificateSigningRequest]), and creates self-signed certificates
// ([NewSelfSignedCertificate]) for tests and for the first step of an
// enrollment. [NewSignerFromKey] returns a [Signer] for an RSA or EC key.
package certutil
