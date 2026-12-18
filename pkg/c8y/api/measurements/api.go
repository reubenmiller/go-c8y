package measurements

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

var apiMeasurements = "/measurement/measurements"
var apiMeasurement = "/measurement/measurements/{id}"
var apiMeasurementsSeries = "/measurement/measurements/series"

const paramID = "id"

const resultProperty = "measurements"

// Service is the measurements service.
type Service struct {
	svc            httpcore.Service
	deviceResolver *managedobjects.DeviceResolver
}

// newService creates a new measurement service with device resolution capabilities
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
	return &Service{
		svc:            *common,
		deviceResolver: managedobjects.NewDeviceResolver(moService),
	}
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go.

// List returns a measurement collection (multiple measurements).
// The Source field supports resolver strings:
//   - "12345" - direct ID
//   - "name:deviceName" - lookup by device name
//   - "ext:c8y_Serial:ABC123" - lookup by external ID
//   - "query:type eq 'c8y_Device'" - lookup by inventory query
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Measurement] {
	opt, err := s.resolveSource(ctx, opt)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Measurement](err)
	}

	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewMeasurement)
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

// ListAll returns an iterator for all measurements. By default it uses the
// time-window keyset optimisation; set ListOptions.Strategy to override.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Measurement] {
	// Resolve references once for the whole walk, not once per page.
	if opt.Source != "" && s.deviceResolver != nil {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), opt.Source, nil)
		if err != nil {
			return pagination.NewErrorIterator[jsonmodels.Measurement](err)
		}
		opt.Source = resolvedID
	}
	strategy, err := pagination.ResolveTimeStrategy(opt.Strategy)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.Measurement](err)
	}
	base := pagination.NewTimeRequest(opt.PaginationOptions, opt.DateFrom, opt.DateTo, opt.Revert, false, false)
	return pagination.PaginateWith(
		ctx,
		base,
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.Measurement] {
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
		jsonmodels.NewMeasurement,
	)
}

// ExportOptions are the options of [Service.Export]: the filters of
// [ListOptions].
type ExportOptions ListOptions

// Export retrieves the measurement collection in an alternative representation
// (e.g. "text/csv" or "application/vnd.ms-excel") selected via the accept
// parameter, which is sent as the Accept header. The server streams the whole matching collection as one document, so
// there is no pagination; the response is returned as a binary payload for the
// caller to stream. The Source resolver field is resolved like List.
func (s *Service) Export(ctx context.Context, accept string, opt ExportOptions) op.Result[core.BinaryResponse] {
	if opt.Source != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)
		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.Source, nil)
		if err != nil {
			return httpcore.FailedBefore[core.BinaryResponse](err)
		}
		opt.Source = resolvedID
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", accept).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiMeasurements)
	return httpcore.ExecuteBinary(ctx, httpcore.NewTryRequest(s.svc.Client, req))
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiMeasurements)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// DeleteManyOptions to control which measurements are to be deleted
type DeleteManyOptions struct {
	// Source device to filter measurements by.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string `url:"source,omitempty"`

	// DateFrom Timestamp `url:"dateFrom,omitempty"`
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	Type string `url:"type,omitempty"`

	FragmentType string `url:"fragmentType,omitempty"`

	// The specific series to delete measurements for.
	ValueFragmentSeries string `url:"valueFragmentSeries,omitempty"`

	// A characteristic which identifies the measurements to delete.
	ValueFragmentType string `url:"valueFragmentType,omitempty"`
}

// DeleteMany removes a collection of measurements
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
		SetURL(apiMeasurements)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Get a measurement by ID
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.Measurement] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewMeasurement)
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetURL(apiMeasurement)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Delete removes a single measurement by ID
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id))
}

func (s *Service) deleteB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetURL(apiMeasurement)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create a measurement.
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
	// Body is the base document of the request. Nil builds the measurement from the
	// typed fields alone.
	Body any

	// Source device identifier.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string

	// Type of the measurement
	Type string

	// Time when the measurement was taken
	Time time.Time

	// Fragments are custom top-level fields — most importantly the measurement value
	// fragments (e.g. c8y_Temperature). Each is serialised under its FragmentKey() and
	// deep-merged into the body; later entries win. Use a typed model.Fragment, or
	// model.Frag("key", value) for ad-hoc fragments.
	Fragments []model.Fragment

	// Values are the measurement values, built with [model.MeasurementValue] or
	// [model.Series]. A slice of values goes in as it is. They are merged after
	// the Fragments, each under its key, so a value wins over a fragment with
	// the same key.
	Values []model.MeasurementFragment
}

