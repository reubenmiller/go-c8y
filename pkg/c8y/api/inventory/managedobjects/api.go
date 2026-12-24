package managedobjects

import (
	"context"
	"strconv"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childdevices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/inventoryfold"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"resty.dev/v3"
)

var apiManagedObjects = "/inventory/managedObjects"
var apiManagedObjectsCount = "/inventory/managedObjects/count"
var apiManagedObject = "/inventory/managedObjects/{id}"
var apiManagedObjectSupportedMeasurements = "/inventory/managedObjects/{id}/supportedMeasurements"
var apiManagedObjectSupportedSeries = "/inventory/managedObjects/{id}/supportedSeries"
var apiManagedObjectAvailability = "/inventory/managedObjects/{id}/availability"
var apiManagedObjectUser = "/inventory/managedObjects/{id}/user"

const paramID = "id"

const resultProperty = "managedObjects"

func newService(s *httpcore.Service) *Service {
	service := &Service{
		svc:             *s,
		identityService: servicefactory.New[*identity.Service](s),
		binariesService: servicefactory.New[*binaries.Service](s),
		ChildAdditions:  servicefactory.New[*childadditions.Service](s),
		ChildAssets:     servicefactory.New[*childassets.Service](s),
		ChildDevices:    servicefactory.New[*childdevices.Service](s),
	}

	// Setup lookup functions for resolvers
	service.lookupByExternalID = func(ctx context.Context, typ, extID string) (string, map[string]any, error) {
		result := service.identityService.Get(ctx, typ, extID, identity.GetOptions{})
		if result.Err != nil {
			return "", nil, result.Err
		}
		return result.Data.ManagedObjectID(), map[string]any{
			"externalType": typ,
			"externalID":   extID,
		}, nil
	}

	service.lookupByName = func(ctx context.Context, name string) (string, map[string]any, error) {
		opts := ListOptions{}
		opts.PageSize = namelookup.PageSize(ctx, service.svc.NameLookup)
		opts.Query = model.NewInventoryQuery().
			AddFilterEqStr("name", name).
			AddOrderBy("name").
			AddOrderBy("creationTime").
			Build()

		result := service.List(ctx, opts)
		if result.Err != nil {
			return "", nil, result.Err
		}

		id, err := namelookup.First(ctx, service.svc.NameLookup, "managed object", name, result.Data.Iter())
		if err != nil {
			return "", nil, err
		}
		if id != "" {
			// The first item of the page, for the name and the owner.
			for item := range result.Data.Iter() {
				obj := jsonmodels.NewManagedObject(item.Bytes())
				return id, map[string]any{
					"id":    obj.ID(),
					"name":  obj.Name(),
					"owner": obj.Owner(),
				}, nil
			}
		}

		return "", nil, core.NewNameNotFoundError("managed object", name, "managed object not found with name: %s", name)
	}

	// lookupByDeviceName is lookupByName limited to devices
	service.lookupByDeviceName = func(ctx context.Context, name string) (string, map[string]any, error) {
		opts := ListOptions{}
		opts.PageSize = namelookup.PageSize(ctx, service.svc.NameLookup)
		opts.Query = model.NewInventoryQuery().
			AddFilterEqStr("name", name).
			HasFragment("c8y_IsDevice").
			AddOrderBy("name").
			AddOrderBy("creationTime").
			Build()

		result := service.List(ctx, opts)
		if result.Err != nil {
			return "", nil, result.Err
		}

		id, err := namelookup.First(ctx, service.svc.NameLookup, "device", name, result.Data.Iter())
		if err != nil {
			return "", nil, err
		}
		if id != "" {
			return id, map[string]any{"id": id}, nil
		}

		return "", nil, core.NewNameNotFoundError("managed object", name, "device not found with name: %s", name)
	}

	service.lookupByQuery = func(ctx context.Context, query string) (string, map[string]any, error) {
		ctx = namelookup.Strict(ctx)
		opts := ListOptions{}
		opts.PageSize = namelookup.PageSize(ctx, service.svc.NameLookup)
		opts.Query = query

		result := service.List(ctx, opts)
		if result.Err != nil {
			return "", nil, result.Err
		}

		id, err := namelookup.First(ctx, service.svc.NameLookup, "managed object", query, result.Data.Iter())
		if err != nil {
			return "", nil, err
		}
		if id != "" {
			return id, map[string]any{"query": query}, nil
		}

		return "", nil, core.ErrNotFound("managed object not found with query: %s", query)
	}

	service.resolvers = service.newResolvers()

	return service
}

