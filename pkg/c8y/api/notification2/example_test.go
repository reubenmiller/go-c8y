package notification2_test

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
)

// A Notification 2.0 subscription says which changes of a device a consumer
// gets. A token lets a consumer connect to it. This example creates a
// subscription and a token, and deletes the subscription; SubscribeStream
// (not shown, it needs a websocket server) does both and connects.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	device := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "meter-01", Type: "example_Meter"})
	if device.Err != nil {
		log.Fatal(device.Err)
	}

	created := client.Notification2.Create(ctx, notification2.CreateOptions{
		Context:            "mo",
		Subscription:       "meter-alarms",
		Source:             map[string]any{"id": device.Data.ID()},
		SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarms"}},
	})
	if created.Err != nil {
		log.Fatal(created.Err)
	}
	fmt.Println("subscription:", created.Data.Subscription(), created.HTTPStatus)

	token := client.Notification2.CreateToken(ctx, notification2.CreateTokenOptions{
		Subscriber:   "meter-consumer",
		Subscription: "meter-alarms",
		ExpiresIn:    time.Hour,
	})
	fmt.Println("token:", token.Data.Token() != "", token.Err)

	for sub, err := range client.Notification2.ListAll(ctx, notification2.ListOptions{Context: "mo"}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("listed:", sub.Subscription())
	}

	deleted := client.Notification2.Delete(ctx, created.Data.ID(), notification2.DeleteOptions{})
	fmt.Println("deleted:", deleted.HTTPStatus, deleted.Err)
}