// allFragments returns the Fragments followed by the Values, as the body
// builders merge them: later entries win.
func (o CreateOptions) allFragments() []model.Fragment {
	if len(o.Values) == 0 {
		return o.Fragments
	}
	all := make([]model.Fragment, 0, len(o.Fragments)+len(o.Values))
	all = append(all, o.Fragments...)
	for _, v := range o.Values {
		all = append(all, v)
	}
	return all
}

// Create posts a new measurement from typed, resolver-aware options.
//
//	result := client.Measurements.Create(ctx, measurements.CreateOptions{
//	    Source: "name:myDevice",  // Resolver string
//	    Type:   "c8y_Temperature",
//	    Time:   time.Now(),
//	    Values: []model.MeasurementFragment{
//	        model.MeasurementValue("c8y_Temperature", "T", 23.5, "°C"),
//	    },
//	})
//
// A slice of values that you built earlier goes into Values as it is. Use
// Fragments for other fragments, such as c8y_Position.
//
// A fully pre-built body (struct, map, json.RawMessage, ...) goes in Body:
//
//	result := client.Measurements.Create(ctx, measurements.CreateOptions{Body: map[string]any{"type": "c8y_TestMeasurement"}})
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Measurement] {
	if opt.Body != nil {
		return s.createFromBody(ctx, opt)
	}
	return s.createWithOptions(ctx, opt)
}

// createFromBody creates a measurement from a pre-built body: its device references
// are resolved and the typed fields go over it.
func (s *Service) createFromBody(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Measurement] {
	body, meta, retryable, err := bodydoc.Doc{
		Resolver: s.deviceResolver,
		Body:     opt.Body,
		RefPath:  "source.id",
		Ref:      opt.Source,
		BodyRefs: []string{"source.id"},
		Values: []bodydoc.Value{
			{Path: "type", Value: opt.Type},
			{Path: "time", Value: opt.Time},
		},
		Fragments: opt.allFragments(),
	}.Build(ctx)
	if err != nil {
		return op.Failed[jsonmodels.Measurement](err, retryable)
	}
	return bodydoc.WithMeta(httpcore.Execute(ctx, s.createB(body), jsonmodels.NewMeasurement), meta)
}

// createWithOptions handles the CreateOptions case with resolver support and property merging
func (s *Service) createWithOptions(ctx context.Context, opts CreateOptions) op.Result[jsonmodels.Measurement] {
	// Resolve the source device and capture metadata
	sourceID := string(opts.Source)
	meta := make(map[string]any)

	if sourceID != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, sourceID, meta)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.Measurement](err)
		}
		sourceID = resolvedID

		// Populate metadata with resolved device information
		meta["id"] = resolvedID
	} else if sourceID != "" {
		// Direct ID provided without resolution
		meta["id"] = sourceID
	}

	// Build base measurement from known fields
	baseMeasurement := map[string]any{
		"source": map[string]any{"id": sourceID},
	}
	if opts.Type != "" {
		baseMeasurement["type"] = opts.Type
	}
	if !opts.Time.IsZero() {
		baseMeasurement["time"] = opts.Time
	}

	// Marshal base measurement to JSON
	baseJSON, err := json.Marshal(baseMeasurement)
	if err != nil {
		return op.Failed[jsonmodels.Measurement](err, false)
	}

	// Deep-merge each custom fragment under its key; later entries win.
	finalJSON, err := model.MergeFragments(baseJSON, opts.allFragments())
	if err != nil {
		return op.Failed[jsonmodels.Measurement](err, false)
	}

	// Create the measurement with the merged JSON and add metadata
	result := httpcore.Execute(ctx, s.createBWithJSON(finalJSON), jsonmodels.NewMeasurement)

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
		SetURL(apiMeasurements)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) createBWithJSON(bodyJSON []byte) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(bodyJSON).
		SetURL(apiMeasurements)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateManyOptions are the options of [Service.CreateMany]. Set Items to