// Service inventory api to interact with managed objects
type Service struct {
	svc             httpcore.Service
	identityService *identity.Service
	binariesService *binaries.Service
	ChildAdditions  *childadditions.Service
	ChildAssets     *childassets.Service
	ChildDevices    *childdevices.Service

	// Resolver lookup functions
	lookupByExternalID func(ctx context.Context, typ, extID string) (string, map[string]any, error)
	lookupByName       func(ctx context.Context, name string) (string, map[string]any, error)
	lookupByQuery      func(ctx context.Context, query string) (string, map[string]any, error)
	lookupByDeviceName func(ctx context.Context, name string) (string, map[string]any, error)
	resolvers          *source.Registry
}

// ListOptions filter managed object
type ListOptions struct {
	// Type filters by managed object type. With Query or DeviceQuery it is
	// folded into the query as "(type eq '<Type>')": the platform ignores the
	// type parameter when a query is sent.
	Type string `url:"type,omitempty"`

	// FragmentType filters by fragment. With Query or DeviceQuery it is folded
	// into the query as "has(<FragmentType>)" (ignored by the platform
	// otherwise).
	FragmentType string `url:"fragmentType,omitempty"`

	// Text is a full-text search. The platform applies it together with a
	// query.
	Text string `url:"text,omitempty"`

	// Owner filters by owner. With Query or DeviceQuery it is folded into the
	// query as "(owner eq '<Owner>')": the platform ignores the owner parameter
	// when a query is sent.
	Owner string `url:"owner,omitempty"`

	// OnlyRoots returns only managed objects without a parent. The platform
	// applies it together with a query.
	OnlyRoots bool `url:"onlyRoots,omitempty"`

	// ChildAdditionID lists the managed objects that have the given child addition.
	// The platform ignores it when a query is sent and the query language has
	// no condition for it (measured by TestLive_InventoryQueryMatrix), so List
	// and Count fail with Query or DeviceQuery set.
	ChildAdditionID string `url:"childAdditionId,omitempty"`

	// ChildAssetID lists the managed objects that have the given child asset.
	// The platform ignores it when a query is sent and the query language has
	// no condition for it (measured by TestLive_InventoryQueryMatrix), so List
	// and Count fail with Query or DeviceQuery set.
	ChildAssetID string `url:"childAssetId,omitempty"`

	// ChildDeviceID lists the managed objects that have the given child device.
	// The platform ignores it when a query is sent and the query language has
	// no condition for it, so List and Count fail with Query or DeviceQuery set.
	ChildDeviceID string `url:"childDeviceId,omitempty"`

	// IDs is a read-only collection of managed objects fetched for a given list
	// of ids, for example "?ids=41,43,68". The platform ignores it when a query
	// is sent, so List and Count fail with Query or DeviceQuery set.
	IDs []string `url:"ids,omitempty,comma"`

	// Query is the inventory query ("query").
	Query string `url:"query,omitempty"`

	// DeviceQuery is the device query ("q").
	DeviceQuery string `url:"q,omitempty"`

	GetOptions

	// Pagination options
	pagination.PaginationOptions
}

