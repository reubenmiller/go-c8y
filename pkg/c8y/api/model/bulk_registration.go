package model

import (
	"encoding/csv"
	"fmt"
	"io"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// BulkRegistrationRecord is one device of a bulk registration, as a row of the
// CSV file which the platform reads.
type BulkRegistrationRecord struct {
	// External ID
	ID string `json:"externalId,omitempty"`

	// External Id Type
	IDType string `json:"externalType,omitempty"`

	// Authorization Type, BASIC, CERTIFICATES
	AuthType types.BulkRegistrationAuthType `json:"authType,omitempty"`

	// Basic Auth credentials
	Credentials string `json:"password,omitempty"`

	// Enrollment one-time password
	EnrollmentOTP string `json:"enrollmentOTP,omitempty"`

	// Name
	Name string `json:"name,omitempty"`

	// Type
	Type string `json:"type,omitempty"`

	// ICCID
	ICCID string `json:"iccid,omitempty"`

	// Tenant
	Tenant string `json:"tenant,omitempty"`

	// Path / Group hierarchy
	Path string `json:"group,omitempty"`

	// Is the device an agent
	IsAgent bool `json:"isAgent,omitempty"`
}

// SetBasicAuth sets the record for basic authentication
func (r *BulkRegistrationRecord) SetBasicAuth(v string) {
	r.AuthType = types.BulkRegistrationAuthTypeBasic
	r.Credentials = v
	r.IsAgent = true
}

// SetCertificateAuth set certificate authentication (for externally issued certificates)
func (r *BulkRegistrationRecord) SetCertificateAuth() {
	r.AuthType = types.BulkRegistrationAuthTypeCertificates
	r.Credentials = ""
	r.IsAgent = true
}

// SetEnrollmentPassword set certificate authentication with a one-time password for the Cumulocity certificate authority
func (r *BulkRegistrationRecord) SetEnrollmentPassword(v string) {
	r.AuthType = types.BulkRegistrationAuthTypeCertificates
	r.EnrollmentOTP = v
	r.Credentials = ""
	r.IsAgent = true
}

// BulkRegistrationColumns bulk registration CSV columns
var BulkRegistrationColumns = []string{
	"ID",          // External ID
	"AUTH_TYPE",   // Authorization type
	"CREDENTIALS", // Basic Auth
	"NAME",        // Device name
	"TYPE",        // Device type
	"IDTYPE",      // External ID Type
	"ICCID",       // ICCID
	"TENANT",      // Tenant
	"PATH",        // Path / group
	"com_cumulocity_model_Agent.active",
}

// BulkRegistrationRecordWriter writes the records to w as a tab separated file
// with the columns of the bulk registration.
func BulkRegistrationRecordWriter(w io.Writer, records ...BulkRegistrationRecord) error {
	csvWriter := csv.NewWriter(w)
	csvWriter.Comma = '\t'
	if err := csvWriter.Write(BulkRegistrationColumns); err != nil {
		return err
	}
	for _, item := range records {
		if err := csvWriter.Write([]string{
			item.ID,
			string(item.AuthType),
			item.Credentials,
			item.Name,
			item.Type,
			item.IDType,
			item.ICCID,
			item.Tenant,
			item.Path,
			fmt.Sprintf("%v", item.IsAgent),
		}); err != nil {
			return err
		}
	}
	csvWriter.Flush()
	return csvWriter.Error()
}

// BulkRegistrationCertificateAuthorityColumns bulk registration CSV columns
var BulkRegistrationCertificateAuthorityColumns = []string{
	"ID",             // External ID
	"AUTH_TYPE",      // Authorization type
	"CREDENTIALS",    // Basic Auth
	"ENROLLMENT_OTP", // One-time password for EST enrollment
	"NAME",           // Device name
	"TYPE",           // Device type
	"IDTYPE",         // External ID Type
	"ICCID",          // ICCID
	"TENANT",         // Tenant
	"PATH",           // Path / group
	"com_cumulocity_model_Agent.active",
}

// BulkRegistrationCertificateAuthorityWriter writes the records to w as a tab
// separated file with the columns of the certificate authority bulk
// registration.
func BulkRegistrationCertificateAuthorityWriter(w io.Writer, records ...BulkRegistrationRecord) error {
	csvWriter := csv.NewWriter(w)
	csvWriter.Comma = '\t'
	if err := csvWriter.Write(BulkRegistrationCertificateAuthorityColumns); err != nil {
		return err
	}
	for _, item := range records {
		if err := csvWriter.Write([]string{
			item.ID,
			string(item.AuthType),
			item.Credentials,
			item.EnrollmentOTP,
			item.Name,
			item.Type,
			item.IDType,
			item.ICCID,
			item.Tenant,
			item.Path,
			fmt.Sprintf("%v", item.IsAgent),
		}); err != nil {
			return err
		}
	}
	csvWriter.Flush()
	return csvWriter.Error()
}
