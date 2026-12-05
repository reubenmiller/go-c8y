package model

import (
	"encoding/csv"
	"io"
	"time"
)

// ProofOfPossession is the signed verification code which proves that the
// owner of a trusted certificate holds its private key.
type ProofOfPossession struct {
	ProofOfPossessionSignedVerificationCode string `json:"proofOfPossessionSignedVerificationCode,omitempty"`
}

// WriteCSV writes the revocation list to w as CSV with the columns SERIALNO and
// DATE.
func (c *TrustedCertificateRevocationCollection) WriteCSV(w io.Writer) error {
	crlList := csv.NewWriter(w)
	if err := crlList.Write([]string{"SERIALNO", "DATE"}); err != nil {
		return err
	}
	for _, item := range c.CRLS {
		revocationDate := ""
		if !item.RevocationDate.IsZero() {
			if v, err := item.RevocationDate.MarshalText(); err == nil {
				revocationDate = string(v)
			}
		}
		crlList.Write([]string{
			item.SerialNumberInHex,
			revocationDate,
		})
	}
	crlList.Flush()
	return crlList.Error()
}

// TrustedCertificateRevocation is one revoked certificate: its serial number
// in hex and the date of the revocation.
type TrustedCertificateRevocation struct {
	SerialNumberInHex string    `json:"serialNumberInHex,omitempty"`
	RevocationDate    time.Time `json:"revocationDate,omitzero"`
}

// TrustedCertificateRevocationCollection is the revocation list of a trusted
// certificate.
type TrustedCertificateRevocationCollection struct {
	CRLS []TrustedCertificateRevocation `json:"crls,omitempty"`
}
