package mqtt

import (
	"context"
	"log/slog"
	"net"
	"net/url"
	"sync"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

// coreTransport is MQTT 3.1.1 with paho.mqtt.golang.
type coreTransport struct {
	events events
	log    libraryLog

	client paho.Client
	conn   net.Conn
	lost   sync.Once
	// handover is held while the library takes a message. It takes one at a
	// time and does not watch a context: the others wait here, with one.
	handover chan struct{}
}

func (t *coreTransport) connect(ctx context.Context, conn net.Conn, l login) error {
	t.conn = conn
	t.handover = make(chan struct{}, 1)
	opts := paho.NewClientOptions().
		AddBroker("tcp://broker.invalid:1883"). // the connection is made already
		SetCustomOpenConnectionFn(func(*url.URL, paho.ClientOptions) (net.Conn, error) { return conn, nil }).
		SetClientID(l.clientID).
		SetProtocolVersion(4).
		SetCleanSession(true).
		SetAutoReconnect(false).
		SetConnectRetry(false).
		SetResumeSubs(false).
		SetOrderMatters(true).
		SetStore(paho.NewMemoryStore()).
		SetKeepAlive(keepAlive).
		SetPingTimeout(10 * time.Second).
		SetConnectTimeout(ackTimeout).
		SetWriteTimeout(writeTimeout).
		SetLogger(slog.New(t.log)).
		SetDefaultPublishHandler(func(_ paho.Client, m paho.Message) {
			t.events.message(Message{Topic: m.Topic(), Payload: m.Payload(), QoS: int(m.Qos()), Retain: m.Retained()})
		}).
		SetConnectionLostHandler(func(_ paho.Client, err error) {
			t.lost.Do(func() { t.events.lost(err) })
		})
	if l.username != "" {
		opts.SetUsername(l.username).SetPassword(l.password)
	}
	t.client = paho.NewClient(opts)

	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	token := t.client.Connect()
	<-token.Done()
	if !stop() {
		t.client.Disconnect(0)
		return ctx.Err()
	}
	err := token.Error()
	if err == nil {
		return nil
	}
	_ = conn.Close()
	if code := token.(*paho.ConnectToken).ReturnCode(); code >= 1 && code <= 5 {
		return &reasonError{code: int(code)}
	}
	return err
}

// await waits for a token of the library.
func await(ctx context.Context, token paho.Token) error {
	select {
	case <-token.Done():
		return token.Error()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t *coreTransport) publish(ctx context.Context, msg Message) error {
	select {
	case t.handover <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	token := t.client.Publish(msg.Topic, wireQoS(msg.QoS), msg.Retain, msg.Payload)
	<-t.handover
	return await(ctx, token)
}

func (t *coreTransport) subscribe(ctx context.Context, topics []string) error {
	filters := make(map[string]byte, len(topics))
	for _, topic := range topics {
		filters[topic] = 1
	}
	token := t.client.SubscribeMultiple(filters, nil)
	if err := await(ctx, token); err != nil {
		return err
	}
	// A refused topic is not an error of the token.
	result := token.(*paho.SubscribeToken).Result()
	var refused *reasonError
	var granted []string
	for _, topic := range topics {
		if result[topic] < 0x80 {
			granted = append(granted, topic)
		} else if refused == nil {
			refused = &reasonError{code: int(result[topic]), reason: "subscription refused", topic: topic}
		}
	}
	if refused == nil {
		return nil
	}
	refused.granted = granted
	return refused
}

func (t *coreTransport) unsubscribe(ctx context.Context, topics []string) error {
	return await(ctx, t.client.Unsubscribe(topics...))
}

func (t *coreTransport) disconnect(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		t.client.Disconnect(100)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return t.conn.Close()
}

func (t *coreTransport) maxPacket() int { return 0 }
