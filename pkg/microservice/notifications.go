package microservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/logattr"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	notification2api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
)

// NotificationMessage is one Notification 2.0 message.
type NotificationMessage = notification2.StreamData[jsondoc.JSONDoc]

// Reconnect backoff for SubscribeNotifications. Variables so tests can
// shorten them.
var (
	notificationMinBackoff = time.Second
	notificationMaxBackoff = 30 * time.Second
)

// NotificationOptions are the options of [Microservice.SubscribeNotifications].
type NotificationOptions struct {
	// ClientOptions are the options of the token and the connection: the
	// consumer, the token options (subscription name, filters) and the logger.
	// Options.Subscription defaults to Subscription.Subscription when it is
	// empty and Subscription is set.
	notification2api.ClientOptions

	// Subscription, when set, is created as the tenant's service user before
	// the first connect and again after a rejection. A 409 (the subscription
	// exists) is not an error. When it is nil the helper only creates the
	// token, and a rejection ends the call.
	Subscription *notification2api.CreateOptions

	// OnStateChange gets the state of the connection of the tenant: the
	// states of the client (see [notification2.ConnectionOptions]) and
	// [notification2.StateRejected] when a token request is refused with 404.
	// The calls are serialized. Return quickly.
	OnStateChange func(tenant string, state notification2.State, err error)
}

// SubscribeNotifications receives Notification 2.0 messages for tenant until
// ctx is canceled. The token, and the subscription when opts.Subscription is
// set, are created as the tenant's service user. After a connection loss it
// reconnects with a fresh token, with backoff. Every stream error is logged
// with the tenant. When ctx is canceled it unsubscribes, stops the client, and
// returns nil. It returns nil only then.
//
// When the platform rejects the connection (a websocket upgrade or a token
// request answered with a 4xx status; see
// [notification2api.ErrSubscriptionRejected]) and opts.Subscription is nil, the
// call returns an error for which errors.Is(err,
// notification2api.ErrSubscriptionRejected) is true. When opts.Subscription is
// set, the helper creates the subscription again and reconnects; if creating it
// fails, the call returns that error. A deleted subscription is not such a
// rejection: the stream stays open and goes quiet, and a token request for its
// name still answers 200 (see the "Deleted subscriptions and expired tokens"
// section of the package doc of pkg/c8y/api/notification2). With
// opts.Subscription set, the subscription is created again only after a
// rejection, so a service which must notice a deleted subscription has to list
// its subscriptions now and then. To see the connection state, for example
// for a health check, set opts.OnStateChange.
//
// Typical use with WatchSubscriptions: start it in OnTenantAdded with a
// per-tenant context, and cancel that context in OnTenantRemoved.
//
// A message is acknowledged after handler returns nil; when handler returns an
// error the message is not acknowledged, so the platform delivers it again.
// Return quickly or hand work to another goroutine.
func (m *Microservice) SubscribeNotifications(ctx context.Context, tenant string, opts NotificationOptions, handler func(ctx context.Context, msg NotificationMessage) error) error {
	log := m.Client.Logger()
	backoff := notificationMinBackoff
	wait := func() bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, notificationMaxBackoff)
		return true
	}

	client := opts.ClientOptions
	if client.Options.Subscription == "" && opts.Subscription != nil {
		client.Options.Subscription = opts.Subscription.Subscription
	}
	// report delivers a state to opts.OnStateChange. The client and the helper
	// both report, so the calls are serialized with stateMu, and
	// rejectedReported (guarded by stateMu) keeps StateRejected to one call per
	// round: the helper reports it itself when the failure came before a client
	// existed.
	var stateMu sync.Mutex
	rejectedReported := false
	report := func(state notification2.State, err error) {
		stateMu.Lock()
		defer stateMu.Unlock()
		if state == notification2.StateRejected {
			if rejectedReported {
				return
			}
			rejectedReported = true
		}
		if opts.OnStateChange != nil {
			opts.OnStateChange(tenant, state, err)
		}
	}
	userCallback := client.ConnectionOptions.OnStateChange
	client.ConnectionOptions.OnStateChange = func(state notification2.State, err error) {
		if userCallback != nil {
			userCallback(state, err)
		}
		report(state, err)
	}

	createSubscription := opts.Subscription != nil
	for ctx.Err() == nil {
		tenantCtx := m.WithServiceUser(ctx, tenant)
		if createSubscription {
			if res := m.Client.Notification2.Create(tenantCtx, *opts.Subscription).IgnoreConflict(); res.Err != nil {
				if ctx.Err() != nil {
					return nil //nolint:nilerr // a canceled ctx ends the call without an error
				}
				return fmt.Errorf("create the notification subscription of tenant %s: %w", tenant, res.Err)
			}
			createSubscription = false
		}

		stateMu.Lock()
		rejectedReported = false
		stateMu.Unlock()
		var rejection error
		res := m.Client.Notification2.SubscribeStream(tenantCtx, notification2api.SubscribeStreamOptions{ClientOptions: client})
		if res.Err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // a canceled ctx ends the call without an error
			}
			rejection = rejectedError(res.Err)
			if rejection == nil {
				log.Warn("Notification subscription failed, retrying", "tenant", tenant, "err", res.Err, logattr.Duration("retryIn", backoff))
				if !wait() {
					return nil
				}
				continue
			}
		} else {
			backoff = notificationMinBackoff
			stream := res.Data
			for msg, err := range stream.Items() {
				if err != nil {
					if ctx.Err() == nil {
						log.Warn("Notification stream error", "tenant", tenant, "err", err)
						if errors.Is(err, notification2api.ErrSubscriptionRejected) {
							rejection = err
						}
					}
					break
				}
				if herr := handler(ctx, msg); herr != nil {
					// Not acknowledged: the platform redelivers it.
					log.Warn("Notification handler failed", "tenant", tenant, "err", herr)
					continue
				}
				if aerr := stream.AcknowledgeMessage(msg.Identifier); aerr != nil {
					log.Warn("Failed to acknowledge notification", "tenant", tenant, "err", aerr)
				}
			}
			_ = stream.Close()
		}
		if ctx.Err() != nil {
			return nil
		}

		if rejection != nil {
			report(notification2.StateRejected, rejection)
			if opts.Subscription == nil {
				return fmt.Errorf("notification subscription of tenant %s: %w", tenant, rejection)
			}
			log.Warn("Notification subscription rejected, creating it again", "tenant", tenant, "err", rejection, logattr.Duration("retryIn", backoff))
			createSubscription = true
			if !wait() {
				return nil
			}
			continue
		}
		log.Info("Notification stream ended, reconnecting", "tenant", tenant)
		if !wait() {
			return nil
		}
	}
	return nil
}

// rejectedError returns err as a rejection (an error which wraps
// notification2api.ErrSubscriptionRejected) when the platform answered the
// request of the token or of the connection with a status which says the
// subscription is gone, and nil otherwise.
func rejectedError(err error) error {
	if errors.Is(err, notification2api.ErrSubscriptionRejected) {
		return err
	}
	var cerr core.Error
	var pcerr *core.Error
	code := 0
	switch {
	case errors.As(err, &pcerr) && pcerr != nil:
		code = pcerr.Code
	case errors.As(err, &cerr):
		code = cerr.Code
	}
	if code == http.StatusNotFound {
		return fmt.Errorf("%w: the token request failed with status %d: %w", notification2api.ErrSubscriptionRejected, code, err)
	}
	return nil
}
