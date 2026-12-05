package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/tidwall/gjson"
)

// Notification2Subscription notification subscription object
type Notification2Subscription struct {
	jsondoc.Facade
}

// NewNotification2Subscription wraps the JSON document b as a Notification2Subscription.
func NewNotification2Subscription(data []byte) Notification2Subscription {
	return Notification2Subscription{jsondoc.Facade{JSONDoc: jsondoc.New(data)}}
}

// ID returns the "id" property.
func (n Notification2Subscription) ID() string {
	return n.Get("id").String()
}

// Self returns the "self" property.
func (n Notification2Subscription) Self() string {
	return n.Get("self").String()
}

// Context returns the "context" property.
func (n Notification2Subscription) Context() string {
	return n.Get("context").String()
}

// Subscription returns the "subscription" property.
func (n Notification2Subscription) Subscription() string {
	return n.Get("subscription").String()
}

// SourceID returns the "source.id" property.
func (n Notification2Subscription) SourceID() string {
	return n.Get("source.id").String()
}

// SourceName is the name of the managed object the subscription is for
// (empty for tenant subscriptions).
func (n Notification2Subscription) SourceName() string {
	return n.Get("source.name").String()
}

// SourceSelf returns the "source.self" property.
func (n Notification2Subscription) SourceSelf() string {
	return n.Get("source.self").String()
}

// FragmentsToCopy returns the fragments which are copied into each notification.
func (n Notification2Subscription) FragmentsToCopy() []string {
	fragments := make([]string, 0)
	n.Get("fragmentsToCopy").ForEach(func(key, value gjson.Result) bool {
		fragments = append(fragments, value.String())
		return true
	})
	return fragments
}

// SubscriptionFilterAPIs returns the APIs of the subscription filter (subscriptionFilter.apis).
func (n Notification2Subscription) SubscriptionFilterAPIs() []string {
	apis := make([]string, 0)
	n.Get("subscriptionFilter.apis").ForEach(func(key, value gjson.Result) bool {
		apis = append(apis, value.String())
		return true
	})
	return apis
}

// SubscriptionFilterTypeFilter returns the "subscriptionFilter.typeFilter" property.
func (n Notification2Subscription) SubscriptionFilterTypeFilter() string {
	return n.Get("subscriptionFilter.typeFilter").String()
}
