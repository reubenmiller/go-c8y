# Device group trees

A device group can hold devices and other groups, to any depth. This page shows how to tell them apart and how to read the devices below a group.

## Group, subgroup and device

| Object | How to recognize it |
|---|---|
| Device group | The fragment `c8y_IsDeviceGroup`. `DeviceGroups.Create` adds it, and the type `c8y_DeviceGroup`. |
| Subgroup | The type `c8y_DeviceSubgroup` (`devicegroups.TypeDeviceSubGroup`) and, when the UI made it, the fragment `c8y_IsDeviceGroup`. |
| Device | The fragment `c8y_IsDevice`. |

The platform does not add `c8y_IsDeviceGroup` to an object of the type `c8y_DeviceSubgroup`. A subgroup which a program created with its own body can lack the fragment, so test the fragment or the type. A list scoped to the fragment, such as `DeviceGroups.List`, does not return a subgroup without it. (Source: the live probe of go-c8y PR 324.)

The query `bygroupid(<id>)` lists the direct children of a group: its child assets, child additions and child devices, and not the children of those. It returns whole managed objects in one request, so no second request per child is needed. To read a tree, list one level at a time. A tree can hold a cycle (a group assigned below one of its own descendants), so keep the ids you have seen.

## Recipe: the devices below a group

The program reads the connection from the environment (see the README) and takes the id of the group. It prints the id and the name of each device once.

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
)

// isGroup is true for a device group and for a subgroup which lacks the fragment.
func isGroup(mo jsonmodels.ManagedObject) bool {
	return mo.Exists(devicegroups.FragmentIsDeviceGroup) || mo.Type() == devicegroups.TypeDeviceSubGroup
}

// devicesBelow walks the tree of the group rootID level by level and returns
// every device once.
func devicesBelow(ctx context.Context, client *api.Client, rootID string) ([]jsonmodels.ManagedObject, error) {
	seen := map[string]bool{rootID: true} // also stops a cycle
	var devices []jsonmodels.ManagedObject
	level := []string{rootID}
	for len(level) > 0 {
		var next []string
		for _, groupID := range level {
			children := client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: "bygroupid(" + groupID + ")"})
			for mo, err := range children.Items() {
				if err != nil {
					return nil, err
				}
				if seen[mo.ID()] {
					continue
				}
				seen[mo.ID()] = true
				switch {
				case isGroup(mo):
					next = append(next, mo.ID())
				case mo.Exists("c8y_IsDevice"):
					devices = append(devices, mo)
				}
			}
		}
		level = next
	}
	return devices, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: grouptree <group id>")
		os.Exit(2)
	}
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not create the client:", err)
		os.Exit(1)
	}
	defer client.Close()

	devices, err := devicesBelow(context.Background(), client, os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not read the tree:", err)
		os.Exit(1)
	}
	for _, d := range devices {
		fmt.Println(d.ID(), d.Name())
	}
}
```

To keep only the devices of the first level, run one `bygroupid` list with `has(c8y_IsDevice)` added to the query. For a very large tree, process each level as a stream (`pipeline.ForEach`) instead of collecting the devices.

## Alarms and operations of a group tree

Both lists filter by one source, so the exact form is to find the devices of the tree (the recipe above) and list per device.

- Alarms have the filter `Source`. `alarms.ListOptions` also has `WithSourceAssets` and `WithSourceDevices`: with a group as `Source`, the OpenAPI spec says that with them "alarms for related source assets will also be included", and the same for devices. How deep the platform follows the tree was not checked live, so the recipe below is the exact form.
- Operations have no group filter on the platform. Its only source filters are `deviceId` and `agentId` (`operations.ListOptions.DeviceID` and `AgentID`), so list per device.
- A `Source` or `DeviceID` which does not exist gives an empty list, not an error.

The program reads the connection from the environment (see the README) and takes the id of the group. It prints the type of each alarm and the description of each operation of every device below the group. It has the `isGroup` function of the first recipe, and `deviceIDsBelow` is its `devicesBelow` walk shortened to the device ids.

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
)

// deviceIDsBelow walks the tree of the group rootID level by level and returns
// the id of every device once (the same walk as devicesBelow above).
func deviceIDsBelow(ctx context.Context, client *api.Client, rootID string) ([]string, error) {
	seen := map[string]bool{rootID: true}
	var ids []string
	level := []string{rootID}
	for len(level) > 0 {
		var next []string
		for _, groupID := range level {
			children := client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: "bygroupid(" + groupID + ")"})
			for mo, err := range children.Items() {
				if err != nil {
					return nil, err
				}
				if seen[mo.ID()] {
					continue
				}
				seen[mo.ID()] = true
				switch {
				case isGroup(mo):
					next = append(next, mo.ID())
				case mo.Exists("c8y_IsDevice"):
					ids = append(ids, mo.ID())
				}
			}
		}
		level = next
	}
	return ids, nil
}

// isGroup is true for a device group and for a subgroup which lacks the fragment.
func isGroup(mo jsonmodels.ManagedObject) bool {
	return mo.Exists(devicegroups.FragmentIsDeviceGroup) || mo.Type() == devicegroups.TypeDeviceSubGroup
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: grouptree-alarms <group id>")
		os.Exit(2)
	}
	ctx := context.Background()
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not create the client:", err)
		os.Exit(1)
	}
	defer client.Close()

	ids, err := deviceIDsBelow(ctx, client, os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not read the tree:", err)
		os.Exit(1)
	}
	for _, id := range ids {
		for alarm, err := range client.Alarms.ListAll(ctx, alarms.ListOptions{Source: id}).Items() {
			if err != nil {
				fmt.Fprintln(os.Stderr, "could not list the alarms:", err)
				os.Exit(1)
			}
			fmt.Println("alarm", alarm.Type(), id)
		}
		for operation, err := range client.Operations.ListAll(ctx, operations.ListOptions{DeviceID: id}).Items() {
			if err != nil {
				fmt.Fprintln(os.Stderr, "could not list the operations:", err)
				os.Exit(1)
			}
			fmt.Println("operation", operation.Description(), id)
		}
	}
}
```

The alarms and operations of the group and of its subgroups themselves are not in the output: add their ids to the list of sources to include them.
