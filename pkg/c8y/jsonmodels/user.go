package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// User is the response view of a user. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type User struct {
	jsondoc.Facade
}

// NewUser wraps the JSON document b as an User.
func NewUser(b []byte) User {
	return User{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (u User) ID() string {
	return u.Get("id").String()
}

// Username returns the "userName" property.
func (u User) Username() string {
	return u.Get("userName").String()
}

// Email returns the "email" property.
func (u User) Email() string {
	return u.Get("email").String()
}

// FirstName returns the "firstName" property.
func (u User) FirstName() string {
	return u.Get("firstName").String()
}

// LastName returns the "lastName" property.
func (u User) LastName() string {
	return u.Get("lastName").String()
}

// Enabled returns whether the user is enabled. Cumulocity omits this field
// when the user is requested with withCertificates=true.
func (u User) Enabled() bool {
	return u.Get("enabled").Bool()
}

// Self returns the "self" property.
func (u User) Self() string {
	return u.Get("self").String()
}

// LastPasswordChange returns the "lastPasswordChange" property.
func (u User) LastPasswordChange() time.Time {
	return u.Get("lastPasswordChange").Time()
}

// ProvisionedCertificate is a trusted certificate provisioned for a device user.
type ProvisionedCertificate struct {
	SerialNumber string    `json:"serialNumber"`
	NotBefore    time.Time `json:"notBefore"`
	NotAfter     time.Time `json:"notAfter"`
}

// ProvisionedCertificates returns the certificates provisioned for the user.
// It is only populated when the user was requested with withCertificates=true
// (see users.GetOptions.WithCertificates).
func (u User) ProvisionedCertificates() []ProvisionedCertificate {
	var out []ProvisionedCertificate
	for _, c := range u.Get("provisionedCertificates").Array() {
		out = append(out, ProvisionedCertificate{
			SerialNumber: c.Get("serialNumber").String(),
			NotBefore:    c.Get("notBefore").Time(),
			NotAfter:     c.Get("notAfter").Time(),
		})
	}
	return out
}

// RequiredAuthType returns the authentication method required for the
// account: "NONE" or "CERTIFICATES". Only returned for the current user.
func (u User) RequiredAuthType() string {
	return u.Get("requiredAuthType").String()
}
