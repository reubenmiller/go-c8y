// Command notification2-microservice is a MULTI_TENANT microservice that
// consumes Notification 2.0 messages for every subscribed tenant.
//
// WatchSubscriptions reports tenants as they subscribe and unsubscribe. For
// each tenant it starts SubscribeNotifications (running as the tenant's
// service user) and cancels it when the tenant unsubscribes.
//
// For every event of the type c8y_MyEvent the handler writes a summary event
// of the type c8y_MyEventSummary on the same device. The subscription has a
// TypeFilter for c8y_MyEvent, so the service does not get its own summary
// events back. Without the filter it would read each summary it wrote and
// write a summary of that, without end.
//
// The HTTP server listens on the port of the setting server.port (the
// environment variable SERVER_PORT, or application.properties), 80 by default.
package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	api_notification2 "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/microservice"
)

const (
	// readEventType is the type of the events the service reads.
	readEventType = "c8y_MyEvent"

	// summaryEventType is the type of the events the service writes. It must
	// not be matched by the TypeFilter of the subscription.
	summaryEventType = "c8y_MyEventSummary"

	// subscriptionName is the name of the Notification 2.0 subscription.
	subscriptionName = "CustomEvents"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	ms, err := microservice.New(microservice.Options{})
	if err != nil {
		log.Fatalf("Could not create the microservice: %v", err)
	}
	if err := ms.Bootstrap(ctx); err != nil {
		slog.Error("Failed to bootstrap microservice", "err", err)
		os.Exit(1)
	}
	logState := func(tenant string, state notification2.State, err error) {
		slog.Info("Notification connection", "tenant", tenant, "state", state.String(), "err", err)
	}
	if err := serve(ctx, ms, listenAddress(ms), logState); err != nil {
		slog.Error("HTTP server failed", "err", err)
		os.Exit(1)
	}
}

// listenAddress is the address of the HTTP server: the port of the setting
// server.port, which is 80 unless SERVER_PORT or application.properties set it.
func listenAddress(ms *microservice.Microservice) string {
	return ":" + ms.Config.GetString("server.port")
}

// notificationOptions are the options of the consumer of one tenant.
func notificationOptions(ms *microservice.Microservice, onState func(tenant string, state notification2.State, err error)) microservice.NotificationOptions {
	subscriber := os.Getenv("APPLICATION_NAME")
	if subscriber == "" {
		subscriber = "myevent-worker"
	}
	return microservice.NotificationOptions{
		ClientOptions: api_notification2.ClientOptions{
			Consumer: ms.Client.Notification2.NormalizedConsumer("c1"),
			Options: api_notification2.CreateTokenOptions{
				ExpiresIn:         24 * time.Hour,
				Subscriber:        ms.Client.Notification2.NormalizedConsumer(subscriber),
				DefaultSubscriber: subscriber,
				Subscription:      subscriptionName,
			},
		},
		// Create the subscription (as the tenant's service user) when it is
		// missing, and again when the platform rejects it. The TypeFilter
		// limits it to the type the service reads, so the summary events it
		// writes are not delivered back to it.
		Subscription: &api_notification2.CreateOptions{
			Context:      "tenant",
			Subscription: subscriptionName,
			SubscriptionFilter: api_notification2.SubscriptionFilter{
				APIs:       []string{"events"},
				TypeFilter: readEventType,
			},
		},
		OnStateChange: onState,
	}
}

// handleEvent writes a summary event for the event of a message.
func handleEvent(ctx context.Context, ms *microservice.Microservice, tenant string, msg microservice.NotificationMessage) error {
	slog.Info("Received message", "tenant", tenant, "action", msg.Action, "description", msg.Description)
	if msg.Action != "CREATE" {
		return nil
	}
	source := msg.Data.Get("source.id").String()
	if source == "" {
		return nil
	}
	result := ms.Client.Events.Create(ms.WithServiceUser(ctx, tenant), events.CreateOptions{
		Source: source,
		Type:   summaryEventType,
		Text:   "Summary of the event " + msg.Data.Get("id").String(),
		Time:   time.Now(),
	})
	return result.Err
}

// serve consumes the notifications of every subscribed tenant and answers the
// health endpoints on addr, until ctx ends. onState gets the state of the
// connection of each tenant.
func serve(ctx context.Context, ms *microservice.Microservice, addr string, onState func(tenant string, state notification2.State, err error)) error {
	options := notificationOptions(ms, onState)

	// One consumer per tenant, cancelled when the tenant unsubscribes.
	var mu sync.Mutex
	consumers := map[string]context.CancelFunc{}

	go func() {
		err := ms.WatchSubscriptions(ctx, microservice.WatchOptions{
			OnTenantAdded: func(_ context.Context, user model.ServiceUser) error {
				tenantCtx, cancel := context.WithCancel(ctx)
				mu.Lock()
				consumers[user.Tenant] = cancel
				mu.Unlock()
				go func() {
					_ = ms.SubscribeNotifications(tenantCtx, user.Tenant, options,
						func(ctx context.Context, msg microservice.NotificationMessage) error {
							return handleEvent(ctx, ms, user.Tenant, msg)
						})
				}()
				slog.Info("Started notifications", "tenant", user.Tenant)
				return nil
			},
			OnTenantRemoved: func(_ context.Context, tenant string) error {
				mu.Lock()
				if cancel, ok := consumers[tenant]; ok {
					cancel()
					delete(consumers, tenant)
				}
				mu.Unlock()
				slog.Info("Stopped notifications", "tenant", tenant)
				return nil
			},
		})
		if err != nil {
			slog.Error("Subscription watch stopped", "err", err)
		}
	}()

	mux := http.NewServeMux()
	ms.RegisterHealthEndpoints(mux)
	server := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
