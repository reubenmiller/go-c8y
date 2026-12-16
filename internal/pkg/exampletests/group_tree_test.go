package exampletests

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// goBlocks returns the code of the ```go fences of a Markdown file which start
// with a package clause (programs).
func goBlocks(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	var blocks []string
	var cur []string
	in := false
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case !in && strings.TrimSpace(line) == "```go":
			in, cur = true, nil
		case in && strings.TrimSpace(line) == "```":
			in = false
			if code := strings.Join(cur, "\n") + "\n"; strings.HasPrefix(code, "package main") {
				blocks = append(blocks, code)
			}
		case in:
			cur = append(cur, line)
		}
	}
	return blocks
}

// The recipe of docs/GROUP_TREES.md runs against the fake server: a group, a
// subgroup made by DeviceGroups.Create with the type c8y_DeviceSubgroup, a
// subgroup without the c8y_IsDeviceGroup fragment (the platform does not add
// it), devices on three levels, and a cycle from the subgroup back to the
// group. It returns every device once and stops.
func TestGroupTreeRecipe(t *testing.T) {
	skipShort(t)
	fs, client := newServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	group := client.DeviceGroups.Create(ctx, devicegroups.CreateOptions{Name: "root"})
	sub := client.DeviceGroups.Create(ctx, devicegroups.CreateOptions{Name: "sub", Type: devicegroups.TypeDeviceSubGroup})
	require.NoError(t, group.Err)
	require.NoError(t, sub.Err)
	bare := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "bare", Type: devicegroups.TypeDeviceSubGroup})
	require.NoError(t, bare.Err)
	assert.False(t, bare.Data.Exists(devicegroups.FragmentIsDeviceGroup), "a subgroup made by hand has no fragment")

	deviceIn := func(name, parent string) {
		d := client.Devices.Create(ctx, devices.CreateOptions{Name: name})
		require.NoError(t, d.Err)
		assign := client.ManagedObjects.ChildAssets.Assign(ctx, parent, childassets.AssignOptions{ChildID: d.Data.ID()})
		require.NoError(t, assign.Err)
	}
	assign := func(parent, child string) {
		require.NoError(t, client.ManagedObjects.ChildAssets.Assign(ctx, parent, childassets.AssignOptions{ChildID: child}).Err)
	}
	deviceIn("device-a", group.Data.ID())
	deviceIn("device-b", sub.Data.ID())
	deviceIn("device-c", bare.Data.ID())
	assign(group.Data.ID(), sub.Data.ID())
	assign(sub.Data.ID(), bare.Data.ID())
	assign(sub.Data.ID(), group.Data.ID()) // the cycle

	blocks := goBlocks(t, filepath.Join(repoRoot(t), "docs", "GROUP_TREES.md"))
	require.Len(t, blocks, 1, "the page has one program")
	// the program is built inside the module, so it resolves the local packages
	dir, err := os.MkdirTemp(filepath.Join(repoRoot(t), "internal"), "grouptree-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(blocks[0]), 0o600))
	bin := filepath.Join(t.TempDir(), "grouptree")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = dir
	build.Env = append(withoutEnv(os.Environ(), "GOFLAGS", "GOWORK"), "GOWORK=off")
	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))

	run := exec.Command(bin, group.Data.ID())
	run.Env = clientEnv(fs.URL())
	out, err = run.CombinedOutput()
	require.NoError(t, err, string(out))

	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		_, name, _ := strings.Cut(line, " ")
		names = append(names, name)
	}
	sort.Strings(names)
	assert.Equal(t, []string{"device-a", "device-b", "device-c"}, names, "every device once:\n%s", out)
}