// withQueryFilters prepares opt for a request. When a query (Query or
// DeviceQuery) is set, the platform ignores Type, FragmentType and Owner as
// separate parameters, so they are folded into each query that is set; IDs,
// ChildDeviceID, ChildAdditionID and ChildAssetID cannot be expressed in the
// query (the live matrix measured them as ignored, and no query condition on
// the child references selects the parent) and are rejected. Without a
// query the options are returned unchanged. No request is made on error.
func (opt ListOptions) withQueryFilters() (ListOptions, error) {
	if opt.Query == "" && opt.DeviceQuery == "" {
		return opt, nil
	}
	field := "Query"
	switch {
	case opt.Query != "" && opt.DeviceQuery != "":
		field = "Query and DeviceQuery"
	case opt.DeviceQuery != "":
		field = "DeviceQuery"
	}
	if err := inventoryfold.Reject(field,
		inventoryfold.Unsupported{Field: "IDs", Set: len(opt.IDs) > 0},
		inventoryfold.Unsupported{Field: "ChildDeviceID", Set: opt.ChildDeviceID != ""},
		inventoryfold.Unsupported{Field: "ChildAdditionID", Set: opt.ChildAdditionID != ""},
		inventoryfold.Unsupported{Field: "ChildAssetID", Set: opt.ChildAssetID != ""},
	); err != nil {
		return opt, err
	}
	f := inventoryfold.Filters{Type: opt.Type, FragmentType: opt.FragmentType, Owner: opt.Owner}
	if f.Any() {
		if opt.Query != "" {
			opt.Query = inventoryfold.Fold(opt.Query, f)
		}
		if opt.DeviceQuery != "" {
			opt.DeviceQuery = inventoryfold.Fold(opt.DeviceQuery, f)
		}
		opt.Type, opt.FragmentType, opt.Owner = "", "", ""
	}
	return opt, nil
}

// List managed objects
func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiManagedObjects)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options of Get: what to return besides the managed object
// itself (its parents, its children, the number of children, the latest values
// and the groups it belongs to).
type GetOptions struct {
	WithParents       bool `url:"withParents,omitempty"`
	WithChildren      bool `url:"withChildren,omitempty"`
	WithChildrenCount bool `url:"withChildrenCount,omitempty"`
	SkipChildrenNames bool `url:"skipChildrenNames,omitempty"`
	WithLatestValues  bool `url:"withLatestValues,omitempty"`
	// WithGroups returns the groups the managed object belongs to (sets
	// assetParents); used by the device-group list/get commands.
	WithGroups bool `url:"withGroups,omitempty"`
}

// parseCount parses the bare-integer body returned by the count endpoint.
func parseCount(b []byte) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	return n
}

// Count the managed objects matching the filter
func (s *Service) countB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiManagedObjectsCount)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Create a managed object
func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjects)
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func (s *Service) createBulkB(managedObjects []any) *httpcore.TryRequest {
	body := make(map[string]any, 0)
	body[resultProperty] = managedObjects
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeManagedObjectCollection).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjects)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// Get a managed object
func (s *Service) getB(ID string, opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Update a managed object
func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, ID).
		SetBody(body).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) updateBulkB(managedObjects []any) *httpcore.TryRequest {
	body := make(map[string]any, 0)
	body[resultProperty] = managedObjects
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeManagedObjectCollection).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjects)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListSupportedMeasurementsOptions are the options of [Service.ListSupportedMeasurements]. It has no fields yet.
type ListSupportedMeasurementsOptions struct{}

// ListSupportedMeasurements returns the supported measurement types of a managed object
func (s *Service) ListSupportedMeasurements(ctx context.Context, id string, opt ListSupportedMeasurementsOptions) op.Result[jsonmodels.SupportedMeasurements] {
	return httpcore.Execute(ctx, s.listSupportedMeasurementsB(id), jsonmodels.NewSupportedMeasurements)
}

func (s *Service) listSupportedMeasurementsB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjectSupportedMeasurements)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListSupportedSeriesOptions are the options of [Service.ListSupportedSeries]. It has no fields yet.
type ListSupportedSeriesOptions struct{}

