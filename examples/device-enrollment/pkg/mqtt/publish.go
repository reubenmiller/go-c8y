package mqtt

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/reubenmiller/example/pkg/cli"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/mqtt"
)

type PublishCmd struct {
	Topic   string `name:"topic" short:"t" required:"" help:"MQTT Topic" type:"string"`
	Payload string `name:"payload" short:"m" required:"" help:"MQTT Payload to publish to the topic" type:"string"`
}

func (r *PublishCmd) Run(c *cli.Context) error {
	ctx := context.Background()
	conn, err := connect(ctx, c)
	if err != nil {
		return fmt.Errorf("failed to connect to the broker. %w", err)
	}
	defer conn.Close()

	if err := conn.Publish(ctx, mqtt.Message{Topic: r.Topic, Payload: []byte(r.Payload)}); err != nil {
		return fmt.Errorf("failed to publish. %w", err)
	}
	slog.Info("Published message.", "topic", r.Topic)
	return nil
}
