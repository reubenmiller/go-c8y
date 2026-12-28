package trustedcertificates

import (
	"context"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

const certificateProperty = "certInPemFormat"

// updateProperties are the properties of a trusted certificate which an upsert
// changes. The others describe the certificate.
var updateProperties = []string{"name", "status", "autoRegistrationEnabled"}

// Fingerprint returns the fingerprint which the platform gives a certificate:
// the SHA-1 of its DER encoding as lowercase hex. The certificate is PEM (the
// first certificate counts) or base64 encoded DER.
func Fingerprint(certificate string) (string, error) {
	var der []byte
	if strings.Contains(certificate, "-----BEGIN") {
		for rest := []byte(certificate); ; {
			var block *pem.Block
			if block, rest = pem.Decode(rest); block == nil {
				return "", errors.New("invalid certificate: no CERTIFICATE block in the PEM text")
			}
			if block.Type == "CERTIFICATE" {
				der = block.Bytes
				break
			}
		}
	} else {
		text := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, certificate)
		if text == "" {
			return "", errors.New("invalid certificate: it is empty")
		}
		var err error
		if der, err = base64.StdEncoding.DecodeString(text); err != nil {
			return "", fmt.Errorf("invalid certificate: %w", err)
		}
	}
	if _, err := x509.ParseCertificate(der); err != nil {
		return "", fmt.Errorf("invalid certificate: %w", err)
	}
	return fmt.Sprintf("%x", sha1.Sum(der)), nil // NOSONAR: the Cumulocity fingerprint is the SHA-1 thumbprint, not a security hash
}

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Tenant is the tenant of the certificate. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body holds the certificate ("certInPemFormat", required) and the wanted
	// values, with the keys of [Service.Create].
	Body any `url:"-"`

	// CreateFragments are only sent when the certificate is created, e.g. a
	// default status which an update must not reset.
	CreateFragments []model.Fragment `url:"-"`

	// KeepExisting returns a certificate which is trusted already as it is, and
	// only creates a missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the trusted certificate with the fingerprint of the
// certificate in the body (see [Fingerprint]), and creates it when there is
// none. An update only sends the name, status and autoRegistrationEnabled which
// the body has. A "fingerprint" in the body which is not the one of the
// certificate is an error.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (it has the values already, or KeepExisting is set), and
// Meta["found"] is a bool (false when it was created).
//
// The lookup is sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks the certificate up once more.
func (s *Service) Upsert(ctx context.Context, opt UpsertOptions) op.Result[jsonmodels.TrustedCertificate] {
	fail := func(err error) op.Result[jsonmodels.TrustedCertificate] {
		return op.Failed[jsonmodels.TrustedCertificate](fmt.Errorf("upsert trusted certificate: %w", err), false)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	certificate, _ := values[certificateProperty].(string)
	if certificate == "" {
		return fail(fmt.Errorf("the body needs the certificate (%s)", certificateProperty))
	}
	fingerprint, err := Fingerprint(certificate)
	if err != nil {
		return fail(err)
	}
	if given, ok := values["fingerprint"]; ok {
		if text, _ := given.(string); !strings.EqualFold(text, fingerprint) {
			return fail(fmt.Errorf("the body has another fingerprint (%v) than the certificate (%s)", given, fingerprint))
		}
	}
	wanted := map[string]any{}
	for _, property := range updateProperties {
		if value, ok := values[property]; ok && value != nil {
			wanted[property] = value
		}
	}
	if status, ok := wanted["status"].(string); ok {
		wanted["status"] = strings.ToUpper(status)
	}
	return upsert.Keyed[jsonmodels.TrustedCertificate]{
		Resource:     "trusted certificate",
		Key:          fingerprint,
		KeepExisting: opt.KeepExisting,
		Wanted:       wanted,
		Find: func(ctx context.Context) (op.Result[jsonmodels.TrustedCertificate], bool) {
			res, found := upsert.Get(s.Get(ctx, fingerprint, GetOptions{Tenant: opt.Tenant}))
			if found && !contexthelpers.IsMockResponses(ctx) && !strings.EqualFold(res.Data.Fingerprint(), fingerprint) {
				return op.Failed[jsonmodels.TrustedCertificate](fmt.Errorf("the lookup returned another certificate (%q)", res.Data.Fingerprint()), false), false
			}
			return res, found
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.TrustedCertificate] {
			body, err := upsert.CreateValues(values, opt.CreateFragments, map[string]any{certificateProperty: certificate})
			if err != nil {
				return op.Failed[jsonmodels.TrustedCertificate](err, false)
			}
			return s.Create(ctx, CreateOptions{Tenant: opt.Tenant, Body: body})
		},
		Update: func(ctx context.Context, _ jsonmodels.TrustedCertificate, body any) op.Result[jsonmodels.TrustedCertificate] {
			return s.Update(ctx, fingerprint, UpdateOptions{Tenant: opt.Tenant, Body: body})
		},
	}.Run(ctx)
}