// ListSupportedSeries returns the supported measurement series of a managed object
func (s *Service) ListSupportedSeries(ctx context.Context, id string, opt ListSupportedSeriesOptions) op.Result[jsonmodels.SupportedSeries] {
	return httpcore.Execute(ctx, s.listSupportedSeriesB(id), jsonmodels.NewSupportedSeries)
}
func (s *Service) listSupportedSeriesB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjectSupportedSeries)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetAvailabilityOptions are the options of [Service.GetAvailability]. It has no fields yet.
type GetAvailabilityOptions struct{}

// GetAvailability retrieves the date when a managed object last sent a message to Cumulocity.
func (s *Service) GetAvailability(ctx context.Context, id string, opt GetAvailabilityOptions) op.Result[jsonmodels.ManagedObjectAvailability] {
	return httpcore.Execute(ctx, s.getAvailabilityB(id), jsonmodels.NewManagedObjectAvailability)
}

func (s *Service) getAvailabilityB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjectAvailability)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetUserOptions are the options of [Service.GetUser]. It has no fields yet.
type GetUserOptions struct{}

// GetUser retrieves the device owner's username and enabled state for a managed object.
func (s *Service) GetUser(ctx context.Context, id string, opt GetUserOptions) op.Result[jsonmodels.ManagedObjectUser] {
	return httpcore.Execute(ctx, s.getUserB(id), jsonmodels.NewManagedObjectUser)
}

func (s *Service) getUserB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjectUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateUserOptions are the options of [Service.UpdateUser].
type UpdateUserOptions struct {
	// Body is the request body, sent as it is: a map, a json.RawMessage or any
	// value which marshals to a JSON object (for example {"enabled": false}).
	Body any `url:"-"`
}

// UpdateUser updates the device owner's enabled state for a managed object
// with opt.Body.
func (s *Service) UpdateUser(ctx context.Context, id string, opt UpdateUserOptions) op.Result[jsonmodels.ManagedObjectUser] {
	return httpcore.Execute(ctx, s.updateUserB(id, opt.Body), jsonmodels.NewManagedObjectUser)
}

