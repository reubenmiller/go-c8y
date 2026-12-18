package operations

import (
	"context"
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/bodydoc"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"resty.dev/v3"
)

var apiOperations = "/devicecontrol/operations"
var apiOperation = "/devicecontrol/operations/{id}"

var paramID = "id"

const resultProperty = "operations"

// Service provides api to get/set/delete operations
type Service struct {
	svc            httpcore.Service
	deviceResolver *managedobjects.DeviceResolver
}

// newService creates a new operations service with device resolution capabilities
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
	return &Service{
		svc:            *common,
		deviceResolver: managedobjects.NewDeviceResolver(moService),
	}
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go.

// List operations
// The DeviceID and AgentID fields support resolver strings:
//   - "12345" - direct ID
//   - "name:deviceName" - lookup by device name
//   - "ext:c8y_Serial:ABC123" - lookup by external ID
//   - "query:type eq 'c8y_Device'" - lookup by inventory query
//
// A DeviceID or AgentID which does not exist gives an empty list, not an error:
// the list is a filtered query, not a lookup of the id. (A name:, ext: or
// query: reference which matches nothing is an error of the lookup.)
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Operation] {
	opt, err := s.resolveDevices(ctx, opt)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Operation](err)
	}

	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewOperation)
}

// resolveDevices resolves opt.DeviceID and opt.AgentID when they are resolver
// strings.
func (s *Service) resolveDevices(ctx context.Context, opt ListOptions) (ListOptions, error) {
	if s.deviceResolver == nil {
		return opt, nil
	}
	// Resolve for real, even under dry run or deferred execution.
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)
	for _, ref := range []*string{&opt.DeviceID, &opt.AgentID} {
		if *ref == "" {
			continue
		}
		id, err := s.deviceResolver.ResolveID(resolutionCtx, *ref, nil)
		if err != nil {
			return opt, err
		}
		*ref = id
	}
	return opt, nil
}

// ListAll returns an iterator for all operations. By default it uses the
// time-window keyset optimisation (cursoring on creationTime); set
// ListOptions.Strategy to override. A DeviceID or AgentID which does not exist
// gives an empty iterator, not an error.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Operation] {
	// Resolve references once for the whole walk, not once per page.
	if opt.DeviceID != "" && s.deviceResolver != nil {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), opt.DeviceID, nil)
		if err != nil {
			return pagination.NewErrorIterator[jsonmodels.Operation](err)
		}
		opt.DeviceID = resolvedID
	}
	if opt.AgentID != "" && s.deviceResolver != nil {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), opt.AgentID, nil)
		if err != nil {
			return pagination.NewErrorIterator[jsonmodels.Operation](err)
		}
		opt.AgentID = resolvedID
	}
	strategy, err := pagination.ResolveTimeStrategy(opt.Strategy)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.Operation](err)
	}
	base := pagination.NewTimeRequest(opt.PaginationOptions, opt.DateFrom, opt.DateTo, opt.Revert, false, true)
	return pagination.PaginateWith(
		ctx,
		base,
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.Operation] {
			o := opt
			o.PaginationOptions = req.PaginationOptions
			o.Revert = pagination.PageRevert(req, opt.Revert, false)
			if req.Ascending {
				if !req.After.IsZero() {
					o.DateFrom = req.After
				}
			} else if !req.Before.IsZero() {
				o.DateTo = req.Before
			}
			return s.List(ctx, o)
		},
		jsonmodels.NewOperation,
	)
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiOperations)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// Get an operation
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.Operation] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewOperation)
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetURL(apiOperation)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create an operation.
//
// Body is the base document of the request: a map, a json.RawMessage, a
// jsonmodels value or any value which marshals to a JSON object. The typed
// fields which are not empty are applied over it (DeviceID sets "deviceId",
// Description sets "description" and each of the Fragments is deep-merged under
// its key). When only Body is set, the request body is Body unchanged, except
// that a device reference at "deviceId" or "agentId" which is not an id (for
// example "dev01", "name:dev01", "ext:c8y_Serial:ABC") is resolved to the
// device id first. A typed DeviceID replaces the "deviceId" of Body.
type CreateOptions struct {
	// Body is the base document of the request. Nil builds the operation from the
	// typed fields alone.
	Body any

	// DeviceID is the target device identifier.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	DeviceID string

	// Description of the operation
	Description string

	// Fragments are custom top-level fields — most importantly the operation fragment
	// that defines what to do (e.g. c8y_Restart). Each is serialised under its
	// FragmentKey() and deep-merged into the body; later entries win. Use a typed
	// model.Fragment, or model.Frag("key", value) for ad-hoc fragments.
	Fragments []model.Fragment
}

