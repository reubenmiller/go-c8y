package notification2

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"

// ErrSubscriptionRejected is the error of a stream whose subscription the
// platform rejected. It is [notification2.ErrSubscriptionRejected] of package
// pkg/c8y/notification2 (the same value), so errors.Is matches either name.
// The doc of the original describes when a client stops with it.
var ErrSubscriptionRejected = notification2.ErrSubscriptionRejected

// ErrClientClosed is returned by a call on a client which was closed. It is
// [notification2.ErrClientClosed] of package pkg/c8y/notification2 (the same
// value), so errors.Is matches either name.
var ErrClientClosed = notification2.ErrClientClosed

// Client is the websocket client of a Notification 2.0 subscription, which
// [Service.CreateClient] returns. It is [notification2.Client] of package
// pkg/c8y/notification2 (an alias), so a caller of this package needs one
// import.
type Client = notification2.Client
