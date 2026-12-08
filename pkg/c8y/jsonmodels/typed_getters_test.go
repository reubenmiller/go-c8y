package jsonmodels

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// The getters of the properties with an enum in package types return the typed
// enum, so a comparison with the constant compiles without a conversion.
func TestTypedGetters(t *testing.T) {
	app := NewApplication([]byte(`{"type":"HOSTED","availability":"MARKET"}`))
	assert.Equal(t, types.ApplicationTypeHosted, app.Type())

	ms := NewMicroservice([]byte(`{"type":"MICROSERVICE"}`))
	assert.Equal(t, types.ApplicationTypeMicroservice, ms.Type())

	plugin := NewUIPlugin([]byte(`{"type":"HOSTED"}`))
	assert.Equal(t, types.ApplicationTypeHosted, plugin.Type())

	bulk := NewBulkOperation([]byte(`{"status":"ACTIVE","generalStatus":"EXECUTING_WITH_ERRORS"}`))
	assert.Equal(t, types.BulkOperationActive, bulk.Status())
	assert.Equal(t, types.BulkOperationGeneralExecutingWithErrors, bulk.GeneralStatus())

	assert.Equal(t, types.DeploymentStatusPaused, NewDeployment([]byte(`{"status":"PAUSED"}`)).Status())
	assert.Equal(t, types.TargetStateStatusDraft, NewDeploymentTargetState([]byte(`{"status":"DRAFT"}`)).Status())
	assert.Equal(t, types.TrustedCertificateStatusEnabled, NewTrustedCertificate([]byte(`{"status":"ENABLED"}`)).Status())
	assert.Equal(t, types.DeviceRequestStatusPendingAcceptance, NewDeviceRequest([]byte(`{"status":"PENDING_ACCEPTANCE"}`)).Status())
	assert.Equal(t, types.RemoteAccessCredentialsTypeKeyPair, NewRemoteAccessCredentials([]byte(`{"type":"KEY_PAIR"}`)).Type())
}

// A missing property is the empty value of the enum.
func TestTypedGetters_Missing(t *testing.T) {
	assert.Equal(t, types.ApplicationType(""), NewApplication([]byte(`{}`)).Type())
	assert.Equal(t, types.BulkOperationStatus(""), NewBulkOperation([]byte(`{}`)).Status())
}
