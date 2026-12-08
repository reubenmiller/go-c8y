package notification2

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Only a 4xx status other than 408 and 429 rejects a subscription; a timeout, a
// rate limit and a 5xx are retried.
func Test_RejectedUpgrade_Status(t *testing.T) {
	dialErr := errors.New("websocket: bad handshake")
	cases := map[int]bool{
		http.StatusBadRequest:          true,
		http.StatusUnauthorized:        true,
		http.StatusForbidden:           true,
		http.StatusNotFound:            true,
		http.StatusRequestTimeout:      false,
		http.StatusTooManyRequests:     false,
		http.StatusInternalServerError: false,
		http.StatusServiceUnavailable:  false,
	}
	for status, rejected := range cases {
		err := rejectedUpgrade(&http.Response{StatusCode: status}, dialErr)
		assert.Equal(t, rejected, errors.Is(err, ErrSubscriptionRejected), "status %d", status)
		assert.Equal(t, dialErr.Error(), err.Error(), "the text of the dial error is kept (status %d)", status)
		assert.ErrorIs(t, err, dialErr)
	}

	assert.NoError(t, rejectedUpgrade(&http.Response{StatusCode: http.StatusSwitchingProtocols}, nil))
	assert.Same(t, dialErr, rejectedUpgrade(nil, dialErr), "a dial error without a response is kept")
}