// Create an operation from typed, resolver-aware options.
//
//	result := client.Operations.Create(ctx, operations.CreateOptions{
//	    DeviceID:    "name:myDevice",  // Resolver string
//	    Description: "Restart device",
//	    Fragments:   []model.Fragment{model.Frag("c8y_Restart", map[string]any{})},
//	})
//
// A fully pre-built body (struct, map, json.RawMessage, ...) goes in Body:
//
//	result := client.Operations.Create(ctx, operations.CreateOptions{Body: map[string]any{"description": "Restart"}})
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Operation] {
	if opt.Body != nil {
		return s.createFromBody(ctx, opt)
	}
	return s.createWithOptions(ctx, opt)
}

// createFromBody creates an operation from a pre-built body: its device references
// are resolved and the typed fields go over it.
func (s *Service) createFromBody(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Operation] {
	body, meta, retryable, err := bodydoc.Doc{
		Resolver: s.deviceResolver,
		Body:     opt.Body,
		RefPath:  "deviceId",
		Ref:      opt.DeviceID,
		BodyRefs: []string{"deviceId", "agentId"},
		Values: []bodydoc.Value{
			{Path: "description", Value: opt.Description},
		},
		Fragments: opt.Fragments,
	}.Build(ctx)
	if err != nil {
		return op.Failed[jsonmodels.Operation](err, retryable)
	}
	return bodydoc.WithMeta(httpcore.Execute(ctx, s.createB(body), jsonmodels.NewOperation), meta)
}

// createWithOptions handles the CreateOptions case with resolver support and property merging
func (s *Service) createWithOptions(ctx context.Context, opts CreateOptions) op.Result[jsonmodels.Operation] {
	// Resolve the device and capture metadata
	deviceID := string(opts.DeviceID)
	meta := make(map[string]any)

	if deviceID != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, deviceID, meta)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.Operation](err)
		}
		deviceID = resolvedID

		// Populate metadata with resolved device information
		meta["id"] = resolvedID
	} else if deviceID != "" {
		// Direct ID provided without resolution
		meta["id"] = deviceID
	}

	// Build base operation from known fields
	baseOperation := map[string]any{
		"deviceId": deviceID,
	}
	if opts.Description != "" {
		baseOperation["description"] = opts.Description
	}

	// Marshal base operation to JSON
	baseJSON, err := json.Marshal(baseOperation)
	if err != nil {
		return op.Failed[jsonmodels.Operation](err, false)
	}

	// Deep-merge each custom fragment under its key; later entries win.
	finalJSON, err := model.MergeFragments(baseJSON, opts.Fragments)
	if err != nil {
		return op.Failed[jsonmodels.Operation](err, false)
	}

	// Create the operation with the merged JSON and add metadata
	result := httpcore.Execute(ctx, s.createBWithJSON(finalJSON), jsonmodels.NewOperation)

	// Add resolver metadata to result
	if result.Meta == nil {
		result.Meta = make(map[string]any)
	}
	for k, v := range meta {
		result.Meta[k] = v
	}

	return result
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiOperations)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) createBWithJSON(bodyJSON []byte) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(bodyJSON).
		SetURL(apiOperations)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Update an operation. The body of the request is opt.Body with the typed
// fields of opt (Status, FailureReason, Fragments) written over it. A device
// reference at "deviceId" or "agentId" in the body that is not an id (e.g.
// "dev01", "name:dev01") is resolved first.
//
//	client.Operations.Update(ctx, "5", operations.UpdateOptions{
//	    Status:        types.OperationStatusFailed,
//	    FailureReason: "timeout",
//	})
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.Operation] {
	body, _, retryable, err := bodydoc.Doc{
		Resolver: s.deviceResolver,
		Body:     opt.Body,
		BodyRefs: []string{"deviceId", "agentId"},
		Values: []bodydoc.Value{
			{Path: "status", Value: opt.Status},
			{Path: "failureReason", Value: opt.FailureReason},
		},
		Fragments: opt.Fragments,
	}.Build(ctx)
	if err != nil {
		return op.Failed[jsonmodels.Operation](err, retryable)
	}
	return httpcore.Execute(ctx, s.updateB(id, body), jsonmodels.NewOperation)
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, ID).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiOperation)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteManyOptions are the filters of [Service.DeleteMany]: they select the operations to delete.
type DeleteManyOptions struct {
	// An agent ID that may be part of the operation.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	AgentID string `url:"agentId,omitempty"`

	// Start date or date and time of the operation.
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	// End date or date and time of the operation
	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	// The ID of the device the operation is performed for.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	DeviceID string `url:"deviceId,omitempty"`

	// Status of the operation
	Status types.OperationStatus `url:"status,omitempty"`
}

