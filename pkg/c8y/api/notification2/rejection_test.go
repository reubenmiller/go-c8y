package notification2

import (
	"errors"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
)

// A token renewal which fails with a 4xx other than 408 and 429 rejects the
// subscription; any other error is retried by the client.
func Test_RejectedRenewal(t *testing.T) {
	cases := map[int]bool{
		http.StatusUnauthorized:        true,
		http.StatusForbidden:           true,
		http.StatusNotFound:            true,
		http.StatusUnprocessableEntity: true,
		http.StatusRequestTimeout:      false,
		http.StatusTooManyRequests:     false,
		http.StatusInternalServerError: false,
		http.StatusServiceUnavailable:  false,
	}
	for status, rejected := range cases {
		for _, err := range []error{&core.Error{Code: status}, core.Error{Code: status}} {
			got := rejectedRenewal(err)
			assert.Equal(t, rejected, errors.Is(got, notification2.ErrSubscriptionRejected), "status %d (%T)", status, err)
			assert.ErrorIs(t, got, err, "the error of the renewal is kept (status %d)", status)
		}
	}

	assert.NoError(t, rejectedRenewal(nil))
	netErr := errors.New("connection refused")
	assert.Same(t, netErr, rejectedRenewal(netErr), "an error without a status is retried")
}

// The state of this package, of package notification2, of the realtime client
// and of package stream is one type with the same values.
func Test_StateIsOneType(t *testing.T) {
	var handler func(stream.State, error) = func(stream.State, error) {}
	_ = notification2.ConnectionOptions{OnStateChange: handler}
	_ = realtime.ClientOptions{OnStateChange: handler}

	assert.True(t, StateConnected == notification2.StateConnected)
	assert.True(t, StateConnected == realtime.StateConnected)
	assert.True(t, StateReconnecting == stream.StateReconnecting)
	assert.True(t, StateRejected == realtime.StateRejected)
	assert.True(t, StateClosed == notification2.StateClosed)
	assert.Equal(t, "rejected", StateRejected.String())
}
