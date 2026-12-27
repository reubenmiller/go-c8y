package managedobjects

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pipeline"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// Create a managed object. With only opt.Body set, the request body is Body
// unchanged; the typed fields of the options are applied over it (see
// CreateOptions).
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	body, err := opt.Document()
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewManagedObject)
}

// CreateBulkOptions are the options of [Service.CreateBulk].
type CreateBulkOptions struct {
	// Items are the managed objects to create: 1 to DefaultBulkBatchSize maps,
	// json.RawMessage or values which marshal to a JSON object.
	Items []any
}

// CreateBulk creates up to DefaultBulkBatchSize (50) managed objects (opt.Items) in one
// request. Use WithExternalIDs to bind external IDs in the same request; an
// external ID may occur only once per request. Invalid input fails before
// anything is sent.
//
// If the request fails after part of it was written, the error is a
// *core.BatchError with Applied == core.BatchAppliedPartial and the result
// status is op.StatusPartial. Never resend the same request then: use
// RecoverCreateBulk.
func (s *Service) CreateBulk(ctx context.Context, opt CreateBulkOptions) op.Result[jsonmodels.ManagedObject] {
	if err := validateBulkItems(opt.Items, true); err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	return httpcore.ExecuteCollection(ctx, s.createBulkB(opt.Items), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// CreateWithBinaryOptions options for creating a managed object with an associated binary file
type CreateWithBinaryOptions struct {
	Parent string

	// Body is the custom managed object body structure
	Body map[string]any

	// File upload options for the binary
	File core.UploadFileOptions

	// SetURLField determines whether to set the URL field in the body after binary upload
	SetURLField bool

	// URLFieldPath is the path in the body where the URL should be set (e.g., "url" or "c8y_Software.url")
	// If empty and SetURLField is true, defaults to "url"
	URLFieldPath string

	// AddChildAddition determines whether to link the uploaded binary as a child addition to the created managed object
	// Defaults to true if File is provided
	AddChildAddition bool

	// FailOnChildAdditionError determines whether to fail the entire operation if child addition linking fails
	// If true: cleanup created resources (managed object and binary) and return error
	// If false (default): log error in meta and return successful result with the created managed object
	FailOnChildAdditionError bool

	// ReportChildAdditionError keeps the managed object when the binary cannot
	// be linked, and returns it with the error of the link. Without it (and
	// without FailOnChildAdditionError) the error is only in
	// Meta["childAdditionError"].
	ReportChildAdditionError bool
}

// CreateWithBinary creates a managed object with an optional associated binary file
// This is a common pattern in Cumulocity where binaries need to be uploaded and linked to managed objects
// Example use cases: configuration files, software binaries, firmware files, device certificates
func (s *Service) CreateWithBinary(ctx context.Context, opt CreateWithBinaryOptions) op.Result[jsonmodels.ManagedObject] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.ManagedObject]{}, func(execCtx context.Context) op.Result[jsonmodels.ManagedObject] {
		return s.createWithBinary(execCtx, opt)
	}), "operation", "createWithBinary"))
}

// createWithBinary runs the steps of CreateWithBinary: upload the binary,
// create the managed object, link the binary as a child addition.
func (s *Service) createWithBinary(execCtx context.Context, opt CreateWithBinaryOptions) op.Result[jsonmodels.ManagedObject] {
	var binaryID string

	// An empty body creates an object without properties, and the URL of the
	// binary can be set in it
	if opt.Body == nil {
		opt.Body = map[string]any{}
	}

	// Step 1: Upload binary if file is provided
	if !opt.File.IsZero() {
		var err error
		binaryID, err = s.uploadBinary(execCtx, opt)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.ManagedObject](err)
		}
	}

	// Step 2: Create the managed object
	// either by attaching it as a child addition or an independent managed object
	var createResult op.Result[jsonmodels.ManagedObject]
	if opt.Parent != "" {
		createResult = s.ChildAdditions.Create(execCtx, opt.Parent, childadditions.CreateOptions{Body: opt.Body})
	} else {
		createResult = s.Create(execCtx, CreateOptions{Body: opt.Body})
	}

	if createResult.Err != nil {
		return createResult
	}

	// Step 3: Link binary as child addition if requested and binary was uploaded
	if binaryID != "" && opt.AddChildAddition {
		return s.linkBinary(execCtx, opt, createResult, binaryID)
	}
	return createResult
}

