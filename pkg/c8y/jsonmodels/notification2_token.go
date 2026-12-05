package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Notification2Token notification2 token which can be used by client to subscribe to notifications
type Notification2Token struct {
	jsondoc.Facade
}

// NewNotification2Token wraps the JSON document b as a Notification2Token.
func NewNotification2Token(data []byte) Notification2Token {
	return Notification2Token{jsondoc.Facade{JSONDoc: jsondoc.New(data)}}
}

// Token returns the "token" property.
func (n Notification2Token) Token() string {
	return n.Get("token").String()
}
