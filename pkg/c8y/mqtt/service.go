package mqtt

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/eclipse/paho.golang/packets"
	"github.com/eclipse/paho.golang/paho"
)

// serviceTransport is MQTT 5 with paho.golang.
type serviceTransport struct {
	events events
	log    libraryLog

	client  *paho.Client
	conn    net.Conn
	maximum int
	lost    sync.Once
}

func (t *serviceTransport) connect(ctx context.Context, conn net.Conn, l login) error {
	t.conn = conn
	fail := func(err error) { t.lost.Do(func() { t.events.lost(err) }) }
	t.client = paho.NewClient(paho.ClientConfig{
		Conn:          packets.NewThreadSafeConn(conn),
		ClientID:      l.clientID,
		PacketTimeout: ackTimeout,
		OnPublishReceived: []func(paho.PublishReceived) (bool, error){func(p paho.PublishReceived) (bool, error) {
			m := p.Packet
			t.events.message(Message{Topic: m.Topic, Payload: m.Payload, QoS: int(m.QoS), Retain: m.Retain})
			return true, nil
		}},
		OnClientError: fail,
		OnServerDisconnect: func(d *paho.Disconnect) {
			reason := ""
			if d.Properties != nil {
				reason = d.Properties.ReasonString
			}
			fail(&disconnectError{code: int(d.ReasonCode), reason: reason})
		},
	})
	t.client.SetDebugLogger(t.log)
	t.client.SetErrorLogger(t.log)

	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	ack, err := t.client.Connect(ctx, &paho.Connect{
		ClientID:     l.clientID,
		KeepAlive:    uint16(keepAlive / time.Second),
		CleanStart:   true,
		UsernameFlag: l.username != "",
		Username:     l.username,
		PasswordFlag: l.password != "",
		Password:     []byte(l.password),
	})
	if !stop() {
		return ctx.Err()
	}
	// Every reason code but 0 is a failure: paho.golang accepts codes below
	// 0x80, such as the 0x01 which Core MQTT answers to MQTT 5.
	if ack != nil && ack.ReasonCode != 0 {
		t.lost.Do(func() {}) // nothing was connected
		if err == nil {
			_ = t.client.Disconnect(&paho.Disconnect{})
		}
		_ = conn.Close()
		refused := &reasonError{code: int(ack.ReasonCode)}
		if ack.Properties != nil {
			refused.reason = ack.Properties.ReasonString
		}
		return refused
	}
	if err != nil {
		_ = conn.Close()
		return err
	}
	if ack.Properties != nil && ack.Properties.MaximumPacketSize != nil {
		t.maximum = int(*ack.Properties.MaximumPacketSize)
	}
	return conn.SetDeadline(time.Time{})
}

func (t *serviceTransport) publish(ctx context.Context, msg Message) error {
	resp, err := t.client.Publish(ctx, &paho.Publish{Topic: msg.Topic, Payload: msg.Payload, QoS: wireQoS(msg.QoS), Retain: msg.Retain})
	// Codes below 0x80 are success: 0x10 only says that nobody is subscribed.
	if resp != nil && resp.ReasonCode >= 0x80 {
		refused := &reasonError{code: int(resp.ReasonCode)}
		if resp.Properties != nil {
			refused.reason = resp.Properties.ReasonString
		}
		return refused
	}
	return err
}

func (t *serviceTransport) subscribe(ctx context.Context, topics []string) error {
	subs := make([]paho.SubscribeOptions, len(topics))
	for i, topic := range topics {
		subs[i] = paho.SubscribeOptions{Topic: topic, QoS: 1}
	}
	ack, err := t.client.Subscribe(ctx, &paho.Subscribe{Subscriptions: subs})
	if ack == nil {
		return err
	}
	var refused *reasonError
	var granted []string
	for i, code := range ack.Reasons {
		switch {
		case i >= len(topics):
		case code < 0x80:
			granted = append(granted, topics[i])
		case refused == nil:
			refused = &reasonError{code: int(code), topic: topics[i]}
			if ack.Properties != nil {
				refused.reason = ack.Properties.ReasonString
			}
		}
	}
	if refused == nil {
		return err
	}
	refused.granted = granted
	return refused
}

func (t *serviceTransport) unsubscribe(ctx context.Context, topics []string) error {
	_, err := t.client.Unsubscribe(ctx, &paho.Unsubscribe{Topics: topics})
	return err
}

func (t *serviceTransport) disconnect(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = t.client.Disconnect(&paho.Disconnect{})
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return t.conn.Close()
}

func (t *serviceTransport) maxPacket() int { return t.maximum }
