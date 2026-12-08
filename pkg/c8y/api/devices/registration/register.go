package registration

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// DefaultExternalIDType is the external ID type of a registered device when
// none is given, as in the Cumulocity bulk registration.
const DefaultExternalIDType = "c8y_Serial"

// RegisterOptions describes one device for [Service.Register]. Empty fields
// are left out of the registration. The external ID type, the external ID and
// the name of the device are parameters of the method.
type RegisterOptions struct {
	// Type of the device
	Type string

	// AuthType is types.BulkRegistrationAuthTypeBasic (a device user with Credentials as password)
	// or types.BulkRegistrationAuthTypeCertificates (the device authenticates with a certificate)
	AuthType types.BulkRegistrationAuthType

	// Credentials is the device user's password (types.BulkRegistrationAuthTypeBasic)
	Credentials string

	// EnrollmentOTP is the one-time password the device uses to request its
	// certificate from the Cumulocity certificate authority (types.BulkRegistrationAuthTypeCertificates)
	EnrollmentOTP string

	// ICCID of the device's SIM card, stored as c8y_Mobile.iccid
	ICCID string

	// Tenant the device is registered in (only from the management tenant)
	Tenant string

	// GroupPath is the path of the group the device is added to, with the
	// group names separated by "/". Missing groups are created
	GroupPath string

	// IsAgent marks the device as an agent
	IsAgent bool
}

// Register registers a device with the bulk registration API, which creates
// the device and its external ID right away (no device request is involved),
// and returns the device's external ID. The external ID (required, e.g. the
// serial number of the device) is a parameter. The external ID type defaults to
// DefaultExternalIDType and the name of the device to the external ID, when the
// parameter is empty. A registration the server rejects
// (a row in failedCreationList) is an error. Registering an external ID that
// exists already with a new password is not: the platform updates the
// device's credentials and the existing identity is returned. A password the
// device used before is rejected ("Error during password validation.").
//
// In a dry run only the registration request is shown.
func (s *Service) Register(ctx context.Context, externalType string, externalID string, name string, opt RegisterOptions) op.Result[jsonmodels.Identity] {
	if externalID == "" {
		return op.Failed[jsonmodels.Identity](fmt.Errorf("registration: an external ID is required"), false)
	}
	if externalType == "" {
		externalType = DefaultExternalIDType
	}
	file, err := opt.csv(externalType, externalID, name)
	if err != nil {
		return op.Failed[jsonmodels.Identity](err, false)
	}
	result := httpcore.Execute(ctx, s.createBulkFieldB(file), jsonmodels.NewBulkNewDeviceRequests)
	if result.Err != nil || ctxhelpers.IsDryRun(ctx) {
		// Keeps the error, or the dry-run request, without any data.
		return result.Map[jsonmodels.Identity](func(jsonmodels.BulkNewDeviceRequests) jsonmodels.Identity { return jsonmodels.Identity{} })
	}
	if failures := result.Data.FailedCreationList(); result.Data.TotalFailed() > 0 || len(failures) > 0 {
		reasons := make([]string, 0, len(failures))
		for _, f := range failures {
			reasons = append(reasons, fmt.Sprintf("id=%s, reason=%s", f.DeviceID(), f.FailureReason()))
		}
		return op.Failed[jsonmodels.Identity](fmt.Errorf("registration failed: %s", strings.Join(reasons, "; ")), false)
	}
	return s.identity.Get(ctx, externalType, externalID, identity.GetOptions{})
}

// csv returns the bulk registration file for the device: a tab separated
// header and row with the non-empty columns.
func (o RegisterOptions) csv(idType string, externalID string, name string) ([]byte, error) {
	if name == "" {
		name = externalID
	}
	if idType == "" {
		idType = DefaultExternalIDType
	}
	agent := ""
	if o.IsAgent {
		agent = "true"
	}
	columns := [][2]string{
		{"ID", externalID},
		{"AUTH_TYPE", string(o.AuthType)},
		{"CREDENTIALS", o.Credentials},
		{"ENROLLMENT_OTP", o.EnrollmentOTP},
		{"NAME", name},
		{"TYPE", o.Type},
		{"IDTYPE", idType},
		{"ICCID", o.ICCID},
		{"TENANT", o.Tenant},
		{"PATH", o.GroupPath},
		{"com_cumulocity_model_Agent.active", agent},
	}
	var header, row []string
	for _, c := range columns {
		if c[1] != "" {
			header = append(header, c[0])
			row = append(row, c[1])
		}
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	// A tab avoids quoting values that contain a comma.
	w.Comma = '\t'
	if err := w.WriteAll([][]string{header, row}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
