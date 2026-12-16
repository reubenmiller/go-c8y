package dtm

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

// FragmentExternalID is the asset fragment holding the DTM external id.
const FragmentExternalID = "c8y_ExternalId"

// HeaderUpsertMode makes POST /assets update an asset with the same
// c8y_ExternalId instead of failing with 409.
const HeaderUpsertMode = "X-Upsert-Mode"

// WriteOptions are the query options shared by asset writes.
type WriteOptions struct {
	// FetchTypeFromSource fetches the measurement type of linked series
	// sources from their recorded measurements. The tenant option
	// assets.linkedSeries.source.measurementType.mode can override it.
	FetchTypeFromSource bool `url:"fetchTypeFromSource,omitempty"`
}

// CreateOptions are the options to create an asset. GetOrCreate and Upsert of
// the assets and of the sub-assets, and Create of the sub-assets, take them
// too.
type CreateOptions struct {
	// Body is the asset (a map, a struct or a json.RawMessage). For GetOrCreate
	// and Upsert it is the asset without the external id, which is the
	// parameter of the call.
	Body any

	// Annotations are merged into the body when the asset is written. For
	// Upsert they are written on create and on every real update, but not
	// compared, so they never cause an update on their own.
	Annotations []model.Fragment

	// SkipCompare sends the server-side upsert directly, without reading the
	// asset first. It is one request instead of two, but always writes and
	// never returns StatusSkipped. Used by Upsert only.
	SkipCompare bool

	WriteOptions
}

// Create creates an asset (POST /assets). If the body has a c8y_ExternalId
// that is already used, the server returns 409; use GetOrCreate or Upsert to
// handle that case. The body of the request is opt.Body, with opt.Annotations
// merged into it.
func (s *AssetService) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.DigitalTwinAsset] {
	body := opt.Body
	if len(opt.Annotations) > 0 {
		m, err := toMap(opt.Body, opt.Annotations...)
		if err != nil {
			return op.Failed[jsonmodels.DigitalTwinAsset](err, false)
		}
		body = m
	}
	return httpcore.Execute(ctx, s.createB(body, opt.WriteOptions, false), jsonmodels.NewDigitalTwinAsset)
}

func (s *AssetService) createB(body any, opt WriteOptions, upsert bool) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiAssets)
	if upsert {
		req.SetHeader(HeaderUpsertMode, "true")
	}
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update an asset.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any

	WriteOptions
}

// Update updates an asset (PUT /assets/{id}). The body of the request is
// opt.Body.
func (s *AssetService) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.DigitalTwinAsset] {
	meta := map[string]any{}
	id, err := s.ResolveID(ctx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.DigitalTwinAsset](err)
	}
	return httpcore.Execute(ctx, s.updateB(id, opt.Body, opt.WriteOptions), jsonmodels.NewDigitalTwinAsset, meta)
}

func (s *AssetService) updateB(id string, body any, opt WriteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramAssetID, id).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiAsset)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Cascade selects what Delete removes besides the asset. Combine values with
// |. The zero value removes only the asset; sub-assets and devices are
// unassigned.
type Cascade int

const (
	// CascadeSubAssets also deletes the sub-asset hierarchy.
	CascadeSubAssets Cascade = 1 << iota
	// CascadeDevices also deletes devices whose parents are all being
	// deleted.
	CascadeDevices
)

// DeleteOptions controls an asset delete.
type DeleteOptions struct {
	// Cascade selects what else is deleted. There is no default, so devices
	// are never deleted by accident. The API keeps sub-assets and devices
	// that also belong to a parent outside the deleted hierarchy.
	Cascade Cascade
}

type deleteQuery struct {
	DeleteSubAssets bool `url:"deleteSubAssets,omitempty"`
	DeleteDevices   bool `url:"deleteDevices,omitempty"`
}

// Delete deletes an asset. An asset that does not exist (including a name:
// or query: reference that matches nothing) is a not-found error; use
// result.IgnoreNotFound() to make Delete safe to call in defer.
func (s *AssetService) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	meta := map[string]any{"cascade": opt.Cascade}
	id, err := s.ResolveID(ctx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id, opt), meta)
}

