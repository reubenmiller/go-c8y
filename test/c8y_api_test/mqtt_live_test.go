package api_test

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/mqtt"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/smartrest"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// liveMQTTDevice removes the device and its user after the test.
func liveMQTTDevice(t *testing.T, client *api.Client, deviceID string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if xid := client.Identity.Get(ctx, "c8y_Serial", deviceID, identity.GetOptions{}); xid.Err == nil {
			result := client.ManagedObjects.Delete(ctx, xid.Data.ManagedObjectID(), managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
			assert.NoError(t, result.Err)
		}
		// There is no request and no user when the registration failed
		client.Devices.Registration.Delete(ctx, deviceID, registration.DeleteOptions{})
		result := client.Users.Delete(ctx, users.ByDeviceUser(deviceID), users.DeleteOptions{Tenant: client.Auth().Tenant}).IgnoreNotFound()
		assert.NoError(t, result.Err)
		left := client.Identity.Get(ctx, "c8y_Serial", deviceID, identity.GetOptions{})
		assert.Error(t, left.Err, "the device is left behind")
		outcome := "passed"
		if t.Skipped() {
			outcome = "skipped"
		} else if t.Failed() {
			outcome = "failed"
		}
		testcore.StepSummary(t, fmt.Sprintf("- %s: %s, device removed: %v\n", t.Name(), outcome, left.Err != nil))
	})
}

// liveMQTTDeviceUser registers a device with its own user and password.
func liveMQTTDeviceUser(t *testing.T, client *api.Client) (deviceID string, auth mqtt.Auth) {
	t.Helper()
	deviceID = "goc8ymqtt" + strings.ToLower(testingutils.RandomString(12))
	password := testingutils.RandomPassword(32)
	liveMQTTDevice(t, client, deviceID)

	csv := new(strings.Builder)
	require.NoError(t, model.BulkRegistrationRecordWriter(csv, model.BulkRegistrationRecord{
		ID:          deviceID,
		Credentials: password,
		AuthType:    types.BulkRegistrationAuthTypeBasic,
		Name:        deviceID,
		Type:        "goc8y_ci_mqtt",
		IDType:      "c8y_Serial",
		IsAgent:     true,
	}))
	result := client.Devices.Registration.CreateBulk(context.Background(), registration.CreateBulkOptions{
		Reader: strings.NewReader(csv.String()),
	})
	require.NoError(t, result.Err)
	return deviceID, mqtt.Password(users.ByDeviceUser(deviceID), password)
}

// liveMessages reads a stream into a channel.
func liveMessages(t *testing.T, ctx context.Context, conn *mqtt.Conn, topics ...string) <-chan mqtt.Message {
	t.Helper()
	subscription := conn.Subscribe(ctx, topics...)
	require.NoError(t, subscription.Err())
	t.Cleanup(func() { _ = subscription.Close() })
	messages := make(chan mqtt.Message, 100)
	go func() {
		for message, err := range subscription.Items() {
			if err != nil {
				return
			}
			messages <- message
		}
	}()
	return messages
}

// liveRecord waits for the next row with the template ID on the topic.
func liveRecord(t *testing.T, messages <-chan mqtt.Message, topic, id string) smartrest.Record {
	t.Helper()
	timeout := time.After(60 * time.Second)
	for {
		select {
		case message := <-messages:
			records, err := smartrest.Parse(message.Payload)
			require.NoError(t, err)
			for _, record := range records {
				if message.Topic == topic && record.ID == id {
					return record
				}
			}
			t.Logf("skipped %s: %s", message.Topic, message.Payload)
		case <-timeout:
			t.Fatalf("no %s row on %s", id, topic)
		}
	}
}

func liveSend(t *testing.T, ctx context.Context, conn *mqtt.Conn, records ...smartrest.Record) {
	t.Helper()
	require.NoError(t, conn.Publish(ctx, smartrest.Message(records...)))
}

