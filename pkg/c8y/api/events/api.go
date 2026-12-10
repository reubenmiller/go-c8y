package events

import (
	"context"
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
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

var apiEvents = "/event/events"
var apiEvent = "/event/events/{id}"

var paramID = "id"

const resultProperty = "events"

func newService(s *httpcore.Service, moService *managedobjects.Service) *Service {
	return &Service{
		svc:            *s,
		Binaries:       servicefactory.New[*eventbinaries.Service](s),
		deviceResolver: managedobjects.NewDeviceResolver(moService),
	}
}

// Service provides api to get/set/delete events in Cumulocity
type Service struct {
	svc            httpcore.Service
	Binaries       *eventbinaries.Service
	deviceResolver *managedobjects.DeviceResolver
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go.

// List events
// The Source field supports resolver strings:
//   - "12345" - direct ID
//   - "name:deviceName" - lookup by device name
//   - "ext:c8y_Serial:ABC123" - lookup by external ID
//   - "query:type eq 'c8y_Device'" - lookup by inventory query
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Event] {
	opt, err := s.resolveSource(ctx, opt)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Event](err)
	}

	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewEvent)
}

// resolveSource resolves opt.Source when it is a resolver string.
func (s *Service) resolveSource(ctx context.Context, opt ListOptions) (ListOptions, error) {
	if opt.Source == "" || s.deviceResolver == nil {
		return opt, nil
	}
	// Use resolution context that bypasses deferred execution
	resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), opt.Source, nil)
	if err != nil {
		return opt, err
	}
	opt.Source = resolvedID
	return opt, nil
}

// ListAll returns an iterator for all events. By default it uses the time-window
// keyset optimisation; set ListOptions.Strategy to override.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Event] {
	// Resolve references once for the whole walk, not once per page.
	if opt.Source != "" && s.deviceResolver != nil {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), opt.Source, nil)
		if err != nil {
			return pagination.NewErrorIterator[jsonmodels.Event](err)
		}
		opt.Source = resolvedID
	}
	strategy, err := pagination.ResolveTimeStrategy(opt.Strategy)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.Event](err)
	}
	base := pagination.NewTimeRequest(opt.PaginationOptions, opt.DateFrom, opt.DateTo, opt.Revert, true, false)
	return pagination.PaginateWith(
		ctx,
		base,
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.Event] {
			o := opt
			o.PaginationOptions = req.PaginationOptions
			o.Revert = pagination.PageRevert(req, opt.Revert, true)
			if req.Ascending {
				if !req.After.IsZero() {
					o.DateFrom = req.After
				}
			} else if !req.Before.IsZero() {
				o.DateTo = req.Before
			}
			return s.List(ctx, o)
		},
		jsonmodels.NewEvent,
	)
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiEvents)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// Get an event
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.Event] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewEvent)
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetURL(apiEvent)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create an event.
//
// Body is the base document of the request: a map, a json.RawMessage, a
// jsonmodels value or any value which marshals to a JSON object. The typed
// fields which are not empty are applied over it: Source sets "source.id",
// the other fields set their keys and each of the Fragments is deep-merged
// under its key. When only Body is set, the request body is Body unchanged,
// except that a device reference at "source.id" which is not an id (for
// example "dev01", "name:dev01", "ext:c8y_Serial:ABC") is resolved to the
// device id first.
type CreateOptions struct {
	// Body is the base document of the request. Nil builds the event from the
	// typed fields alone.
	Body any

	// Source device identifier.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string

	// Type of the event
	Type string

	// Text description of the event
	Text string

	// Time when the event occurred
	Time time.Time

	// Fragments are custom top-level fields (e.g. c8y_* fragments). Each is serialised
	// under its FragmentKey() and deep-merged into the body; later entries win. Use a
	// typed model.Fragment, or model.Frag("key", value) for ad-hoc fragments.
	Fragments []model.Fragment
}

// Create an event from typed, resolver-aware options.
//
//	result := client.Events.Create(ctx, events.CreateOptions{
//	    Source: "name:myDevice",  // Resolver string
//	    Type:   "c8y_TestEvent",
//	    Text:   "Test event",
//	    Fragments: []model.Fragment{model.Frag("custom", "value")},
//	})
//
// A fully pre-built body (struct, map, json.RawMessage, ...) goes in Body:
//
//	result := client.Events.Create(ctx, events.CreateOptions{Body: map[string]any{"type": "c8y_TestEvent"}})
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Event] {
	if opt.Body != nil {
		return s.createFromBody(ctx, opt)
	}
	return s.createWithOptions(ctx, opt)
}

// createFromBody creates an event from a pre-built body: its device references
// are resolved and the typed fields go over it.
func (s *Service) createFromBody(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Event] {
	body, meta, retryable, err := bodydoc.Doc{
		Resolver: s.deviceResolver,
		Body:     opt.Body,
		RefPath:  "source.id",
		Ref:      opt.Source,
		BodyRefs: []string{"source.id"},
		Values: []bodydoc.Value{
			{Path: "type", Value: opt.Type},
			{Path: "text", Value: opt.Text},
			{Path: "time", Value: opt.Time},
		},
		Fragments: opt.Fragments,
	}.Build(ctx)
	if err != nil {
		return op.Failed[jsonmodels.Event](err, retryable)
	}
	return bodydoc.WithMeta(httpcore.Execute(ctx, s.createB(body), jsonmodels.NewEvent), meta)
}

