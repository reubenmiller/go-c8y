package retryrule

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/stretchr/testify/assert"
)

func apiError(code int, retryAfter string) error {
	e := core.Error{Code: code, Response: &http.Response{Header: http.Header{}}}
	if retryAfter != "" {
		e.Response.Header.Set("Retry-After", retryAfter)
	}
	return e
}

func TestResendable(t *testing.T) {
	batchInner := apiError(500, "").(core.Error)
	dial := &net.OpError{Op: "dial", Err: errors.New("connection refused")}
	read := &net.OpError{Op: "read", Err: errors.New("connection reset by peer")}
	tests := []struct {
		name       string
		err        error
		idempotent bool
		want       bool
	}{
		{"no error", nil, true, false},
		{"500 idempotent", apiError(500, ""), true, true},
		{"500 not idempotent", apiError(500, ""), false, false},
		{"502 not idempotent", apiError(502, ""), false, false},
		{"503 not idempotent", apiError(503, ""), false, false},
		{"503 with Retry-After not idempotent", apiError(503, "5"), false, true},
		{"429 not idempotent", apiError(429, ""), false, true},
		{"404 idempotent", apiError(404, ""), true, false},
		{"timeout not idempotent", fmt.Errorf("send: %w", timeoutErr{}), false, false},
		{"timeout idempotent", fmt.Errorf("send: %w", timeoutErr{}), true, true},
		{"refused connection not idempotent", fmt.Errorf("send: %w", dial), false, true},
		{"reset connection not idempotent", fmt.Errorf("send: %w", read), false, false},
		{"reset connection idempotent", fmt.Errorf("send: %w", read), true, true},
		{"unknown host not idempotent", &net.DNSError{Err: "no such host", Name: "x"}, false, true},
		{"open circuit not idempotent", core.ErrCircuitOpen, false, true},
		{"empty id", core.ErrEmptyID, true, false},
		{"batch error idempotent", &core.BatchError{Err: &batchInner, Index: 1}, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Resendable(tc.err, tc.idempotent))
		})
	}
}

// timeoutErr is a network timeout.
type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }
