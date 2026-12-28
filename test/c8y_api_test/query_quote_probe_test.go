package api_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
)

// Temporary: which text finds a name with a quote, a backslash or an asterisk.
func Test_QuoteProbe(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	base := "ci_quote_" + testingutils.RandomString(10)
	names := []string{base + "_it's", base + "_a\\b", base + "_a''b", base + "_\"d\"", base + "_x*y", base + "_xzy"}
	for _, n := range names {
		res := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": n, "ciQuote": map[string]any{}}})
		require.NoError(t, res.Err)
		id := res.Data.ID()
		t.Cleanup(func() { client.ManagedObjects.Delete(context.Background(), id, managedobjects.DeleteOptions{}) })
	}
	variants := map[string]func(string) string{
		"raw":            func(s string) string { return s },
		"doubled":        func(s string) string { return strings.ReplaceAll(s, "'", "''") },
		"backslash":      func(s string) string { return strings.ReplaceAll(s, "'", `\'`) },
		"all backslash":  func(s string) string { return strings.NewReplacer(`\`, `\\`, "'", `\'`, "*", `\*`).Replace(s) },
		"bs+doubled":     func(s string) string { return strings.NewReplacer(`\`, `\\`, "'", "''").Replace(s) },
		"wildcard for '": func(s string) string { return strings.ReplaceAll(s, "'", "*") },
	}
	var out strings.Builder
	for _, param := range []string{"query"} {
		for v, f := range variants {
			for _, n := range names {
				opt := managedobjects.ListOptions{Query: "$filter=(name eq '" + f(n) + "')"}
				res := client.ManagedObjects.List(ctx, opt)
				found := []string{}
				for item := range res.Data.Iter() {
					found = append(found, strings.TrimPrefix(item.Get("name").String(), base))
				}
				fmt.Fprintf(&out, "PROBE %-5s %-14s %-8s status=%d found=%q err=%v\n", param, v, strings.TrimPrefix(n, base), res.HTTPStatus, found, res.Err != nil)
			}
		}
	}
	t.Error("\n" + out.String())
}