func (s *AssetService) deleteB(id string, opt DeleteOptions) *httpcore.TryRequest {
	q := deleteQuery{
		DeleteSubAssets: opt.Cascade&CascadeSubAssets != 0,
		DeleteDevices:   opt.Cascade&CascadeDevices != 0,
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramAssetID, id).
		SetQueryParamsFromValues(httpcore.QueryParameters(q)).
		SetURL(apiAsset)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// assetBody returns the request body with c8y_ExternalId set to externalID and,
// when withAnnotations is true, the annotations merged in.
func (o CreateOptions) assetBody(externalID string, withAnnotations bool) (map[string]any, error) {
	if strings.TrimSpace(externalID) == "" {
		return nil, core.EmptyReference("external id")
	}
	var annotations []model.Fragment
	if withAnnotations {
		annotations = o.Annotations
	}
	m, err := toMap(o.Body, annotations...)
	if err != nil {
		return nil, err
	}
	if v, ok := m[FragmentExternalID]; ok && v != externalID {
		return nil, fmt.Errorf("body %s %v does not match the external id %q", FragmentExternalID, v, externalID)
	}
	m[FragmentExternalID] = externalID
	return m, nil
}

// GetOrCreate returns the asset with the external id externalID, creating it
// from opt.Body when it does not exist. It never updates an existing asset.
//
// Status: op.StatusCreated (new) or op.StatusOK (existed, no write). The
// result does not set Meta["found"]; Meta["existing"] is true when the asset
// existed.
//
// opt.Annotations are merged into the body when the asset is created.
//
// In a dry run the lookup is sent for real. When the asset is not found, the
// create is not sent and its result has ID() == core.DryRunID, so test
// Result.DryRun before you use the id.
func (s *AssetService) GetOrCreate(ctx context.Context, externalID string, opt CreateOptions) op.Result[jsonmodels.DigitalTwinAsset] {
	return deferrable(ctx, "getOrCreate", func(ctx context.Context) op.Result[jsonmodels.DigitalTwinAsset] {
		body, err := opt.assetBody(externalID, true)
		if err != nil {
			return op.Failed[jsonmodels.DigitalTwinAsset](err, false)
		}
		res := s.Create(ctx, CreateOptions{Body: body, WriteOptions: opt.WriteOptions})
		if !core.ErrHasStatus(res.Err, http.StatusConflict) {
			return res
		}
		// The external id is taken: return the existing asset.
		existing := s.GetByExternalID(ctx, externalID, GetByExternalIDOptions{})
		if existing.Err != nil {
			return existing
		}
		return op.WithMeta(existing, "existing", true)
	})
}

// Upsert creates the asset with the external id externalID or updates it to
// match opt.Body, using the server-side upsert (POST /assets with
// X-Upsert-Mode).
//
// The server upsert always writes, even when nothing changed. Unless
// opt.SkipCompare is set, Upsert therefore reads the asset first and returns
// StatusSkipped, with no write, when every field in the body already has the
// same value (a subset match: fields the body does not mention are ignored).
//
// Status: StatusCreated, StatusUpdated or StatusSkipped.
//
// opt.Annotations (for example a sync timestamp) are written on create and on
// every real update, but are not compared, so they never cause an update on
// their own.
func (s *AssetService) Upsert(ctx context.Context, externalID string, opt CreateOptions) op.Result[jsonmodels.DigitalTwinAsset] {
	return deferrable(ctx, "upsert", func(ctx context.Context) op.Result[jsonmodels.DigitalTwinAsset] {
		desired, err := opt.assetBody(externalID, false)
		if err != nil {
			return op.Failed[jsonmodels.DigitalTwinAsset](err, false)
		}
		body, err := opt.assetBody(externalID, true)
		if err != nil {
			return op.Failed[jsonmodels.DigitalTwinAsset](err, false)
		}

		if !opt.SkipCompare {
			existing := s.GetByExternalID(ctx, externalID, GetByExternalIDOptions{})
			switch {
			case existing.Err == nil:
				if op.DesiredStateMatches(desired, existing.Data.Bytes()) {
					return skippedFrom(existing, "no changes detected")
				}
			case !core.IsNotFound(existing.Err):
				return existing
			}
		}
		return s.serverUpsert(ctx, body, opt.WriteOptions)
	})
}

// serverUpsert sends POST /assets with X-Upsert-Mode: true. The server
// answers 201 for a new asset and 200 for an updated one.
func (s *AssetService) serverUpsert(ctx context.Context, body any, opt WriteOptions) op.Result[jsonmodels.DigitalTwinAsset] {
	res := httpcore.Execute(ctx, s.createB(body, opt, true), jsonmodels.NewDigitalTwinAsset)
	if res.Err == nil && res.HTTPStatus == http.StatusOK {
		res.Status = op.StatusUpdated
	}
	return res
}
