package alarms

import (
	"context"
	"encoding/json"
	"net/http"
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
	"github.com/tidwall/gjson"
	"resty.dev/v3"
)

// Regenerate the per-resource Layer-0 files (option structs, façade models) for every
// resource in the SDK overlay. Runs from here since the generator is overlay-driven.
//go:generate go run ../../../../tools/c8ygen resources --spec ../../../../docs/c8y-oas.yml --overlay ../../../../docs/c8y-oas.overlay.yml --root ../../../..

var apiAlarms = "/alarm/alarms"
var apiAlarmsCount = "/alarm/alarms/count"
var apiAlarmsUpsert = "/alarm/alarms/upsert"
var apiAlarm = "/alarm/alarms/{id}"

var paramID = "id"

const resultProperty = "alarms"

// Service provides api to get/set/delete alarms in Cumulocity
type Service struct {
	svc            httpcore.Service
	deviceResolver *managedobjects.DeviceResolver
}

// newService creates a new alarms service with device resolution capabilities
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
	return &Service{
		svc:            *common,
		deviceResolver: managedobjects.NewDeviceResolver(moService),
	}
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go.

// List alarms
// The Source field supports resolver strings:
//   - "12345" - direct ID
//   - "name:deviceName" - lookup by device name
//   - "ext:c8y_Serial:ABC123" - lookup by external ID
//   - "query:type eq 'c8y_Device'" - lookup by inventory query
//
// A Source id which does not exist gives an empty list, not an error: the list
// is a filtered query, not a lookup of the id. (A name:, ext: or query:
// reference which matches nothing is an error of the lookup.)
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Alarm] {
	// Resolve Source if it contains a resolver scheme
	if opt.Source != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.Source, nil)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.Alarm](err)
		}
		opt.Source = resolvedID
	}

	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewAlarm)
}

// ListAll returns an iterator for all alarms. By default it uses the time-window
// keyset optimisation (newest first; the alarm API has no revert option); set
// ListOptions.Strategy to override. A Source id which does not exist gives an
// empty iterator, not an error.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Alarm] {
	// Resolve references once for the whole walk, not once per page.
	if opt.Source != "" && s.deviceResolver != nil {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), opt.Source, nil)
		if err != nil {
			return pagination.NewErrorIterator[jsonmodels.Alarm](err)
		}
		opt.Source = resolvedID
	}
	strategy, err := pagination.ResolveTimeStrategy(opt.Strategy)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.Alarm](err)
	}
	base := pagination.PageRequest{PaginationOptions: opt.PaginationOptions, Before: opt.DateTo}
	return pagination.PaginateWith(
		ctx,
		base,
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.Alarm] {
			o := opt
			o.PaginationOptions = req.PaginationOptions
			if !req.Before.IsZero() {
				o.DateTo = req.Before
			}
			return s.List(ctx, o)
		},
		jsonmodels.NewAlarm,
	)
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiAlarms)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// CountOptions to use when counting the active alarms. A field which
// ListOptions has too has the same tag, so a count sends the filter as a list
// does: several severities, statuses or types are one comma separated value.
type CountOptions struct {
	// Start date or date and time of the alarm occurrence
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	// End date or date and time of the alarm occurrence
	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	// When set to true only alarms with status CLEARED will be fetched, whereas false will fetch all
	// alarms with status ACTIVE or ACKNOWLEDGED. Takes precedence over the status parameter
	Resolved bool `url:"resolved,omitempty"`

	// The severity of the alarm to search for
	Severity []types.AlarmSeverity `url:"severity,comma,omitempty"`

	// Source device to filter alarms by.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string `url:"source,omitempty"`

	// The status of the alarm to search for. Should not be used when resolved parameter is provided
	Status []types.AlarmStatus `url:"status,comma,omitempty"`

	// The types of alarm to search for
	Type []string `url:"type,comma,omitempty"`

	// When set to true, alarms for related source assets, devices and additions
	// will also be included. When this parameter is provided a source must be
	// specified.
	WithSourceChildren bool `url:"withSourceChildren,omitempty"`

	// When set to true also alarms for related source assets will be included.
	// When this parameter is provided a source must be specified
	WithSourceAssets bool `url:"withSourceAssets,omitempty"`

	// When set to true also alarms for related source devices will be included.
	// When this parameter is provided a source must be specified
	WithSourceDevices bool `url:"withSourceDevices,omitempty"`

	// When set to true also alarms for related source additions will be
	// included. When this parameter is provided a source must be specified.
	WithSourceAdditions bool `url:"withSourceAdditions,omitempty"`
}

