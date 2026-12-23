// Package mqtt connects to the MQTT brokers of Cumulocity: Core MQTT ([Core],
// port 8883, MQTT 3.1.1) and the MQTT Service ([Service], port 9883, MQTT 5).
// It takes the host, the tenant, the TLS settings and the proxy from an
// api.Client, which does not import it: a program which does not use MQTT does
// not compile an MQTT library.
//
// Send SmartREST rows and read the operations of a device on Core MQTT:
//
//	conn, err := mqtt.Connect(ctx, client, mqtt.Options{
//		ClientID: "dev01",
//		Auth:     mqtt.Password("device_dev01", password),
//	})
//	if err != nil {
//		return err
//	}
//	defer conn.Close()
//
//	// The first message creates the device. Core MQTT refuses s/ds before.
//	if err := conn.Publish(ctx, smartrest.Message(smartrest.Device("dev01", "c8y_Test"))); err != nil {
//		return err
//	}
//	for msg, err := range conn.Subscribe(ctx, smartrest.TopicDownstream, smartrest.TopicErrors).Items() {
//		if err != nil {
//			return err
//		}
//		fmt.Printf("%s %s\n", msg.Topic, msg.Payload)
//	}
//
// Use any topic on the MQTT Service with a device certificate:
//
//	conn, err := mqtt.Connect(ctx, client, mqtt.Options{
//		Endpoint: mqtt.Service,
//		ClientID: "dev01",
//		Auth:     mqtt.CertificateFiles("dev01.crt", "dev01.key"),
//	})
//	if err != nil {
//		return err
//	}
//	defer conn.Close()
//	return conn.Publish(ctx, mqtt.Message{Topic: "sensors/room1", Payload: []byte(`{"t":25}`)})
//
// The MQTT Service isolates devices: a client does not receive what it or
// another device publishes. A user (also a device user) may only use SmartREST
// topics there.
//
// # Credentials
//
// MQTT takes a username and password or a device certificate. No endpoint
// accepts a token, so a client which logged in with SSO needs the credentials
// of a device ([ErrNoCredentials]).
//
// # One client ID, one connection
//
// A client ID should be connected once. Connecting with the ID of a real
// device takes it offline, or takes its operations. The MQTT Service closes the
// older connection. Core MQTT does not do so reliably: both can stay connected,
// and only the newer one gets operations. One [Conn] can publish and subscribe
// from several goroutines, so a program needs one connection.
//
// After a network failure a Conn connects again by itself and subscribes its
// topics again. It does not do so when the platform closed the connection in an
// orderly way or said that another client took over, because two clients would
// push each other out forever. A program which has to run on connects again
// after a pause of at least 30 s:
//
//	for {
//		err := serve(ctx, client) // Connect, Subscribe, read until the error
//		if ctx.Err() != nil {
//			return ctx.Err()
//		}
//		slog.Warn("connection ended", "err", err)
//		select {
//		case <-ctx.Done():
//			return ctx.Err()
//		case <-time.After(30 * time.Second):
//		}
//	}
package mqtt