// build the collection from typed measurements, or Body to send a raw
// collection. Setting both fails before the request.
type CreateManyOptions struct {
	// Items are the measurements, each built as [Service.Create] builds its
	// body: Source sets "source.id", Type and Time their keys, each of the
	// Fragments and Values is deep-merged under its key, and a Body of an item is the base
	// the typed fields go over. A Source which is not an id (a name:, ext: or
	// query: reference) is resolved once per distinct reference.
	Items []CreateOptions `url:"-"`

	// Body is the raw collection, {"measurements": [...]}, sent as it is (a
	// map, a json.RawMessage or any value which marshals to it). The device
	// references at "source.id" of its measurements are resolved as for Items.
	Body any `url:"-"`
}

// CreateMany creates multiple measurements in one request. The collection is
// built from opt.Items, or it is the raw opt.Body, {"measurements": [...]}.
// As in Create, a device reference at "source.id" of a measurement that is not
// an id is resolved to the device id first (each reference once). Setting both
// Items and Body is an error and nothing is sent.
//
// Example, with a client and ctx in scope, one request for many readings:
//
//	var items []measurements.CreateOptions
//	for i, value := range []float64{21.5, 22.0, 22.4} {
//		items = append(items, measurements.CreateOptions{
//			Source: "name:myDevice",
//			Type:   "c8y_Temperature",
//			Time:   time.Now().Add(time.Duration(i) * time.Second),
//			Values: []model.MeasurementFragment{
//				model.MeasurementValue("c8y_Temperature", "T", value, "C"),
//			},
//		})
//	}
//	result := client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Items: items})
//
// A failed request carries a [*core.BatchError] (use errors.As). Its Applied
// field says what was written:
//
//   - [core.BatchAppliedNone] (a 422 from the validation) means nothing was
//     written: fix the item at Index and send all of them again.
//   - [core.BatchAppliedPartial] means some items were written. The error names
//     a marker fragment in Marker: the items that carry it were written, so list
//     them by that fragment and send only the others. The live tests did not see
//     a partial measurement collection, so this says what to do if it comes, not
//     that it does.
//   - [core.BatchAppliedUnknown] (a 5xx) means some may have been written: read
//     the measurements back before you send the rest, or you may create
//     duplicates.
//
// For an input larger than one request, see the chunking recipe in the package
// doc.
//
// The name differs from [managedobjects.Service.CreateBulk] on purpose:
// CreateMany writes a collection through the collection endpoint of the
// measurements, and a Bulk method uses a platform bulk endpoint (the bulk
// content type of the managed objects).
func (s *Service) CreateMany(ctx context.Context, opt CreateManyOptions) op.Result[jsonmodels.Measurement] {
	body := opt.Body
	if len(opt.Items) > 0 {
		if opt.Body != nil {
			return httpcore.FailedBefore[jsonmodels.Measurement](errors.New("measurements.CreateMany: set either Items or Body, not both"))
		}
		var err error
		if body, err = itemsBody(opt.Items); err != nil {
			return httpcore.FailedBefore[jsonmodels.Measurement](err)
		}
	}
	body, err := s.resolveListSources(ctx, body)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Measurement](err)
	}
	return httpcore.ExecuteCollection(ctx, s.createListB(body), resultProperty, "", jsonmodels.NewMeasurement)
}

// itemsBody builds the measurement collection of the items. The device
// references stay as given; CreateMany resolves them once per reference.
func itemsBody(items []CreateOptions) (any, error) {
	list := make([]json.RawMessage, len(items))
	for i, item := range items {
		doc, err := bodydoc.Apply(item.Body, []bodydoc.Value{
			{Path: "source.id", Value: item.Source},
			{Path: "type", Value: item.Type},
			{Path: "time", Value: item.Time},
		}, item.allFragments())
		if err != nil {
			return nil, fmt.Errorf("measurements.CreateMany: item %d: %w", i, err)
		}
		switch d := doc.(type) {
		case nil:
			list[i] = json.RawMessage("{}")
		case json.RawMessage:
			list[i] = d
		case []byte:
			// a raw Body of an item without typed fields comes back as it is:
			// it is JSON, not a byte slice to encode
			list[i] = d
		case string:
			list[i] = json.RawMessage(d)
		default:
			if list[i], err = json.Marshal(d); err != nil {
				return nil, fmt.Errorf("measurements.CreateMany: item %d: %w", i, err)
			}
		}
	}
	return map[string]any{resultProperty: list}, nil
}

