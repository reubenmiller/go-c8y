package httpcore

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/stretchr/testify/assert"
	"resty.dev/v3"
)

func validateRequest(configure func(r *resty.Request)) error {
	c := resty.New()
	defer c.Close()
	req := c.R().SetMethod(resty.MethodGet)
	configure(req)
	return NewTryRequest(c, req).validate()
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name      string
		configure func(r *resty.Request)
		wantErr   bool
	}{
		{"all values set", func(r *resty.Request) { r.SetPathParam("id", "12").SetURL("/events/{id}") }, false},
		{"no parameters", func(r *resty.Request) { r.SetURL("/events") }, false},
		{"empty value", func(r *resty.Request) { r.SetPathParam("id", "").SetURL("/events/{id}") }, true},
		{"blank value", func(r *resty.Request) { r.SetPathParam("id", "  ").SetURL("/events/{id}") }, true},
		{"unresolved placeholder", func(r *resty.Request) { r.SetURL("/events/{id}") }, true},
		{"second placeholder missing", func(r *resty.Request) { r.SetPathParam("a", "1").SetURL("/x/{a}/y/{b}") }, true},
		{"tenant id is exempt", func(r *resty.Request) { r.SetURL("/tenant/tenants/{tenantId}") }, false},
		{"empty tenant id is exempt", func(r *resty.Request) { r.SetPathParam("tenantId", "").SetURL("/tenant/tenants/{tenantId}") }, false},
		{"braces in the query are not placeholders", func(r *resty.Request) { r.SetURL("/events?q={x}") }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRequest(tc.configure)
			if !tc.wantErr {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, core.ErrEmptyID)
			assert.False(t, core.IsTemporary(err))
		})
	}
}

func TestValidate_NilRequest(t *testing.T) {
	var r *TryRequest
	assert.NoError(t, r.validate())
}