// uploadBinary uploads opt.File and, when requested, sets the URL of the binary
// in opt.Body. It returns the id of the binary. In a dry run (with or without
// mock responses) the upload is only reported, so the URL and the id have the
// placeholder ctxhelpers.DryRunBinaryID.
func (s *Service) uploadBinary(execCtx context.Context, opt CreateWithBinaryOptions) (string, error) {
	binaryResult := s.binariesService.Create(execCtx, binaries.CreateOptions(opt.File))
	if binaryResult.Err != nil {
		return "", fmt.Errorf("failed to upload binary: %w", binaryResult.Err)
	}
	url, id := binaryResult.Data.Self(), binaryResult.Data.ID()
	if ctxhelpers.IsDryRun(execCtx) {
		url, id = ctxhelpers.DryRunURL(binaryResult.Request, ctxhelpers.DryRunBinaryID), ctxhelpers.DryRunBinaryID
	}

	// Set URL in body if requested
	if opt.SetURLField {
		urlPath := opt.URLFieldPath
		if urlPath == "" {
			urlPath = "url"
		}
		opt.Body[urlPath] = url
	}
	return id, nil
}

// linkBinary links the uploaded binary to the created managed object as a child
// addition. When that fails it either records the error in the meta of the
// result or, with FailOnChildAdditionError, removes what was created.
func (s *Service) linkBinary(execCtx context.Context, opt CreateWithBinaryOptions, createResult op.Result[jsonmodels.ManagedObject], binaryID string) op.Result[jsonmodels.ManagedObject] {
	objectID := createResult.Data.ID()
	if createResult.DryRun && (objectID == "" || objectID == core.DryRunID) {
		objectID = ctxhelpers.DryRunID
	}
	additionResult := s.ChildAdditions.Assign(execCtx, objectID, childadditions.AssignOptions{ChildID: binaryID}).IgnoreConflict()
	switch {
	case additionResult.Err == nil:
		createResult.Meta["binaryID"] = binaryID
		createResult.Meta["childAdditionCreated"] = true
	case opt.ReportChildAdditionError && !opt.FailOnChildAdditionError:
		createResult.Meta["childAdditionError"] = additionResult.Err.Error()
		createResult.Err = additionResult.Err
		createResult.Status = op.StatusFailed
		createResult.HTTPStatus = additionResult.HTTPStatus
		createResult.Retryable = false
	case opt.FailOnChildAdditionError:
		return s.cleanupAfterLinkFailure(execCtx, createResult.Data.ID(), binaryID, additionResult.Err)
	default:
		// Non-fatal: log the error in meta and continue
		createResult.Meta["childAdditionError"] = additionResult.Err.Error()
	}
	return createResult
}

// cleanupAfterLinkFailure deletes the managed object and the binary which
// CreateWithBinary created. It always attempts both deletes, collects the
// errors and reports them together with the error of the link.
func (s *Service) cleanupAfterLinkFailure(execCtx context.Context, managedObjectID, binaryID string, linkErr error) op.Result[jsonmodels.ManagedObject] {
	var cleanupErrors []string

	// Try to delete the managed object
	if res := s.Delete(execCtx, managedObjectID, DeleteOptions{}).IgnoreNotFound(); res.Err != nil {
		cleanupErrors = append(cleanupErrors, fmt.Errorf("managed object cleanup failed: %w", res.Err).Error())
	}

	// Try to delete the binary
	if res := s.binariesService.Delete(execCtx, binaryID, binaries.DeleteOptions{}).IgnoreNotFound(); res.Err != nil {
		cleanupErrors = append(cleanupErrors, fmt.Errorf("binary cleanup failed: %w", res.Err).Error())
	}

	if len(cleanupErrors) > 0 {
		return httpcore.FailedBefore[jsonmodels.ManagedObject](
			fmt.Errorf("failed to link child addition: %w (cleanup errors: %s)", linkErr, strings.Join(cleanupErrors, "; ")),
		)
	}

	// All cleanup successful
	return httpcore.FailedBefore[jsonmodels.ManagedObject](
		fmt.Errorf("failed to link child addition: %w (managed object and binary cleaned up)", linkErr),
	)
}

