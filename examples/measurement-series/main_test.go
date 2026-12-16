package main

import (
	"bytes"
	"context"
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// With -source set to a device which has values of the default series in the
// last 20 days, and the other flags at their defaults, the example prints a
// header and at least one row of values. The default source
// (ext:c8y_Serial:rmi_demo_param) is not in the seed data of the fake server.
func TestRunPrintsRowsOfTheDefaultSeries(t *testing.T) {
	examplesetup.Env(t)
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()

	device := client.Devices.Create(ctx, devices.CreateOptions{Name: "series-device"})
	require.NoError(t, device.Err)
	for i := range 3 {
		created := client.Measurements.Create(ctx, measurements.CreateOptions{
			Source: device.Data.ID(),
			Type:   "cgroup",
			Time:   time.Now().Add(-time.Duration(i+1) * 2 * time.Hour),
			Values: []model.MeasurementFragment{
				model.MeasurementValue("cgroup-mosquitto", "memory", float64(100+i), "B"),
				model.MeasurementValue("cgroup-mosquitto", "percent-cpu", float64(1+i), "%"),
			},
		})
		require.NoError(t, created.Err)
	}

	var out bytes.Buffer
	err = run(ctx, flag.NewFlagSet("measurement-series", flag.ContinueOnError), []string{"-source", device.Data.ID()}, &out)
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.GreaterOrEqual(t, len(lines), 2, "a header and at least one row:\n%s", out.String())
	assert.True(t, strings.HasPrefix(lines[0], "time,source.id,source.name,"), lines[0])
	assert.Contains(t, lines[0], "cgroup-mosquitto.memory")
	assert.Contains(t, lines[1], device.Data.ID())
}

// The flag help names the units, and the default interval is one the platform
// accepts.
func TestIntervalFlagHelpNamesTheUnits(t *testing.T) {
	fs := flag.NewFlagSet("measurement-series", flag.ContinueOnError)
	fs.SetOutput(&bytes.Buffer{})
	_ = run(context.Background(), fs, []string{"-h"}, &bytes.Buffer{})
	interval := fs.Lookup("interval")
	require.NotNil(t, interval)
	assert.Equal(t, "1h", interval.DefValue)
	assert.Contains(t, interval.Usage, "(s, m, h, d, w, M, q, y)")
	assert.Contains(t, interval.Usage, "MINUTELY is refused")
}
