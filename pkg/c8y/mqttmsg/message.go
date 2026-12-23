// Package mqttmsg is the MQTT message which the MQTT and SmartREST packages
// share: package smartrest builds a [Message], and a connection publishes and
// receives it. It depends on the standard library only, so a program which
// only reads or writes SmartREST does not compile an MQTT library.
package mqttmsg

import (
	"encoding/json"
	"time"
	"unicode/utf8"
)

// timeLayout is RFC 3339 with milliseconds.
const timeLayout = "2006-01-02T15:04:05.000Z07:00"

// Message is one MQTT message.
type Message struct {
	// Topic the message is published to, or was received on.
	Topic string
	// Payload of the message. It does not have to be text.
	Payload []byte
	// QoS to publish with. 0 is the default, which is QoS 1. A negative value
	// (mqtt.AtMostOnce) publishes with QoS 0. A received message has the QoS
	// it was delivered with.
	QoS int
	// Retain asks the broker to keep the message for later subscribers. Not
	// every endpoint supports it.
	Retain bool
	// Time the message was received. It is ignored when publishing.
	Time time.Time
}

// MarshalJSON writes topic, payload (text) or payloadBase64 (when the payload
// is not valid UTF-8), qos, retain (only when true) and time (RFC 3339 with
// milliseconds, only when set).
func (m Message) MarshalJSON() ([]byte, error) {
	doc := struct {
		Topic         string  `json:"topic"`
		Payload       *string `json:"payload,omitempty"`
		PayloadBase64 []byte  `json:"payloadBase64,omitempty"`
		QoS           int     `json:"qos"`
		Retain        bool    `json:"retain,omitempty"`
		Time          string  `json:"time,omitempty"`
	}{Topic: m.Topic, QoS: m.QoS, Retain: m.Retain}
	if utf8.Valid(m.Payload) {
		text := string(m.Payload)
		doc.Payload = &text
	} else {
		doc.PayloadBase64 = m.Payload
	}
	if !m.Time.IsZero() {
		doc.Time = m.Time.Format(timeLayout)
	}
	return json.Marshal(doc)
}