// GetOptions are the options to get an alarm. It has no fields yet.
type GetOptions struct{}

// Get an alarm
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.Alarm] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewAlarm)
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetURL(apiAlarm)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create an alarm, and what Upsert sends.
//
// Body is the base document of the request: a map, a json.RawMessage, a
// jsonmodels value or any value which marshals to a JSON object. The typed
// fields which are not empty are applied over it: Type, Text, Severity, Status
// and Time set their keys, Source sets "source.id" and each of the Fragments is
// deep-merged under its key. When only Body is set, the request body is Body
// unchanged, except that a device reference at "source.id" which is not an id
// (for example "dev01", "name:dev01", "ext:c8y_Serial:ABC") is resolved to the
// device id first.
//
// Without a Body, the alarm sent has the Time of now when Time is not set.
type CreateOptions struct {
	// Body is the base document of the request. Nil builds the alarm from the
	// typed fields alone.
	Body any

	// Source device identifier.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string

	// Type of the alarm
	Type string

	// Text description of the alarm
	Text string

	// Severity of the alarm (CRITICAL, MAJOR, MINOR, WARNING)
	Severity types.AlarmSeverity

	// Status of the alarm (ACTIVE, ACKNOWLEDGED, CLEARED)
	Status types.AlarmStatus

	// Time when the alarm occurred
	Time time.Time

	// Fragments are custom top-level fields (e.g. c8y_* fragments). Each is serialised
	// under its FragmentKey() and deep-merged into the body; later entries win. Use a
	// typed model.Fragment, or model.Frag("key", value) for ad-hoc fragments.
	Fragments []model.Fragment
}

// Create an alarm from typed, resolver-aware options, or from a pre-built body.
//
//	result := client.Alarms.Create(ctx, alarms.CreateOptions{
//	    Source: "name:myDevice",  // Resolver string
//	    Type:   "c8y_TestAlarm",
//	    Text:   "Test alarm",
//	    Fragments: []model.Fragment{model.Frag("custom", "value")},
//	})
//
// A fully pre-built body (struct, map, json.RawMessage, ...) goes in Body:
//
//	result := client.Alarms.Create(ctx, alarms.CreateOptions{Body: map[string]any{"type": "c8y_TestAlarm"}})
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Alarm] {
	body, meta, retryable, err := s.document(ctx, opt)
	if err != nil {
		return op.Failed[jsonmodels.Alarm](err, retryable)
	}
	return bodydoc.WithMeta(httpcore.Execute(ctx, s.createB(body), jsonmodels.NewAlarm), meta)
}

// document returns the request body of opt, the resolver metadata (for example
// the resolved source id) and, when it fails, whether the failure is retryable.
func (s *Service) document(ctx context.Context, opt CreateOptions) (any, map[string]any, bool, error) {
	if opt.Body == nil {
		return s.buildAlarmBody(ctx, opt)
	}

	// A pre-built body: its device reference is resolved, the typed fields go over it.
	return bodydoc.Doc{
		Resolver: s.deviceResolver,
		Body:     opt.Body,
		RefPath:  "source.id",
		Ref:      opt.Source,
		BodyRefs: []string{"source.id"},
		Values: []bodydoc.Value{
			{Path: "type", Value: opt.Type},
			{Path: "text", Value: opt.Text},
			{Path: "severity", Value: opt.Severity},
			{Path: "status", Value: opt.Status},
			{Path: "time", Value: opt.Time},
		},
		Fragments: opt.Fragments,
	}.Build(ctx)
}

