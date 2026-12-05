package api_test

import (
	"context"
	"log"
	"log/slog"

	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// Create a Cumulocity client from the C8Y_* environment variables and use it
// to query the platform.
func Example_newClient() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	alarmCollection := client.Alarms.List(context.Background(), alarms.ListOptions{
		Severity: types.NewAlarmSeverity(types.AlarmSeverityMajor),
		PaginationOptions: pagination.PaginationOptions{
			PageSize: 100,
		},
	})
	if alarmCollection.Err != nil {
		log.Fatal(alarmCollection.Err)
	}
	for alarm, err := range alarmCollection.Items() {
		if err != nil {
			log.Fatal(err)
		}
		slog.Info("alarm", "id", alarm.ID(), "text", alarm.Text())
	}
}
