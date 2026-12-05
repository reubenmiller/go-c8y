// Command create-measurement sends one temperature measurement for a device.
//
// Usage:
//
//	go run . -device name:my-device -value 21.5
//	go run . -device 12345 -value 21.5 -dry-run
//
// The client reads C8Y_HOST, C8Y_TENANT, C8Y_USER and C8Y_PASSWORD (or
// C8Y_TOKEN) from the environment. -device is a device id, or a reference which
// the SDK resolves first: name:<name>, ext:<type>:<id> or query:<query>.
// With -dry-run nothing is sent: the request which would be sent is printed.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
)

func main() {
	device := flag.String("device", "", "device id or reference (name:<name>, ext:<type>:<id>)")
	value := flag.Float64("value", 21.5, "temperature in degrees Celsius")
	dryRun := flag.Bool("dry-run", false, "print the request instead of sending it")
	flag.Parse()
	if *device == "" {
		flag.Usage()
		os.Exit(2)
	}

	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatalf("could not create the client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if *dryRun {
		ctx = api.WithDryRun(ctx, true)
		ctx = api.WithDryRunHandler(ctx, func(req *http.Request) {
			fmt.Println(req.Method, req.URL)
		})
	}

	// The fragment c8y_Temperature.T is the one which the Cumulocity UI draws
	// as a temperature series.
	result := client.Measurements.Create(ctx, measurements.CreateOptions{
		Source: *device,
		Type:   "c8y_TemperatureMeasurement",
		Time:   time.Now(),
		Fragments: []model.Fragment{
			model.Frag("c8y_Temperature", map[string]any{
				"T": map[string]any{"value": *value, "unit": "C"},
			}),
		},
	})
	if result.Err != nil {
		log.Fatalf("could not create the measurement: %v", result.Err)
	}
	if result.DryRun {
		return
	}

	m := result.Data
	fmt.Println("created measurement", m.ID(), "of type", m.Type(), "at", m.Time().Format(time.RFC3339))
	fmt.Println("value:", m.Get("c8y_Temperature.T.value").Float())
}
