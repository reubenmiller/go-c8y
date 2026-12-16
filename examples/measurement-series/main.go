package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

func main() {
	if err := run(context.Background(), flag.CommandLine, os.Args[1:], os.Stdout); err != nil {
		slog.Error("The series example failed", "err", err)
		os.Exit(1)
	}
}

// run reads the flags in args, requests the series and writes the rows to out.
func run(ctx context.Context, fs *flag.FlagSet, args []string, out io.Writer) error {
	outputFormat := fs.String("output", "csv", "Output format: csv or json")
	debug := fs.Bool("debug", false, "Enable debug logging")

	source := fs.String("source", "ext:c8y_Serial:rmi_demo_param", "Source device: direct ID, name:<name>, ext:<type>:<id>, or query:<query>")
	dateFrom := fs.String("date-from", "", "Start of time range (RFC3339, e.g. 2026-03-01T00:00:00Z). Defaults to 20 days ago")
	dateTo := fs.String("date-to", "", "End of time range (RFC3339). Defaults to now")
	interval := fs.String("interval", "1h", "Aggregation interval: a number from 1 to 999 and a unit (s, m, h, d, w, M, q, y), for example 60s, 5m, 1h or 7d. MINUTELY is refused with 422")
	aggFunctions := fs.String("agg", "avg,min,max", "Comma-separated aggregation functions (avg,min,max,count,sum,stdDevPop,stdDevSamp)")
	series := fs.String("series", "cgroup-mosquitto.memory,cgroup-mosquitto.percent-cpu", "Comma-separated series to filter (e.g. c8y_Temperature.T)")
	revert := fs.Bool("revert", false, "Return results in reverse chronological order")

	if err := fs.Parse(args); err != nil {
		return err
	}

	// Create the client from the following environment variables
	// C8Y_HOST, C8Y_TENANT, C8Y_USER, C8Y_PASSWORD
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		return fmt.Errorf("could not create the client: %w", err)
	}
	defer client.Close()

	if *debug {
		client.SetDebugWithAuth(true)
	}

	from := time.Now().Add(-20 * 24 * time.Hour)
	if *dateFrom != "" {
		var err error
		from, err = time.Parse(time.RFC3339, *dateFrom)
		if err != nil {
			return fmt.Errorf("invalid --date-from value: %w", err)
		}
	}

	to := time.Now()
	if *dateTo != "" {
		var err error
		to, err = time.Parse(time.RFC3339, *dateTo)
		if err != nil {
			return fmt.Errorf("invalid --date-to value: %w", err)
		}
	}

	opts := measurements.ListSeriesOptions{
		DateFrom:            from,
		DateTo:              to,
		AggregationInterval: *interval,
		Revert:              *revert,
		Source:              *source,
	}
	for _, fn := range strings.Split(*aggFunctions, ",") {
		opts.AggregationFunction = append(opts.AggregationFunction, types.MeasurementAggregationFunction(fn))
	}
	if *series != "" {
		opts.Series = strings.Split(*series, ",")
	}

	seriesResult := client.Measurements.ListSeries(ctx, opts)

	// Always check for errors
	if seriesResult.Err != nil {
		return fmt.Errorf("could not get measurement series: %w", seriesResult.Err)
	}

	slog.Info("Response", "status", seriesResult.HTTPStatus, "duration", seriesResult.Duration)

	switch *outputFormat {
	case "json":
		// JSON Lines output - one JSON object per timestamp
		enc := json.NewEncoder(out)
		for _, obj := range seriesResult.Data.ToJSONRows() {
			enc.Encode(obj)
		}
	default:
		// CSV output - each stat column is "<type>.<name>.<stat>"
		columns, flatRows := seriesResult.Data.ToFlatRows()
		fmt.Fprintln(out, "time,source.id,source.name,"+strings.Join(columns, ","))
		for _, row := range flatRows {
			vals := make([]string, len(row.Values))
			for i, v := range row.Values {
				if v != nil {
					vals[i] = strconv.FormatFloat(*v, 'f', -1, 64)
				}
			}
			fmt.Fprintf(out, "%s,%s,%s,%s\n", row.Time.Format(time.RFC3339), row.DeviceID, row.DeviceName, strings.Join(vals, ","))
		}
	}
	return nil
}