// Get gets a managed object. id is an id or a resolver form (name:, ext:<type>:<id>,
// query:, or a prefix registered with RegisterResolver).
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.ManagedObject] {
	// Resolve ID (supports "name:device", "externalId:type:id", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.ManagedObject](err)
	}

	return httpcore.Execute(ctx, s.getB(resolvedID, opt), jsonmodels.NewManagedObject, meta)
}

// Update a managed object. The ref is an id or a resolver form (name:, ext:,
// query:). With only opt.Body set, the request body is Body unchanged; the
// typed fields of the options are applied over it (see UpdateOptions).
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.ManagedObject] {
	// Resolve ID (supports "name:device", "externalId:type:id", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.ManagedObject](err)
	}

	body, err := opt.Document()
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	return httpcore.Execute(ctx, s.updateB(resolvedID, body), jsonmodels.NewManagedObject, meta)
}

// UpdateBulkOptions are the options of [Service.UpdateBulk].
type UpdateBulkOptions struct {
	// Items are the managed objects to update, each with its "id": 1 to
	// DefaultBulkBatchSize maps, json.RawMessage or values which marshal to a
	// JSON object.
	Items []any
}

// UpdateBulk updates up to DefaultBulkBatchSize (50) managed objects (opt.Items) by ID in
// one request. Each ID may occur only once. External IDs cannot be changed
// here; use the Identity API. Invalid input fails before anything is sent.
//
// A validation failure is a *core.BatchError naming the failing item; nothing
// was updated then.
func (s *Service) UpdateBulk(ctx context.Context, opt UpdateBulkOptions) op.Result[jsonmodels.ManagedObject] {
	if err := validateBulkItems(opt.Items, false); err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	return httpcore.ExecuteCollection(ctx, s.updateBulkB(opt.Items), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// DefaultBulkBatchSize is the Cumulocity API limit for bulk managed object requests.
const DefaultBulkBatchSize = 50

// effectiveBatchSize clamps a requested batch size to 1..DefaultBulkBatchSize
// (0 and values above DefaultBulkBatchSize mean DefaultBulkBatchSize).
func effectiveBatchSize(requested int) int {
	if requested > 0 && requested < DefaultBulkBatchSize {
		return requested
	}
	return DefaultBulkBatchSize
}

// UpdateBulkStreamOptions are the options of [Service.UpdateBulkStream].
type UpdateBulkStreamOptions struct {
	// Items are the managed objects to update, each with its "id".
	Items iter.Seq2[any, error]

	// BatchSize is the maximum number of managed objects per API request.
	// Defaults to DefaultBulkBatchSize (50) when 0 or not set.
	// Values above DefaultBulkBatchSize are silently capped to DefaultBulkBatchSize.
	BatchSize int
}

// EffectiveBatchSize returns the batch size that will be used for requests.
// Zero or values above DefaultBulkBatchSize are clamped to DefaultBulkBatchSize.
func (o UpdateBulkStreamOptions) EffectiveBatchSize() int {
	return effectiveBatchSize(o.BatchSize)
}

// UpdateBulkStream accepts an iter.Seq2[any, error] of managed objects (opt.Items) and returns a
// *pagination.Iterator[jsonmodels.ManagedObject] that streams all updated objects back. Batching up to
// DefaultBulkBatchSize items per request is handled transparently.
//
// When a request fails, the yielded error is a *core.BatchError (when the
// platform names the failing item) whose Offset + Index is the position of the
// failing item in items.
//
// For timeout-based flushing of sparse or real-time inputs, compose the input
// with pipeline.Batch before passing it here.
func (s *Service) UpdateBulkStream(ctx context.Context, opt UpdateBulkStreamOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	return pagination.NewIterator(s.updateBulkSeq(ctx, opt))
}

func (s *Service) updateBulkSeq(ctx context.Context, opt UpdateBulkStreamOptions) iter.Seq2[jsonmodels.ManagedObject, error] {
	return func(yield func(jsonmodels.ManagedObject, error) bool) {
		offset := 0
		for batch, err := range pipeline.Batch(opt.Items, opt.EffectiveBatchSize()) {
			if err != nil {
				yield(*new(jsonmodels.ManagedObject), err)
				return
			}
			select {
			case <-ctx.Done():
				yield(*new(jsonmodels.ManagedObject), ctx.Err())
				return
			default:
			}
			result := httpcore.ExecuteCollection(
				ctx,
				s.updateBulkB(batch),
				resultProperty,
				types.ResponseFieldStatistics,
				jsonmodels.NewManagedObject,
			)
			if result.Err != nil {
				yield(*new(jsonmodels.ManagedObject), withBatchOffset(result.Err, offset))
				return
			}
			offset += len(batch)
			for doc := range result.Data.Iter() {
				if !yield(jsonmodels.NewManagedObject(doc.Bytes()), nil) {
					return
				}
			}
		}
	}
}

// CreateBulkStreamOptions are the options of [Service.CreateBulkStream].
type CreateBulkStreamOptions struct {
	// Items are the managed objects to create.
	Items iter.Seq2[any, error]

	// BatchSize is the maximum number of managed objects per API request.
	// Defaults to DefaultBulkBatchSize (50) when 0 or not set.
	// Values above DefaultBulkBatchSize are silently capped to DefaultBulkBatchSize.
	BatchSize int

	// RecoverPartial makes CreateBulkStream recover a request that failed after
	// part of it was written (see RecoverCreateBulk) and continue with the next
	// request, instead of stopping.
	RecoverPartial bool
}

// EffectiveBatchSize returns the batch size that will be used for requests.
// Zero or values above DefaultBulkBatchSize are clamped to DefaultBulkBatchSize.
func (o CreateBulkStreamOptions) EffectiveBatchSize() int {
	return effectiveBatchSize(o.BatchSize)
}

// CreateBulkStream accepts an iter.Seq2[any, error] of managed objects (opt.Items) and returns a
// *pagination.Iterator[jsonmodels.ManagedObject] that streams all created objects back. Batching up to
// DefaultBulkBatchSize items per request is handled transparently.
//
// When a request fails, the yielded error is a *core.BatchError (when the
// platform names the failing item) whose Offset + Index is the position of the
// failing item in items.
//
// For timeout-based flushing of sparse or real-time inputs, compose the input
// with pipeline.Batch before passing it here.
func (s *Service) CreateBulkStream(ctx context.Context, opt CreateBulkStreamOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	return pagination.NewIterator(s.createBulkSeq(ctx, opt))
}

func (s *Service) createBulkSeq(ctx context.Context, opt CreateBulkStreamOptions) iter.Seq2[jsonmodels.ManagedObject, error] {
	return func(yield func(jsonmodels.ManagedObject, error) bool) {
		offset := 0
		for batch, err := range pipeline.Batch(opt.Items, opt.EffectiveBatchSize()) {
			if err != nil {
				yield(*new(jsonmodels.ManagedObject), err)
				return
			}
			select {
			case <-ctx.Done():
				yield(*new(jsonmodels.ManagedObject), ctx.Err())
				return
			default:
			}
			result := httpcore.ExecuteCollection(
				ctx,
				s.createBulkB(batch),
				resultProperty,
				types.ResponseFieldStatistics,
				jsonmodels.NewManagedObject,
			)
			if result.Err != nil {
				var be *core.BatchError
				if opt.RecoverPartial && errors.As(result.Err, &be) && be.Applied == core.BatchAppliedPartial {
					recovered, recoverErr := s.RecoverCreateBulk(ctx, batch, be)
					if recoverErr != nil && recovered == nil {
						yield(*new(jsonmodels.ManagedObject), withBatchOffset(fmt.Errorf("%w (recovery failed: %v)", result.Err, recoverErr), offset)) //nolint:errorlint // the second error is described, not wrapped
						return
					}
					for _, mo := range recovered {
						if !yield(mo, nil) {
							return
						}
					}
					offset += len(batch)
					continue
				}
				yield(*new(jsonmodels.ManagedObject), withBatchOffset(result.Err, offset))
				return
			}
			offset += len(batch)
			for doc := range result.Data.Iter() {
				if !yield(jsonmodels.NewManagedObject(doc.Bytes()), nil) {
					return
				}
			}
		}
	}
}

// Delete deletes a managed object. id is an id or a resolver form (name:,
// ext:<type>:<id>, query:, or a prefix registered with RegisterResolver).
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "name:device", "externalId:type:id", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}

	return httpcore.ExecuteNoContent(ctx, s.deleteB(resolvedID, opt), meta)
}

