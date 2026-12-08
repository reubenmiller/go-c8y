package notification2

import (
	"errors"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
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
