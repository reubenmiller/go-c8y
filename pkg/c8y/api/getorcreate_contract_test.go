package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartgroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// getOrCreateOutcome is what the godoc of the GetOrCreate methods promises: the
// status, whether it was a dry run, the id and Meta["found"].
type getOrCreateOutcome struct {
	err    error
	status op.Status
	dryRun bool
	id     string
	found  any
}

func outcome[T interface{ ID() string }](r op.Result[T]) getOrCreateOutcome {
	return getOrCreateOutcome{err: r.Err, status: r.Status, dryRun: r.DryRun, id: r.Data.ID(), found: r.Meta["found"]}
}

// The methods which set Meta["found"] return op.StatusCreated and found=false
// when they create, op.StatusOK and found=true (a bool) when they find, and, in
// a dry run, a value with ID() == core.DryRunID, as their godoc says.
func TestGetOrCreateContract(t *testing.T) {
	client, stop := examplesetup.New()
	defer stop()

	calls := map[string]func(ctx context.Context) getOrCreateOutcome{
		"managedobjects": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.ManagedObjects.GetOrCreate(ctx, "name:mo1", managedobjects.CreateOptions{Name: "mo1"}))
		},
		"devices": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.Devices.GetOrCreate(ctx, "name:dev1", devices.CreateOptions{Name: "dev1"}))
		},
		"agents": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.Agents.GetOrCreate(ctx, "name:ag1", agents.CreateOptions{Name: "ag1"}))
		},
		"devicegroups": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.DeviceGroups.GetOrCreate(ctx, "name:g1", devicegroups.CreateOptions{Name: "g1"}))
		},
		"deviceprofiles": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.DeviceProfiles.GetOrCreate(ctx, "name:p1", deviceprofiles.CreateOptions{Name: "p1"}))
		},
		"smartgroups": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.SmartGroups.GetOrCreate(ctx, "name:s1", smartgroups.CreateOptions{Name: "s1"}))
		},
		"configuration": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.Repository.Configuration.GetOrCreate(ctx, configuration.ByName("c1", "t"),
				configuration.CreateOptions{Name: "c1", ConfigurationType: "t"}))
		},
		"firmwareitems": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.Repository.Firmware.Items.GetOrCreate(ctx, firmwareitems.ByName("fitem1"), firmwareitems.CreateOptions{Name: "fitem1"}))
		},
		"firmwareversions": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.Repository.Firmware.Versions.GetOrCreate(ctx, firmwareversions.ByVersionAndName("1.0", "fver1"),
				firmwareversions.CreateVersionOptions{FirmwareName: "fver1", Version: "1.0", URL: "http://example.test/f"}))
		},
		"softwareitems": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByName("switem1", "apt"),
				softwareitems.CreateOptions{Body: map[string]any{"type": "c8y_Software", "name": "switem1", "softwareType": "apt"}}))
		},
		"softwareversions": func(ctx context.Context) getOrCreateOutcome {
			return outcome(client.Repository.Software.Versions.GetOrCreate(ctx, softwareversions.ByVersionAndName("1.0", "swver1"),
				softwareversions.CreateVersionOptions{SoftwareName: "swver1", SoftwareType: "apt", Version: "1.0", URL: "http://example.test/s"}))
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			dry := call(api.WithDryRun(context.Background(), true))
			require.NoError(t, dry.err)
			assert.True(t, dry.dryRun)
			assert.Equal(t, core.DryRunID, dry.id, "a dry-run create has the id core.DryRunID")
			assert.Equal(t, false, dry.found)

			created := call(context.Background())
			require.NoError(t, created.err)
			assert.Equal(t, op.StatusCreated, created.status)
			assert.Equal(t, false, created.found, "Meta[found] is a bool")

			found := call(context.Background())
			require.NoError(t, found.err)
			assert.Equal(t, op.StatusOK, found.status)
			assert.Equal(t, true, found.found, "Meta[found] is a bool")
			assert.Equal(t, created.id, found.id)
		})
	}
}
