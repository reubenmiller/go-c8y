package mqtt

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveAddress(t *testing.T) {
	https, _ := url.Parse("https://example.cumulocity.com:8443/path")
	plain, _ := url.Parse("http://localhost:8111")
	cases := []struct {
		base     *url.URL
		endpoint Endpoint
		url      string
		want     string
	}{
		{https, Core, "", "mqtts://example.cumulocity.com:8883"},
		{https, Service, "", "mqtts://example.cumulocity.com:9883"},
		{plain, Core, "", "mqtt://localhost:1883"},
		{plain, Service, "", "mqtt://localhost:2883"},
		{nil, Core, "tls://host", "mqtts://host:8883"},
		{nil, Core, "tcp://host:1234", "mqtt://host:1234"},
		{nil, Core, "wss://host", "wss://host:443/mqtt"},
		{nil, Core, "ws://host/custom", "ws://host:80/custom"},
		{nil, Service, "mqtt://[::1]", "mqtt://[::1]:2883"},
	}
	for _, tc := range cases {
		got, err := resolveAddress(tc.base, tc.endpoint, tc.url)
		require.NoError(t, err, tc.url)
		assert.Equal(t, tc.want, got.String())
	}
	for _, bad := range []string{"", "host:8883", "http://host", "mqtt://", "mqtt://user:pw@host", "mqtt://host/path", "mqtt://host?a=1", "mqtt://host#x", "mqtt://%"} {
		_, err := resolveAddress(nil, Core, bad)
		assert.Error(t, err, bad)
	}
	_, err := resolveAddress(nil, Service, "wss://host/mqtt")
	assert.ErrorIs(t, err, ErrNotSupported)
}

func TestLossIsFinal(t *testing.T) {
	cases := []struct {
		err  error
		want error // nil: reconnect
	}{
		{&disconnectError{code: 0x98}, ErrReplaced},
		{&disconnectError{code: 0x8E}, ErrReplaced},
		{&disconnectError{code: 0x88}, nil},
		{&disconnectError{code: 0x89}, nil},
		{&disconnectError{code: 0x8B}, nil},
		{&disconnectError{code: 0x95}, ErrConnectionLost},
		{&disconnectError{code: 0}, ErrConnectionLost},
		{io.EOF, ErrConnectionLost},
		{fmt.Errorf("read: %w", io.EOF), ErrConnectionLost},
		{&websocket.CloseError{Code: websocket.CloseNormalClosure}, ErrConnectionLost},
		{&websocket.CloseError{Code: websocket.CloseGoingAway}, nil},
		{io.ErrUnexpectedEOF, nil},
		{&net.OpError{Op: "read", Err: errors.New("connection reset by peer")}, nil},
	}
	c := newConn(Service, "id", slog.New(slog.DiscardHandler))
	for _, tc := range cases {
		got := c.lossIsFinal(tc.err)
		if tc.want == nil {
			assert.Nil(t, got, "%v", tc.err)
			continue
		}
		require.NotNil(t, got, "%v", tc.err)
		assert.ErrorIs(t, got, tc.want)
	}
}

func TestTopics(t *testing.T) {
	for _, filter := range []string{"a", "a/b", "#", "a/#", "+", "a/+/c"} {
		assert.True(t, validFilter(filter), filter)
	}
	for _, filter := range []string{"", "a/#/b", "a#", "a+", "a/\x00"} {
		assert.False(t, validFilter(filter), filter)
	}
	assert.True(t, topicMatches("s/ds", "s/ds"))
	assert.True(t, topicMatches("s/#", "s/dc/x"))
	assert.True(t, topicMatches("s/+", "s/ds"))
	assert.False(t, topicMatches("s/+", "s/dc/x"))
	assert.False(t, topicMatches("s/ds", "s/e"))
	assert.False(t, topicMatches("s", "s/e"))
}

func TestAuthHasNoSecrets(t *testing.T) {
	for _, auth := range []Auth{{}, Password("user", "secret-value"), CertificateFiles("c.pem", "k.pem"), {kind: authCertificate}} {
		for _, text := range []string{
			auth.String(), auth.GoString(), auth.LogValue().String(),
			fmt.Sprintf("%v %+v %#v", auth, auth, auth),
			fmt.Sprintf("%v %+v %#v", Options{Auth: auth}, Options{Auth: auth}, Options{Auth: auth}),
		} {
			assert.NotContains(t, text, "secret-value")
		}
	}
	assert.Equal(t, "core service endpoint(7)", fmt.Sprintf("%s %s %s", Core, Service, Endpoint(7)))
}
