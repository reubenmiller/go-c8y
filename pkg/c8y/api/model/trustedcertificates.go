package model

import (
	"encoding/csv"
	"io"
	"time"
)

type ProofOfPossession struct {
	ProofOfPossessionSignedVerificationCode string `json:"proofOfPossessionSignedVerificationCode,omitempty"`
}

// Write the revocation list to CSV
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

type TrustedCertificateRevocation struct {
	SerialNumberInHex string    `json:"serialNumberInHex,omitempty"`
	RevocationDate    time.Time `json:"revocationDate,omitzero"`
}

type TrustedCertificateRevocationCollection struct {
	CRLS []TrustedCertificateRevocation `json:"crls,omitempty"`
}