// buildAlarmBody resolves the source device from CreateOptions and builds the
// alarm request body as JSON from the typed fields. It returns the marshaled
// body, resolver metadata (e.g. the resolved source id/name), whether a failure
// is retryable (only a failed lookup of the source can be) and any error
// encountered.
func (s *Service) buildAlarmBody(ctx context.Context, opts CreateOptions) (body any, meta map[string]any, retryable bool, err error) {
	meta = make(map[string]any)
	sourceID := opts.Source
	if sourceID != "" {
		if sourceID, err = bodydoc.ResolveRef(ctx, s.deviceResolver, sourceID, meta); err != nil {
			return nil, meta, core.IsTemporary(err), err
		}
	}

	// Build base alarm from known fields
	baseAlarm := map[string]any{
		"source": map[string]any{"id": sourceID},
	}
	if opts.Type != "" {
		baseAlarm["type"] = opts.Type
	}
	if opts.Text != "" {
		baseAlarm["text"] = opts.Text
	}
	if opts.Severity != "" {
		baseAlarm["severity"] = opts.Severity
	}
	if opts.Status != "" {
		baseAlarm["status"] = opts.Status
	}
	if opts.Time.IsZero() {
		baseAlarm["time"] = time.Now()
	} else {
		baseAlarm["time"] = opts.Time
	}

	// Marshal base alarm to JSON
	baseJSON, err := json.Marshal(baseAlarm)
	if err != nil {
		return nil, meta, false, err
	}

	// Deep-merge each custom fragment under its key; later entries win.
	baseJSON, err = model.MergeFragments(baseJSON, opts.Fragments)
	if err != nil {
		return nil, meta, false, err
	}
	return baseJSON, meta, false, nil
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiAlarms)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Upsert creates or updates an alarm.
//
// If a non-cleared alarm with the same type and source already exists, it is
// updated and the response has HTTP status 200 (Result.Status == StatusUpdated,
// Result.Meta["found"] == true). Otherwise a new alarm is created and the
// response has HTTP status 201 (Result.Status == StatusCreated,
// Result.Meta["found"] == false).
//
// It takes what Create takes: typed, resolver-aware options, or a pre-built
// Body:
//
//	result := client.Alarms.Upsert(ctx, alarms.CreateOptions{
//	    Source:   "name:myDevice",  // Resolver string
//	    Type:     "c8y_UnavailabilityAlarm",
//	    Text:     "No data received from the device within the required interval.",
//	    Severity: "MAJOR",
//	})
//
//	result := client.Alarms.Upsert(ctx, alarms.CreateOptions{Body: map[string]any{"type": "c8y_TestAlarm"}})
func (s *Service) Upsert(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Alarm] {
	body, meta, retryable, err := s.document(ctx, opt)
	if err != nil {
		return op.Failed[jsonmodels.Alarm](err, retryable)
	}
	return bodydoc.WithMeta(markUpsertResult(httpcore.Execute(ctx, s.upsertB(body), newUpsertedAlarm)), meta)
}

func (s *Service) upsertB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiAlarmsUpsert)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// markUpsertResult annotates an upsert response based on its HTTP status code.
// The upsert endpoint returns 201 when a new alarm was created and 200 when an
// existing alarm was updated. Since the request is a POST, httpcore.Execute reports
// a 200 as StatusOK; remap it to StatusUpdated and record whether an existing
// alarm was found via Meta["found"].
// newUpsertedAlarm parses an upsert response. The platform wraps the alarm as
// {"alarm": {...}, "previousState": {...}} (alarmupsertresponse), although the
// OpenAPI spec documents a bare alarm, so accept both.
func newUpsertedAlarm(b []byte) jsonmodels.Alarm {
	if alarm := gjson.GetBytes(b, "alarm"); alarm.IsObject() {
		return jsonmodels.NewAlarm([]byte(alarm.Raw))
	}
	return jsonmodels.NewAlarm(b)
}

func markUpsertResult(result op.Result[jsonmodels.Alarm]) op.Result[jsonmodels.Alarm] {
	if result.Err != nil {
		return result
	}
	if result.Meta == nil {
		result.Meta = make(map[string]any)
	}
	switch result.HTTPStatus {
	case http.StatusOK:
		result.Status = op.StatusUpdated
		result.Meta["found"] = true
	case http.StatusCreated:
		result.Status = op.StatusCreated
		result.Meta["found"] = false
	}
	return result
}

