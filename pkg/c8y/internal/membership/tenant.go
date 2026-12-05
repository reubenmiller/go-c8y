package membership

import (
	"context"

	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
)

func withTenant(ctx context.Context, tenant string) context.Context {
	return ctxhelpers.WithTenant(ctx, tenant)
}

func tenantOfContext(ctx context.Context) (string, bool) {
	tenant, ok := ctxhelpers.TenantFromContext(ctx)
	return tenant, ok && tenant != ""
}
