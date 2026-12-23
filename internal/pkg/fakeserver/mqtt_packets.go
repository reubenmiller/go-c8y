package fakeserver

import (
	"bufio"
	"bytes"
	"errors"
	"io"

	v5 "github.com/eclipse/paho.golang/packets"
	v3 "github.com/eclipse/paho.mqtt.golang/packets"
)

// The wire format of the fake MQTT broker: the packet codecs of the two MQTT
// client libraries, behind one set of types.

const protocolV5 = 5

type mqttKind int

const (
	kindOther mqttKind = iota
	kindConnect
	kindPublish
	kindPubrel
	kindSubscribe
	kindUnsubscribe
	kindPing
	kindDisconnect
)

// mqttPacket is a received packet.
type mqttPacket struct {
	kind mqttKind
	id   uint16

	// CONNECT
	version  byte
	clientID string
	username string
	password string
	clean    bool

	// PUBLISH
	topic   string
	payload []byte
	qos     byte
	retain  bool

	// SUBSCRIBE and UNSUBSCRIBE
	filters []string
	qoss    []byte
}

var errPacketTooLarge = errors.New("packet too large")

// readFrame reads the bytes of one packet of at most limit bytes of body.
func readFrame(r *bufio.Reader, limit int) ([]byte, error) {
	first, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	frame := []byte{first}
	length, shift := 0, 0
	for {
		b, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		frame = append(frame, b)
		length |= int(b&0x7f) << shift
		if b&0x80 == 0 {
			break
		}
		if shift += 7; shift > 21 {
			return nil, errors.New("malformed remaining length")
		}
	}
	if length > limit {
		return nil, errPacketTooLarge
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return append(frame, body...), nil
}

// connectVersion is the protocol level of a CONNECT frame.
func connectVersion(frame []byte) (byte, bool) {
	if frame[0]>>4 != 1 {
		return 0, false
	}
	i := 1
	for i < len(frame) && frame[i]&0x80 != 0 {
		i++
	}
	i++ // the last byte of the remaining length
	if i+2 > len(frame) {
		return 0, false
	}
	i += 2 + int(frame[i])<<8 + int(frame[i+1])
	if i >= len(frame) {
		return 0, false
	}
	return frame[i], true
}

func decodePacket(frame []byte, version byte) (mqttPacket, error) {
	if version == protocolV5 {
		return decodeV5(frame)
	}
	return decodeV3(frame)
}

func decodeV3(frame []byte) (mqttPacket, error) {
	var p mqttPacket
	raw, err := v3.ReadPacket(bytes.NewReader(frame))
	if err != nil {
		return p, err
	}
	switch m := raw.(type) {
	case *v3.ConnectPacket:
		p = mqttPacket{kind: kindConnect, version: m.ProtocolVersion, clientID: m.ClientIdentifier, username: m.Username, password: string(m.Password), clean: m.CleanSession}
	case *v3.PublishPacket:
		p = mqttPacket{kind: kindPublish, id: m.MessageID, topic: m.TopicName, payload: m.Payload, qos: m.Qos, retain: m.Retain}
	case *v3.PubrelPacket:
		p = mqttPacket{kind: kindPubrel, id: m.MessageID}
	case *v3.SubscribePacket:
		p = mqttPacket{kind: kindSubscribe, id: m.MessageID, filters: m.Topics, qoss: m.Qoss}
	case *v3.UnsubscribePacket:
		p = mqttPacket{kind: kindUnsubscribe, id: m.MessageID, filters: m.Topics}
	case *v3.PingreqPacket:
		p.kind = kindPing
	case *v3.DisconnectPacket:
		p.kind = kindDisconnect
	}
	return p, nil
}

func decodeV5(frame []byte) (mqttPacket, error) {
	var p mqttPacket
	raw, err := v5.ReadPacket(bytes.NewReader(frame))
	if err != nil {
		return p, err
	}
	switch m := raw.Content.(type) {
	case *v5.Connect:
		p = mqttPacket{kind: kindConnect, version: m.ProtocolVersion, clientID: m.ClientID, username: m.Username, password: string(m.Password), clean: m.CleanStart}
	case *v5.Publish:
		p = mqttPacket{kind: kindPublish, id: m.PacketID, topic: m.Topic, payload: m.Payload, qos: m.QoS, retain: m.Retain}
	case *v5.Pubrel:
		p = mqttPacket{kind: kindPubrel, id: m.PacketID}
	case *v5.Subscribe:
		p = mqttPacket{kind: kindSubscribe, id: m.PacketID}
		for _, s := range m.Subscriptions {
			p.filters = append(p.filters, s.Topic)
			p.qoss = append(p.qoss, s.QoS)
		}
	case *v5.Unsubscribe:
		p = mqttPacket{kind: kindUnsubscribe, id: m.PacketID, filters: m.Topics}
	case *v5.Pingreq:
		p.kind = kindPing
	case *v5.Disconnect:
		p.kind = kindDisconnect
	}
	return p, nil
}

// encode writes a packet of the client's version: fill v3 or v5.
func encodeV3(packetType byte, fill func(v3.ControlPacket)) []byte {
	p := v3.NewControlPacket(packetType)
	if fill != nil {
		fill(p)
	}
	var b bytes.Buffer
	_ = p.Write(&b)
	return b.Bytes()
}

func encodeV5(packetType byte, fill func(content any)) []byte {
	p := v5.NewControlPacket(packetType)
	if fill != nil {
		fill(p.Content)
	}
	var b bytes.Buffer
	_, _ = p.WriteTo(&b)
	return b.Bytes()
}

// connackPacket answers a CONNECT. MQTT 5 also tells the limits of the MQTT
// Service.
func connackPacket(version, code byte) []byte {
	if version != protocolV5 {
		return encodeV3(v3.Connack, func(p v3.ControlPacket) { p.(*v3.ConnackPacket).ReturnCode = code })
	}
	return encodeV5(v5.CONNACK, func(c any) {
		ack := c.(*v5.Connack)
		ack.ReasonCode = code
		if code == 0 {
			maxQoS, retain, maxPacket := byte(1), byte(0), uint32(serviceMaxPacket)
			ack.Properties.MaximumQOS, ack.Properties.RetainAvailable, ack.Properties.MaximumPacketSize = &maxQoS, &retain, &maxPacket
		}
	})
}

// ackPacket is a PUBACK, PUBREC or PUBCOMP. A reason is MQTT 5 only.
func ackPacket(version byte, qos byte, id uint16, reason byte, text string) []byte {
	if version != protocolV5 {
		if qos == 2 {
			return encodeV3(v3.Pubrec, func(p v3.ControlPacket) { p.(*v3.PubrecPacket).MessageID = id })
		}
		return encodeV3(v3.Puback, func(p v3.ControlPacket) { p.(*v3.PubackPacket).MessageID = id })
	}
	return encodeV5(v5.PUBACK, func(c any) {
		ack := c.(*v5.Puback)
		ack.PacketID, ack.ReasonCode, ack.Properties.ReasonString = id, reason, text
	})
}

func pubcompPacket(version byte, id uint16) []byte {
	if version != protocolV5 {
		return encodeV3(v3.Pubcomp, func(p v3.ControlPacket) { p.(*v3.PubcompPacket).MessageID = id })
	}
	return encodeV5(v5.PUBCOMP, func(c any) { c.(*v5.Pubcomp).PacketID = id })
}

func subackPacket(version byte, id uint16, codes []byte) []byte {
	if version != protocolV5 {
		return encodeV3(v3.Suback, func(p v3.ControlPacket) {
			ack := p.(*v3.SubackPacket)
			ack.MessageID, ack.ReturnCodes = id, codes
		})
	}
	return encodeV5(v5.SUBACK, func(c any) {
		ack := c.(*v5.Suback)
		ack.PacketID, ack.Reasons = id, codes
	})
}

func unsubackPacket(version byte, id uint16, topics int) []byte {
	if version != protocolV5 {
		return encodeV3(v3.Unsuback, func(p v3.ControlPacket) { p.(*v3.UnsubackPacket).MessageID = id })
	}
	return encodeV5(v5.UNSUBACK, func(c any) {
		ack := c.(*v5.Unsuback)
		ack.PacketID, ack.Reasons = id, make([]byte, topics)
	})
}

func pingrespPacket(version byte) []byte {
	if version != protocolV5 {
		return encodeV3(v3.Pingresp, nil)
	}
	return encodeV5(v5.PINGRESP, nil)
}

func publishPacket(version byte, id uint16, topic string, payload []byte, qos byte) []byte {
	if version != protocolV5 {
		return encodeV3(v3.Publish, func(p v3.ControlPacket) {
			m := p.(*v3.PublishPacket)
			m.MessageID, m.TopicName, m.Payload, m.Qos = id, topic, payload, qos
		})
	}
	return encodeV5(v5.PUBLISH, func(c any) {
		m := c.(*v5.Publish)
		m.PacketID, m.Topic, m.Payload, m.QoS = id, topic, payload, qos
	})
}

// disconnectPacket is the DISCONNECT of the broker, which MQTT 5 has only.
func disconnectPacket(reason byte, text string) []byte {
	return encodeV5(v5.DISCONNECT, func(c any) {
		d := c.(*v5.Disconnect)
		d.ReasonCode, d.Properties.ReasonString = reason, text
	})
}