// UpdateOptions are the options to update an alarm. The typed fields are
// written over Body, so Body can hold the rest of the document; with only Body
// set the request body is Body as it is.
type UpdateOptions struct {
	// Body is the request body: a map, a json.RawMessage, a jsonmodels value or
	// any value which marshals to a JSON object. It is sent as it is, except
	// that the typed fields below are written over it.
	Body any

	// Status is the new status of the alarm (written to "status").
	Status types.AlarmStatus

	// Severity is the new severity of the alarm (written to "severity").
	Severity types.AlarmSeverity

	// Text is the new text of the alarm (written to "text").
	Text string

	// Fragments are custom fragments, deep-merged into the body under their
	// keys after the typed fields.
	Fragments []model.Fragment
}

// Update an alarm. The body of the request is opt.Body with the typed fields of
// opt (Status, Severity, Text, Fragments) written over it.
//
//	client.Alarms.Update(ctx, "5", alarms.UpdateOptions{Status: types.AlarmStatusAcknowledged})
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.Alarm] {
	body, err := bodydoc.Apply(opt.Body, []bodydoc.Value{
		{Path: "status", Value: opt.Status},
		{Path: "severity", Value: opt.Severity},
		{Path: "text", Value: opt.Text},
	}, opt.Fragments)
	if err != nil {
		return op.Failed[jsonmodels.Alarm](err, false)
	}
	return httpcore.Execute(ctx, s.updateB(id, body), jsonmodels.NewAlarm)
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, ID).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiAlarm)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateManyOptions are the options to update a collection of alarms. The
// fields select the alarms; the update is the body of the request.
type UpdateManyOptions struct {
	// Body is the update to apply to the alarms (currently only the status
	// can be changed): a map, a json.RawMessage, a jsonmodels value or any
	// value which marshals to a JSON object. It is sent as it is.
	Body any `url:"-"`

	// Start date or date and time of the alarm creation
	CreatedFrom time.Time `url:"createdFrom,omitempty,omitzero"`

	// End date or date and time of the alarm creation
	CreatedTo time.Time `url:"createdTo,omitempty,omitzero"`

	// Start date or date and time of the alarm occurrence
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	// End date or date and time of the alarm occurrence
	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	// When set to true only alarms with status CLEARED will be fetched, whereas false will fetch all
	// alarms with status ACTIVE or ACKNOWLEDGED. Takes precedence over the status parameter
	Resolved bool `url:"resolved,omitempty"`

	// The severity of the alarm to search for
	Severity []types.AlarmSeverity `url:"severity,omitempty"`

	// Source device to filter alarms by.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string `url:"source,omitempty"`

	// The status of the alarm to search for. Should not be used when resolved parameter is provided
	Status []types.AlarmStatus `url:"status,omitempty"`

	// When set to true, alarms for related source assets, devices and additions will
	// also be included in the response. When this parameter is provided a source
	// must be specified.
	WithSourceChildren bool `url:"withSourceChildren,omitempty"`

	// When set to true, alarms for related source assets will also be included in
	// the response. When this parameter is provided a source must be specified.
	WithSourceAssets bool `url:"withSourceAssets,omitempty"`

	// When set to true, alarms for related source devices will also be included in
	// the response. When this parameter is provided a source must be specified.
	WithSourceDevices bool `url:"withSourceDevices,omitempty"`

	// When set to true, alarms for related source additions will also be included in
	// the response. When this parameter is provided a source must be specified.
	WithSourceAdditions bool `url:"withSourceAdditions,omitempty"`
}

// UpdateMany updates a collection of alarms.
// The PUT method allows for updating alarms collections. Currently only the status of alarms can be changed.
// Response status:
// 200 - if the process has completed, all alarms have been updated
// 202 - if process continues in background
//
// Since this operations can take a lot of time, request returns after maximum 0.5 sec of processing, and updating is continued as a background process in the platform.
func (s *Service) UpdateMany(ctx context.Context, opt UpdateManyOptions) op.Result[jsonmodels.Alarm] {
	// Resolve Source if it contains a resolver scheme
	if opt.Source != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.Source, nil)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.Alarm](err)
		}
		opt.Source = resolvedID
	}

	return httpcore.Execute(ctx, s.updateManyB(opt), jsonmodels.NewAlarm)
}