// resolveListSources resolves the device references of the measurements in a
// measurement collection.
func (s *Service) resolveListSources(ctx context.Context, body any) (any, error) {
	if s.deviceResolver == nil || body == nil {
		return body, nil
	}
	var raw []byte
	switch b := body.(type) {
	case json.RawMessage:
		raw = b
	case []byte:
		raw = b
	case string:
		raw = []byte(b)
	default:
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return body, err
		}
	}
	n := gjson.GetBytes(raw, resultProperty+".#").Int()
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("%s.%d.source.id", resultProperty, i)
	}
	ids := map[string]string{}
	return source.ResolveBodyRefs(ctx, body, func(ctx context.Context, ref string) (string, error) {
		if id, ok := ids[ref]; ok {
			return id, nil
		}
		id, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), ref, nil)
		if err == nil {
			ids[ref] = id
		}
		return id, err
	}, paths...)
}

func (s *Service) createListB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetContentType(types.MimeTypeCumulocityMeasurementCollection).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiMeasurements)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListSeriesOptions are the options of [Service.ListSeries]. The filters and
// the aggregation parameters are sent as the query of the series request.
type ListSeriesOptions struct {
	// Source device to filter measurements by.
	// Use the helpers managedobjects.ByName, ByExternalID, ByQuery and ByID, or pass
	// an id or a resolver form (name:, ext:, query:).
	Source string `url:"source,omitempty"`

	// DateFrom and DateTo bound the time range (inclusive). The platform
	// documents both as required for the series request, so set both. A zero
	// value is not sent at all (it is never sent as 0001-01-01T00:00:00Z), and
	// the platform then applies its own default range or answers with an error.
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	// DateTo is the end of the time range (inclusive). See DateFrom for an
	// unset value.
	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	// AggregationFunction are the functions to compute for each series (min,
	// max, avg, sum, count, stdDevPop and stdDevSamp). When it is empty, the
	// platform returns min and max. The platform documents it for
	// AggregationInterval only (it answers 400 otherwise); one probe got values
	// with AggregationType too, but do not rely on that. Use it with
	// AggregationInterval.
	AggregationFunction []types.MeasurementAggregationFunction `url:"aggregationFunction,omitempty"`

	// AggregationInterval is the size of the time buckets: a number from 1 to
	// 999 and a unit, which is one of s (seconds), m (minutes), h (hours), d
	// (days), w (weeks), M (months), q (quarters) and y (years). For example
	// "1m", "60s", "5m", "1h" and "7d". Any other value, "MINUTELY" included,
	// is answered with 422. Each bucket is keyed by its start in UTC (a "5m"
	// interval gives 15:10 and 15:15, "1h" gives 15:00). When both are set,
	// AggregationInterval wins over AggregationType.
	AggregationInterval string `url:"aggregationInterval,omitempty"`

	// AggregationType is the legacy form of the aggregation: DAILY, HOURLY or
	// MINUTELY (the platform answers 400 for other values). Prefer
	// AggregationInterval, which also ignores this field when both are set.
	AggregationType types.MeasurementAggregationType `url:"aggregationType,omitempty"`

	// Series are the series to return, as "fragment.series" (for example
	// "c8y_Temperature.T").
	Series []string `url:"series,omitempty"`

	// Revert returns the newest values first when true.
	Revert bool `url:"revert,omitempty"`
}