// List returns the managed objects which match the filters of opt, one page at a
// time (see op.Result). It returns an error when the options cannot be combined
// (see ListOptions).
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	opt, err := opt.withQueryFilters()
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// Count returns the total number of managed objects matching the given filter
// (GET /inventory/managedObjects/count). The endpoint answers with a bare
// integer body, which is parsed into the result.
func (s *Service) Count(ctx context.Context, opt ListOptions) op.Result[int64] {
	opt, err := opt.withQueryFilters()
	if err != nil {
		return op.Failed[int64](err, false)
	}
	return httpcore.Execute(ctx, s.countB(opt), parseCount)
}

// ListAll returns an iterator for all managed objects. By default it uses the
// _id keyset optimisation (see ResolveListStrategy); set
// ListOptions.Strategy to override.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	return ListAllByCursor(ctx, opt, opt.Strategy, opt.Query, opt.PaginationOptions, func(paging pagination.PaginationOptions, query string) op.Result[jsonmodels.ManagedObject] {
		o := opt
		o.PaginationOptions, o.Query = paging, query
		return s.List(ctx, o)
	})
}

// withBatchOffset sets BatchError.Offset when err wraps a *core.BatchError.
func withBatchOffset(err error, offset int) error {
	var be *core.BatchError
	if errors.As(err, &be) {
		be.Offset = offset
	}
	return err
}

