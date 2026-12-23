package mqtt

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/reubenmiller/example/pkg/cli"
)

/*
Subscribe command
*/
type SubscribeCmd struct {
	Topic    string        `name:"topic" short:"t" required:"" help:"MQTT Topic" type:"string"`
	Duration time.Duration `name:"duration" short:"W" help:"Time to subscribe to a topic to"`
}

func (r *SubscribeCmd) Run(c *cli.Context) error {
	ctx := context.Background()
	if r.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.Duration)
		defer cancel()
	}
	conn, err := connect(ctx, c)
	if err != nil {
		return fmt.Errorf("failed to connect to the broker. %w", err)
	}
	defer conn.Close()

	// The stream reconnects by itself and ends with the context
	messages := conn.Subscribe(ctx, r.Topic)
	if err := messages.Err(); err != nil {
		return fmt.Errorf("failed to subscribe. %w", err)
	}
	slog.Info("💪 Subscribed to topics.", "topic", r.Topic)
	for message, err := range messages.Items() {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil
		}
		if err != nil {
			return err
		}
		line := strings.Repeat("-", 50)
		fmt.Printf("%s\ntopic: %s (q%d)\n%s\n%s\n", line, message.Topic, message.QoS, message.Payload, line)
	}
	return nil
}