// ListSeries returns measurement series for a given source and variables.
// The response includes helper methods to transform the column-based API data
// into a row-based tabular format that's easier to work with.
//
// The answer has the values keyed by time (the start of each bucket, in UTC),
// one object per requested series, in the order of the series, with the
// min and max of the bucket (or the keys of the AggregationFunction); the unit
// of each series is in the series list. Read one series with
// [jsonmodels.MeasurementSeries.GetValuesForSeriesByName] (a map from the time
// to the values) and all of them as table rows with
// [jsonmodels.MeasurementSeries.ToFlatRows]. GetValuesForSeriesByName takes the
// series name only ("T"), not the "fragment.series" form of
// ListSeriesOptions.Series; with two fragments that have a series of one name
// the first wins, so read the other with GetSeries and GetValuesForSeries.
//
// The Source field supports resolver strings:
//   - "12345" - direct ID
//   - "name:deviceName" - lookup by device name
//   - "ext:c8y_Serial:ABC123" - lookup by external ID
//   - "query:type eq 'c8y_Device'" - lookup by inventory query
func (s *Service) ListSeries(ctx context.Context, opt ListSeriesOptions) op.Result[jsonmodels.MeasurementSeries] {
	var deviceID, deviceName string

	// Resolve Source if it contains a resolver scheme
	if opt.Source != "" && s.deviceResolver != nil {
		resolutionCtx := ctxhelpers.ResolutionContext(ctx)

		meta := make(map[string]any)
		resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.Source, meta)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.MeasurementSeries](err)
		}
		opt.Source = resolvedID
		deviceID = resolvedID

		// Extract device name from metadata if available
		if name, ok := meta["name"].(string); ok {
			deviceName = name
		}
	} else {
		// Direct ID provided
		deviceID = string(opt.Source)
	}

	// Execute request and add device info to result
	result := httpcore.Execute(ctx, s.listSeriesB(opt), jsonmodels.NewMeasurementSeries)
	if result.Err == nil {
		// Populate device info in the measurement series
		result.Data.DeviceID = deviceID
		result.Data.DeviceName = deviceName
	}
	return result
}

func (s *Service) listSeriesB(opt ListSeriesOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiMeasurementsSeries)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// MeasurementStream provides an iterator for realtime measurement subscriptions
type MeasurementStream = stream.Stream[realtime.StreamData[jsonmodels.Measurement]]

// SubscribeStreamOptions filter and limit the stream of SubscribeStream:
// Actions keeps only the messages with one of these realtime actions (for
// example stream.ActionCreate), MaxMessages ends the stream after that many messages. Items
// and Documents both apply them. It is [stream.Options].
type SubscribeStreamOptions = stream.Options

// SubscribeStream subscribes to realtime measurements and returns a typed stream iterator.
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
//	streamResult := client.Measurements.SubscribeStream(ctx, deviceID, measurements.SubscribeStreamOptions{})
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
//	    log.Printf("Measurement %s: %s", item.Action, item.Data.Type())
//	    if item.Data.Type() == "targetType" {
//	        break
//	    }
//	}
//
//	// Err tells why the stream ended (nil after Close)
//	if err := stream.Err(); err != nil {
//	    return err
//	}
func (s *Service) SubscribeStream(ctx context.Context, id string, opt SubscribeStreamOptions) op.Result[*MeasurementStream] {
	// A device reference that is not an id (or "*") is resolved first.
	if id != "" && id != "*" && !source.IsID(id) {
		resolvedID, err := s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), source.ParseRef(id), nil)
		if err != nil {
			return httpcore.FailedBefore[*MeasurementStream](err)
		}
		id = resolvedID
	}
	pattern := realtime.Measurements(id)
	err := s.svc.Realtime().ConnectContext(ctx)
	if err != nil {
		if dry, ok := realtime.DryRunStream[realtime.StreamData[jsonmodels.Measurement]](ctx, s.svc.Realtime(), err, pattern); ok {
			return dry
		}
		return op.Failed[*MeasurementStream](err, false)
	}

	st, err := realtime.NewPatternStream(ctx, s.svc.Realtime(), func(msg *realtime.Message) realtime.StreamData[jsonmodels.Measurement] {
		return realtime.StreamData[jsonmodels.Measurement]{
			Action:  msg.Payload.RealtimeAction,
			Channel: msg.Channel,
			Data:    jsonmodels.NewMeasurement(msg.Payload.Data.Bytes()),
		}
	}, opt, pattern)
	if err != nil {
		return op.Failed[*MeasurementStream](err, realtime.SubscribeRetryable(err))
	}

	return op.OK(st)
}

func init() { servicefactory.Register1(newService) }