// loadExisting fetches the managed object already bound to the external ID and
// marks the state as a duplicate.
func (st *externalIDState) loadExisting(ctx context.Context) error {
	lookup := st.service.identityService.Get(ctx, st.externalIDType, st.externalID, identity.GetOptions{})
	st.attempts = lookup.Attempts
	if lookup.Err != nil {
		st.err = fmt.Errorf("external ID already bound, but failed to look it up: %w", lookup.Err)
		st.httpStatus = lookup.HTTPStatus
		return st.err
	}
	got := st.service.Get(ctx, lookup.Data.ManagedObjectID(), GetOptions{})
	st.attempts = got.Attempts
	if got.Err != nil {
		st.err = fmt.Errorf("external ID already bound, but failed to get the managed object: %w", got.Err)
		st.httpStatus = got.HTTPStatus
		return st.err
	}
	st.managedObject = got.Data
	st.duplicate = true
	st.httpStatus = http.StatusConflict
	return nil
}

// externalIDsUnsupported reports whether err means the platform does not
// accept the externalIds field on create (older platforms).
func externalIDsUnsupported(err error) bool {
	var e *core.Error
	if !errors.As(err, &e) {
		return false
	}
	if e.StatusCode() != http.StatusBadRequest && e.StatusCode() != http.StatusUnprocessableEntity {
		return false
	}
	return strings.Contains(e.MessageRaw, "externalIds") || strings.Contains(e.Message, "externalIds")
}