func (s *Service) updateUserB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, ID).
		SetBody(body).
		SetHeader("Content-Type", "application/vnd.com.nsn.cumulocity.managedobjectuser+json").
		SetHeader("Accept", "application/vnd.com.nsn.cumulocity.managedobjectuser+json").
		SetURL(apiManagedObjectUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions options to delete a managed object
type DeleteOptions struct {
	// When set to true and the managed object is a device or group, all the hierarchy will be deleted
	Cascade bool `url:"cascade,omitempty"`

	// When set to true all the hierarchy will be deleted without checking the type of managed object. It takes precedence over the parameter cascade.
	// A pointer so an explicit value (including false) is always sent, while a nil leaves the parameter off entirely — callers that drive it from a
	// flag (default true) send true/false; callers that don't set it (e.g. agents/smartgroups/devicegroups/devices delete) omit it, matching v1.
	ForceCascade *bool `url:"forceCascade,omitempty"`

	// When set to true and the managed object is a device, it deletes the associated device user (credentials)
	WithDeviceUser bool `url:"withDeviceUser,omitempty"`
}

// Delete a managed object
func (s *Service) deleteB(ID string, opt DeleteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ResolveID resolves an ID string that may contain a resolver scheme.
// If meta is not nil, it will be populated with metadata about the resolution (e.g., name, type, etc.).
// Examples:
//   - "12345" -> "12345" (plain ID, meta: {"source": "direct-id", ...})
//   - "name:device01" -> "<id>" (meta: {"name": "device01", "resolver": "name:device01", ...})
//   - "ext:c8y_Serial:ABC123" -> "<id>" (meta: {"externalType": "c8y_Serial", "externalID": "ABC123", ...})
//   - "query:name eq 'device01'" -> "<id>" (meta: {"query": "...", ...})
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolvers.Resolve(ctx, ref, meta)
}

// RegisterResolver allows registering custom ID resolvers for use with ResolveID
// Example: RegisterResolver("custom", myResolver)
// Then use: ResolveID(ctx, "custom:value")
func (s *Service) RegisterResolver(scheme string, resolver source.Resolver) {
	s.resolvers.Register(scheme, resolver)
}

// ByID creates a direct ID reference string (no lookup needed).
// Returns: "12345" or "id:12345"
// Example: service.Get(ctx, service.ByID("12345"), opts)
func (s *Service) ByID(id string) string {
	return id
}

// ByExternalID creates an external ID reference string.
// Returns: "ext:type:externalID"
// Example: service.Get(ctx, service.ByExternalID("c8y_Serial", "ABC123"), opts)
func (s *Service) ByExternalID(typ, externalID string) string {
	return externalIDResolver{
		Type:       typ,
		ExternalID: externalID,
	}.String()
}

// ByName creates a name-based lookup reference string.
// Supports wildcard patterns using "*".
// Returns: "name:deviceName"
// Example: service.Get(ctx, service.ByName("MyDevice"), opts)
func (s *Service) ByName(name string) string {
	return nameResolver{
		Name: name,
	}.String()
}

// ByQuery creates a query-based lookup reference string.
// The query should return exactly one result.
// Returns: "query:..."
// Example: service.Get(ctx, service.ByQuery("type eq 'c8y_Device'"), opts)
func (s *Service) ByQuery(query string) string {
	return queryResolver{
		Query: query,
	}.String()
}

// ManagedObjectStream provides an iterator for realtime managed object subscriptions
type ManagedObjectStream = stream.Stream[realtime.StreamData[jsonmodels.ManagedObject]]

// SubscribeStreamOptions filter and limit the stream of SubscribeStream:
// Actions keeps only the messages with one of these realtime actions (for
// example stream.ActionCreate), MaxMessages ends the stream after that many messages. Items
// and Documents both apply them. It is [stream.Options].
type SubscribeStreamOptions = stream.Options

// SubscribeStream subscribes to realtime managed objects and returns a typed stream iterator.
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
//	streamResult := client.ManagedObjects.SubscribeStream(ctx, deviceID, managedobjects.SubscribeStreamOptions{})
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
//	    log.Printf("ManagedObject %s: %s (%s)", item.Action, item.Data.Name(), item.Data.ID())
//	    if item.Data.Type() == "c8y_Device" {
//	        break
//	    }
//	}
//
//	// Err tells why the stream ended (nil after Close)
//	if err := stream.Err(); err != nil {
//	    return err
//	}
func (s *Service) SubscribeStream(ctx context.Context, id string, opt SubscribeStreamOptions) op.Result[*ManagedObjectStream] {
	// A device reference that is not an id (or "*") is resolved first.
	if id != "" && id != "*" && !source.IsID(id) {
		resolvedID, err := s.ResolveID(ctxhelpers.ResolutionContext(ctx), source.ParseRef(id), nil)
		if err != nil {
			return httpcore.FailedBefore[*ManagedObjectStream](err)
		}
		id = resolvedID
	}
	pattern := realtime.ManagedObjects(id)
	err := s.svc.Realtime().ConnectContext(ctx)
	if err != nil {
		if dry, ok := realtime.DryRunStream[realtime.StreamData[jsonmodels.ManagedObject]](ctx, s.svc.Realtime(), err, pattern); ok {
			return dry
		}
		return op.Failed[*ManagedObjectStream](err, false)
	}

	st, err := realtime.NewPatternStream(ctx, s.svc.Realtime(), func(msg *realtime.Message) realtime.StreamData[jsonmodels.ManagedObject] {
		return realtime.StreamData[jsonmodels.ManagedObject]{
			Action:  msg.Payload.RealtimeAction,
			Channel: msg.Channel,
			Data:    jsonmodels.NewManagedObject(msg.Payload.Data.Bytes()),
		}
	}, opt, pattern)
	if err != nil {
		return op.Failed[*ManagedObjectStream](err, realtime.SubscribeRetryable(err))
	}

	return op.OK(st)
}

func init() { servicefactory.Register(newService) }
