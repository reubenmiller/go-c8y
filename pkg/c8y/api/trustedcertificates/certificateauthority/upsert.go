package certificateauthority

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Tenant is the tenant of the certificate authority. Defaults to the tenant
	// of the client. A new one can only be created for the tenant of the client.
	Tenant string `url:"-"`

	// Status (ENABLED or DISABLED) is the wanted status. Empty keeps the status.
	Status types.TrustedCertificateStatus `url:"-"`

	// AutoRegistrationEnabled is the wanted setting. nil keeps it.
	AutoRegistrationEnabled *bool `url:"-"`

	// KeepExisting returns a certificate authority which exists as it is, and
	// only creates a missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the settings of the certificate authority of the tenant, and
// creates it when there is none. A tenant has at most one. Only the settings
// which are set are compared and sent. A new one gets them as
// [Service.Create] applies them.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (it has the settings already, or KeepExisting is set), and
// Meta["found"] is a bool (false when it was created).
//
// The lookup is sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks it up once more.
func (s *Service) Upsert(ctx context.Context, opt UpsertOptions) op.Result[jsonmodels.TrustedCertificate] {
	status := types.TrustedCertificateStatus(strings.ToUpper(string(opt.Status)))
	wanted := map[string]any{}
	if status != "" {
		wanted["status"] = string(status)
	}
	if opt.AutoRegistrationEnabled != nil {
		wanted["autoRegistrationEnabled"] = *opt.AutoRegistrationEnabled
	}
	key := opt.Tenant
	if key == "" {
		key = "of the current tenant"
	}
	return upsert.Keyed[jsonmodels.TrustedCertificate]{
		Resource:     "certificate authority",
		Key:          key,
		KeepExisting: opt.KeepExisting,
		Wanted:       wanted,
		Normalize: func(current map[string]any) map[string]any {
			if _, ok := current["autoRegistrationEnabled"]; !ok {
				current["autoRegistrationEnabled"] = false
			}
			return current
		},
		Find: func(ctx context.Context) (op.Result[jsonmodels.TrustedCertificate], bool) {
			return s.find(ctx, opt.Tenant)
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.TrustedCertificate] {
			if err := s.checkCreateTenant(ctx, opt.Tenant); err != nil {
				return op.Failed[jsonmodels.TrustedCertificate](err, false)
			}
			return s.Create(ctx, CreateOptions{Tenant: opt.Tenant, Status: status, AutoRegistrationEnabled: opt.AutoRegistrationEnabled})
		},
		Update: func(ctx context.Context, current jsonmodels.TrustedCertificate, body any) op.Result[jsonmodels.TrustedCertificate] {
			return httpcore.Execute(ctx, s.updateB(opt.Tenant, current.Fingerprint(), body), jsonmodels.NewTrustedCertificate)
		},
	}.Run(ctx)
}

// find is the lookup of Upsert. Unlike Get, a 404 of the request is an error:
// only a list without a certificate authority means that there is none.
func (s *Service) find(ctx context.Context, tenant string) (op.Result[jsonmodels.TrustedCertificate], bool) {
	list := httpcore.ExecuteCollection(ctx, s.getB(GetOptions{Tenant: tenant}), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewTrustedCertificate)
	fail := func(err error) (op.Result[jsonmodels.TrustedCertificate], bool) {
		failed := op.FailedWithStatus[jsonmodels.TrustedCertificate](core.WrapLookup("certificate authority", tenant, err), list.HTTPStatus, list.Retryable)
		copyCallInfo(&failed, list)
		return failed, false
	}
	if list.Err != nil {
		return fail(list.Err)
	}
	var found []jsonmodels.TrustedCertificate
	for doc := range list.Data.Iter() {
		cert := jsonmodels.NewTrustedCertificate(doc.Bytes())
		if !cert.TenantCertificateAuthority() && !ctxhelpers.IsMockResponses(ctx) {
			continue
		}
		if cert.Fingerprint() == "" && !ctxhelpers.IsMockResponses(ctx) {
			return fail(errors.New("the lookup returned a certificate without a fingerprint"))
		}
		found = append(found, cert)
	}
	if len(found) == 0 {
		return op.Result[jsonmodels.TrustedCertificate]{}, false
	}
	if len(found) > 1 && !ctxhelpers.IsMockResponses(ctx) {
		ids := []string{}
		for _, cert := range found {
			ids = append(ids, cert.Fingerprint())
		}
		return fail(core.NewAmbiguousError("certificate authority", tenant, ids,
			"the tenant has more than one certificate authority: %s", strings.Join(ids, ", ")))
	}
	result := op.OK(found[0])
	result.HTTPStatus = list.HTTPStatus
	copyCallInfo(&result, list)
	return result, true
}

// checkCreateTenant returns an error when a new certificate authority would not
// belong to the wanted tenant: the create request has no tenant, so it is the
// one of the credentials.
func (s *Service) checkCreateTenant(ctx context.Context, tenant string) error {
	if override, ok := ctxhelpers.TenantFromContext(ctx); ok && override != "" {
		tenant = override
	}
	if tenant == "" {
		return nil
	}
	own := ""
	if s.svc.Tenant != nil {
		var err error
		if own, err = s.svc.Tenant(ctxhelpers.WithTenant(ctx, "")); err != nil {
			return err
		}
	}
	if own == "" && (ctxhelpers.IsDryRun(ctx) || ctxhelpers.IsMockResponses(ctx)) {
		return nil
	}
	if own != tenant {
		return fmt.Errorf("a certificate authority can only be created for the tenant of the client (%q), not for %q", own, tenant)
	}
	return nil
}