// createWithOptions handles the CreateOptions case with resolver support and property merging
func (s *Service) createWithOptions(ctx context.Context, opts CreateOptions) op.Result[jsonmodels.Event] {
	// Resolve the source device and capture metadata
	sourceID := string(opts.Source)
	meta := make(map[string]any)

	if sourceID != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, sourceID, meta)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.Event](err)
		}
		sourceID = resolvedID

		// Populate metadata with resolved device information
		meta["id"] = resolvedID
	} else if sourceID != "" {
		// Direct ID provided without resolution
		meta["id"] = sourceID
	}

	// Build base event from known fields
	baseEvent := map[string]any{
		"source": map[string]any{"id": sourceID},
	}
	if opts.Type != "" {
		baseEvent["type"] = opts.Type
	}
	if opts.Text != "" {
		baseEvent["text"] = opts.Text
	}
	if !opts.Time.IsZero() {
		baseEvent["time"] = opts.Time
	}

	// Marshal base event to JSON
	baseJSON, err := json.Marshal(baseEvent)
	if err != nil {
		return op.Failed[jsonmodels.Event](err, false)
	}

	// Deep-merge each custom fragment under its key; later entries win.
	finalJSON, err := model.MergeFragments(baseJSON, opts.Fragments)
	if err != nil {
		return op.Failed[jsonmodels.Event](err, false)
	}

	// Create the event with the merged JSON and add metadata
	result := httpcore.Execute(ctx, s.createBWithJSON(finalJSON), jsonmodels.NewEvent)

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
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiEvents)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) createBWithJSON(bodyJSON []byte) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(bodyJSON).
		SetURL(apiEvents)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Update an event. The body of the request is opt.Body.
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.Event] {
	return httpcore.Execute(ctx, s.updateB(id, opt.Body), jsonmodels.NewEvent)
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, ID).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiEvent)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Delete removes an event by its ID
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id))
}

func (s *Service) deleteB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetURL(apiEvent)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteManyOptions option when deleting a collection of events
type DeleteManyOptions struct {
	// Start date or date and time of the event's creation (set by the platform during creation)
	CreatedFrom time.Time `url:"createdFrom,omitempty,omitzero"`

	// End date or date and time of the event's creation (set by the platform during creation)
	CreatedTo time.Time `url:"createdTo,omitempty,omitzero"`

	// Start date or date and time of the event occurrence (provided by the device).
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	// End date or date and time of the last update made
	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	// Allows filtering events by the fragment's value, but only
	// when provided together with fragmentType.
	FragmentType string `url:"fragmentType,omitempty"`

	// The managed object ID to which the event is associated.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string `url:"source,omitempty"`

	// The type of event to search for
	Type string `url:"type,omitempty"`
}

// DeleteMany removes event collections specified by query parameters
//
// DELETE requests are not synchronous. The response could be returned
// before the delete request has been completed. This may happen especially
// when the deleted event has a lot of associated data. After sending the
// request, the platform starts deleting the associated data in an asynchronous way.
// Finally, the requested event is deleted after all associated data has been deleted.
func (s *Service) DeleteMany(ctx context.Context, opt DeleteManyOptions) op.Result[core.NoContent] {
	// Resolve Source if it contains a resolver scheme
	if opt.Source != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.Source, nil)
		if err != nil {
			return httpcore.FailedBefore[core.NoContent](err)
		}
		opt.Source = resolvedID
	}

	return httpcore.ExecuteNoContent(ctx, s.deleteManyB(opt))
}

func (s *Service) deleteManyB(opt DeleteManyOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiEvents)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// EventStream provides an iterator for realtime event subscriptions
type EventStream = stream.Stream[realtime.StreamData[jsonmodels.Event]]

// SubscribeStreamOptions filter and limit the stream of SubscribeStream:
// Actions keeps only the messages with one of these realtime actions (for
// example stream.ActionCreate), MaxMessages ends the stream after that many messages. Items
// and Documents both apply them. It is [stream.Options].
type SubscribeStreamOptions = stream.Options

// SubscribeStream subscribes to realtime events and returns a typed stream iterator.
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
//	streamResult := client.Events.SubscribeStream(ctx, deviceID, events.SubscribeStreamOptions{})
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
//	    log.Printf("Event %s: %s", item.Action, item.Data.Type())
//	    if item.Data.Type() == "targetType" {
//	        break
//	    }
//	}
//
//	// Err tells why the stream ended (nil after Close)
//	if err := stream.Err(); err != nil {
//	    return err
//	}
func (s *Service) SubscribeStream(ctx context.Context, id string, opt SubscribeStreamOptions) op.Result[*EventStream] {
	// A device reference that is not an id (or "*") is resolved first.
	if id != "" && id != "*" && !source.IsID(id) {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), source.ParseRef(id), nil)
		if err != nil {
			return httpcore.FailedBefore[*EventStream](err)
		}
		id = resolvedID
	}
	pattern := realtime.Events(id)
	err := s.svc.Realtime().ConnectContext(ctx)
	if err != nil {
		if dry, ok := realtime.DryRunStream[realtime.StreamData[jsonmodels.Event]](ctx, s.svc.Realtime(), err, pattern); ok {
			return dry
		}
		return op.Failed[*EventStream](err, false)
	}

	st, err := realtime.NewPatternStream(ctx, s.svc.Realtime(), func(msg *realtime.Message) realtime.StreamData[jsonmodels.Event] {
		return realtime.StreamData[jsonmodels.Event]{
			Action:  msg.Payload.RealtimeAction,
			Channel: msg.Channel,
			Data:    jsonmodels.NewEvent(msg.Payload.Data.Bytes()),
		}
	}, opt, pattern)
	if err != nil {
		return op.Failed[*EventStream](err, realtime.SubscribeRetryable(err))
	}

	return op.OK(st)
}

func init() { servicefactory.Register1(newService) }