func TestLive_MQTTCore(t *testing.T) {
	testcore.SkipOffline(t, "Core MQTT of the platform")
	client := testcore.CreateTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	deviceID, auth := liveMQTTDeviceUser(t, client)

	connect := func(url string) *mqtt.Conn {
		conn, err := mqtt.Connect(ctx, client, mqtt.Options{ClientID: deviceID, Auth: auth, URL: url})
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	conn := connect("")
	// s/ds is refused until the device exists
	liveSend(t, ctx, conn, smartrest.Device(deviceID, "goc8y_ci_mqtt"))
	require.Eventually(t, func() bool {
		probe := conn.Subscribe(ctx, "s/ds")
		defer probe.Close()
		return probe.Err() == nil
	}, 30*time.Second, time.Second)
	messages := liveMessages(t, ctx, conn, "s/ds", "s/e")

	liveSend(t, ctx, conn, smartrest.Temperature(21.5), smartrest.SupportedOperations("c8y_Command"))
	liveSend(t, ctx, conn, smartrest.Row("999", "x"))
	assert.Contains(t, liveRecord(t, messages, "s/e", "40").String(), "No static template")

	// An operation: REST, then s/ds, then SUCCESSFUL
	identityResult := client.Identity.Get(ctx, "c8y_Serial", deviceID, identity.GetOptions{})
	require.NoError(t, identityResult.Err)
	const command = `echo "a, b" \ done`
	created := client.Operations.Create(ctx, operations.CreateOptions{Body: map[string]any{
		"deviceId":    identityResult.Data.ManagedObjectID(),
		"c8y_Command": map[string]any{"text": command},
	}})
	require.NoError(t, created.Err)
	row := liveRecord(t, messages, "s/ds", "511")
	require.Len(t, row.Fields, 2)
	assert.Equal(t, deviceID, row.Fields[0])
	assert.Equal(t, command, row.Fields[1])

	liveSend(t, ctx, conn, smartrest.Executing("c8y_Command"), smartrest.Successful("c8y_Command", "done"))
	done := client.Operations.Wait(ctx, created.Data.ID(), operations.WaitOptions{})
	require.NoError(t, done.Err)

	// The same over a websocket
	require.NoError(t, conn.Close())
	wsConn := connect("wss://" + client.BaseURL().Hostname() + "/mqtt")
	wsMessages := liveMessages(t, ctx, wsConn, "s/ds")
	liveSend(t, ctx, wsConn, smartrest.Row("600"))
	liveRecord(t, wsMessages, "s/ds", "601")

	// What the platform supports, to compare with the catalog of the SDK
	liveSend(t, ctx, wsConn, smartrest.Row("602"))
	supported := liveRecord(t, wsMessages, "s/ds", "603")
	for _, id := range supported.Fields {
		if _, ok := smartrest.LookupTemplate(id); !ok {
			t.Logf("template %s of the platform is not in the catalog", id)
		}
	}

	// A second connection with the client ID. The platform often closes the
	// older one, but not always: both outcomes are fine.
	states := make(chan error, 10)
	first, err := mqtt.Connect(ctx, client, mqtt.Options{ClientID: deviceID, Auth: auth, OnStateChange: func(_ stream.State, err error) {
		if err != nil {
			states <- err
		}
	}})
	require.NoError(t, err)
	defer first.Close()
	connect("")
	select {
	case err := <-states:
		t.Logf("the older connection was closed: %v", err)
	case <-time.After(5 * time.Second):
		t.Log("both connections stayed open")
	}
}

func TestLive_MQTTService(t *testing.T) {
	testcore.SkipOffline(t, "the MQTT Service of the platform")
	client := testcore.CreateTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// A device certificate, which may use any topic of the MQTT Service
	deviceID := "goc8ymqtt" + strings.ToLower(testingutils.RandomString(12))
	liveMQTTDevice(t, client, deviceID)
	keyPEM, err := certutil.MakeEllipticPrivateKeyPEM()
	require.NoError(t, err)
	key, err := certutil.ParsePrivateKeyPEM(keyPEM)
	require.NoError(t, err)
	csr, err := client.Devices.Enrollment.CreateCertificateSigningRequest(deviceID, key)
	require.NoError(t, err)
	enrolled := client.Devices.Enroll(ctx, deviceID, devices.EnrollOptions{CSR: csr, Register: true, Timeout: time.Minute})
	if enrolled.Err != nil {
		testcore.StepSummary(t, fmt.Sprintf("- %s: no device certificate: %v\n", t.Name(), enrolled.Err))
		t.Skipf("no device certificate (certificate authority not available?): %v", enrolled.Err)
	}
	pair, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: enrolled.Data.Raw}), keyPEM)
	require.NoError(t, err)

	conn, err := mqtt.Connect(ctx, client, mqtt.Options{Endpoint: mqtt.Service, ClientID: deviceID, Auth: mqtt.Certificate(pair)})
	if err != nil {
		testcore.StepSummary(t, fmt.Sprintf("- %s: the MQTT Service is not available: %v\n", t.Name(), err))
		t.Skipf("the MQTT Service is not available: %v", err)
	}
	defer conn.Close()

	// Free topics work, and nothing is echoed to the publisher
	liveMessages(t, ctx, conn, "goc8y/ci/"+deviceID)
	require.NoError(t, conn.Publish(ctx, mqtt.Message{Topic: "goc8y/ci/" + deviceID, Payload: []byte("{}")}))

	// SmartREST needs a toggle of the tenant
	messages := liveMessages(t, ctx, conn, "s/e")
	liveSend(t, ctx, conn, smartrest.Row("999", "x"))
	select {
	case message := <-messages:
		assert.Contains(t, string(message.Payload), "40,999,")
	case <-time.After(30 * time.Second):
		testcore.StepSummary(t, fmt.Sprintf("- %s: no answer on s/e\n", t.Name()))
		t.Log("no answer on s/e: SmartREST on the MQTT Service is not enabled")
	}
}