func (s *Service) updateManyB(opt UpdateManyOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(opt.Body).
		SetURL(apiAlarms)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// DeleteManyOptions option when deleting a collection of alarms
type DeleteManyOptions struct {
	// Start date or date and time of the alarm creation
	CreatedFrom time.Time `url:"createdFrom,omitempty,omitzero"`

	// End date or date and time of the alarm creation
	CreatedTo time.Time `url:"createdTo,omitempty,omitzero"`

	// Start date or date and time of the alarm occurrence
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	// End date or date and time of the alarm occurrence
	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	// When set to true only alarms with status CLEARED will be fetched, whereas false will fetch all
	// alarms with status ACTIVE or ACKNOWLEDGED. Takes precedence over the status parameter
	Resolved bool `url:"resolved,omitempty"`

	// The severity of the alarm to search for
	Severity []types.AlarmSeverity `url:"severity,omitempty"`

	// Source device to filter alarms by.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string `url:"source,omitempty"`

	// The status of the alarm to search for. Should not be used when resolved parameter is provided
	Status []types.AlarmStatus `url:"status,omitempty"`

	// The types of alarm to search for
	Type []string `url:"type,omitempty"`

	// When set to true, alarms for related source assets, devices and additions will
	// also be included in the response. When this parameter is provided a source
	// must be specified.
	WithSourceChildren bool `url:"withSourceChildren,omitempty"`

	// When set to true, alarms for related source assets will also be included in
	// the response. When this parameter is provided a source must be specified.
	WithSourceAssets bool `url:"withSourceAssets,omitempty"`

	// When set to true, alarms for related source devices will also be included in
	// the response. When this parameter is provided a source must be specified.
	WithSourceDevices bool `url:"withSourceDevices,omitempty"`

	// When set to true, alarms for related source additions will also be included in
	// the response. When this parameter is provided a source must be specified.
	WithSourceAdditions bool `url:"withSourceAdditions,omitempty"`
}

// DeleteMany removes alarm collections specified by query parameters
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
		SetURL(apiAlarms)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// AlarmStream provides an iterator for realtime alarm subscriptions
type AlarmStream = stream.Stream[realtime.StreamData[jsonmodels.Alarm]]

// SubscribeStreamOptions filter and limit the stream of SubscribeStream:
// Actions keeps only the messages with one of these realtime actions (for
// example stream.ActionCreate), MaxMessages ends the stream after that many messages. Items
// and Documents both apply them. It is [stream.Options].
type SubscribeStreamOptions = stream.Options

// SubscribeStream subscribes to realtime alarms and returns a typed stream iterator.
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
//	streamResult := client.Alarms.SubscribeStream(ctx, deviceID, alarms.SubscribeStreamOptions{})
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
//	    log.Printf("Alarm %s: %s (severity: %s)", item.Action, item.Data.Type(), item.Data.Severity())
//	    if item.Data.Severity() == "CRITICAL" {
//	        break
//	    }
//	}
//
//	// Err tells why the stream ended (nil after Close)
//	if err := stream.Err(); err != nil {
//	    return err
//	}
func (s *Service) SubscribeStream(ctx context.Context, id string, opt SubscribeStreamOptions) op.Result[*AlarmStream] {
	// A device reference that is not an id (or "*") is resolved first.
	if id != "" && id != "*" && !source.IsID(id) {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), source.ParseRef(id), nil)
		if err != nil {
			return httpcore.FailedBefore[*AlarmStream](err)
		}
		id = resolvedID
	}
	pattern := realtime.Alarms(id)
	err := s.svc.Realtime().ConnectContext(ctx)
	if err != nil {
		if dry, ok := realtime.DryRunStream[realtime.StreamData[jsonmodels.Alarm]](ctx, s.svc.Realtime(), err, pattern); ok {
			return dry
		}
		return op.Failed[*AlarmStream](err, false)
	}

	st, err := realtime.NewPatternStream(ctx, s.svc.Realtime(), func(msg *realtime.Message) realtime.StreamData[jsonmodels.Alarm] {
		return realtime.StreamData[jsonmodels.Alarm]{
			Action:  msg.Payload.RealtimeAction,
			Channel: msg.Channel,
			Data:    jsonmodels.NewAlarm(msg.Payload.Data.Bytes()),
		}
	}, opt, pattern)
	if err != nil {
		return op.Failed[*AlarmStream](err, realtime.SubscribeRetryable(err))
	}

	return op.OK(st)
}

func init() { servicefactory.Register1(newService) }