// DeleteMany deletes a list of operations
func (s *Service) DeleteMany(ctx context.Context, opt DeleteManyOptions) op.Result[core.NoContent] {
	// Resolve DeviceID if it contains a resolver scheme
	if opt.DeviceID != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.DeviceID, nil)
		if err != nil {
			return httpcore.FailedBefore[core.NoContent](err)
		}
		opt.DeviceID = resolvedID
	}

	// Resolve AgentID if it contains a resolver scheme
	if opt.AgentID != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.AgentID, nil)
		if err != nil {
			return httpcore.FailedBefore[core.NoContent](err)
		}
		opt.AgentID = resolvedID
	}

	return httpcore.ExecuteNoContent(ctx, s.deleteManyB(opt))
}

func (s *Service) deleteManyB(opt DeleteManyOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiOperations)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// OperationStream provides an iterator for realtime operation subscriptions
type OperationStream = stream.Stream[realtime.StreamData[jsonmodels.Operation]]

// SubscribeStreamOptions filter and limit the stream of SubscribeStream:
// Actions keeps only the messages with one of these realtime actions (for
// example stream.ActionCreate), MaxMessages ends the stream after that many messages. Items
// and Documents both apply them. It is [stream.Options].
type SubscribeStreamOptions = stream.Options

// SubscribeStream subscribes to realtime operations and returns a typed stream iterator.
// The subscription automatically unsubscribes when the context is cancelled or times out.
//
// SubscribeStream returns when the platform has acknowledged the
// subscription, so an event created after it returned reaches the stream. It
// fails when the platform rejects the channel (the id does not exist): the
// error is a [realtime.SubscribeError] and errors.Is(err,
// realtime.ErrSubscriptionRejected) is true, with Retryable false. When the
// platform gives no answer within 10 seconds it fails with Retryable true (a
// resend is safe), and when ctx ends first it fails with the error of ctx. A
// failed call has released its subscription and leaves no goroutine running. A
// dry run does not connect, so it does not wait.
//
// If the platform rejects the channel after a reconnect, the stream ends and
// Items yields the same error once.
//
// IMPORTANT: Always call stream.Close() when done, typically via defer.
// This ensures proper cleanup of the realtime subscription.
//
// Recommended pattern:
//
//	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
//	defer cancel()
//
//	streamResult := client.Operations.SubscribeStream(ctx, deviceID, operations.SubscribeStreamOptions{})
//	if streamResult.Err != nil {
//	    return streamResult.Err
//	}
//	stream := streamResult.Data
//	defer stream.Close() // Required for cleanup
//
//	// Using range with Items() for error handling
//	for item, err := range stream.Items() {
//	    if err != nil {
//	        return err
//	    }
//	    log.Printf("Operation %s: %s - %s", item.Action, item.Data.ID(), item.Data.Status())
//	    if item.Data.Status() == "SUCCESSFUL" {
//	        break
//	    }
//	}
//
//	// Err tells why the stream ended (nil after Close)
//	if err := stream.Err(); err != nil {
//	    return err
//	}
func (s *Service) SubscribeStream(ctx context.Context, id string, opt SubscribeStreamOptions) op.Result[*OperationStream] {
	// A device reference that is not an id (or "*") is resolved first.
	if id != "" && id != "*" && !source.IsID(id) {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), source.ParseRef(id), nil)
		if err != nil {
			return httpcore.FailedBefore[*OperationStream](err)
		}
		id = resolvedID
	}
	pattern := realtime.Operations(id)
	err := s.svc.Realtime().ConnectContext(ctx)
	if err != nil {
		if dry, ok := realtime.DryRunStream[realtime.StreamData[jsonmodels.Operation]](ctx, s.svc.Realtime(), err, pattern); ok {
			return dry
		}
		return op.Failed[*OperationStream](err, false)
	}

	st, err := realtime.NewPatternStream(ctx, s.svc.Realtime(), func(msg *realtime.Message) realtime.StreamData[jsonmodels.Operation] {
		return realtime.StreamData[jsonmodels.Operation]{
			Action:  msg.Payload.RealtimeAction,
			Channel: msg.Channel,
			Data:    jsonmodels.NewOperation(msg.Payload.Data.Bytes()),
		}
	}, opt, pattern)
	if err != nil {
		return op.Failed[*OperationStream](err, realtime.SubscribeRetryable(err))
	}

	return op.OK(st)
}

func init() { servicefactory.Register1(newService) }
