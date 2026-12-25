package devices

import (
	"context"
	"slices"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/enrollment"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childdevices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/inventoryfold"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/lookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

// FragmentIsDevice marks a managed object as a device.
const FragmentIsDevice = "c8y_IsDevice"

var apiDeviceControlAccessToken = "/devicecontrol/deviceAccessToken"

func newService(s *httpcore.Service) *Service {
	return newServiceWithManagedObjects(s, servicefactory.New[*managedobjects.Service](s))
}

// newServiceWithManagedObjects creates the service on top of an existing
// managed objects service, so that resolvers registered on it (e.g.
// Client.ManagedObjects) apply to the devices service too.
func newServiceWithManagedObjects(s *httpcore.Service, mos *managedobjects.Service) *Service {
	return &Service{
		svc:            *s,
		Enrollment:     servicefactory.New[*enrollment.Service](s),
		Registration:   servicefactory.New[*registration.Service](s),
		ChildAdditions: mos.ChildAdditions,
		ChildAssets:    mos.ChildAssets,
		ChildDevices:   mos.ChildDevices,
		managedObjects: mos,
	}
}

// Service inventory api to interact with managed objects
// type Service httpcore.Service
type Service struct {
	svc            httpcore.Service
	Enrollment     *enrollment.Service
	Registration   *registration.Service
	ChildAdditions *childadditions.Service
	ChildAssets    *childassets.Service
	ChildDevices   *childdevices.Service

	managedObjects *managedobjects.Service
}

// ResolveID returns the id of a device reference. It reads the same references
// as ManagedObjects.ResolveID, but a name ("name:x", or a value without a
// scheme), an external id and a query only match a device (see
// managedobjects.ByDeviceName, ByDeviceExternalID and ByDeviceQuery). If meta is
// not nil, it gets the metadata of the lookup.
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.managedObjects.ResolveID(ctx, deviceRef(ref), meta)
}

// deviceRef limits a name, an external id and a query to devices.
func deviceRef(ref string) string {
	ref = source.ParseRef(ref)
	switch scheme, value, _ := strings.Cut(ref, ":"); scheme {
	case "name":
		ref = managedobjects.ByDeviceName(value)
	case "ext":
		ref = managedobjects.SchemeDeviceExternalID + ":" + value
	case "query":
		ref = managedobjects.ByDeviceQuery(value)
	}
	return ref
}

// ListOptions filter managed object
type ListOptions struct {
	// Type filters by managed object type. The platform ignores the type
	// parameter when q is set, so List folds it into the query as
	// "(type eq '<Type>')".
	Type string `url:"type,omitempty"`

	// FragmentType filters by fragment. List folds it into the query as
	// "has(<FragmentType>)" (the platform ignores the parameter when q is set).
	FragmentType string `url:"fragmentType,omitempty"`

	// Text is a full-text search, sent as the text parameter next to q. The
	// platform applies it together with q (checked by
	// TestLive_InventoryQueryMatrix); it depends on the full-text index, which
	// is asynchronous, so a device created a moment ago may not be found yet.
	Text string `url:"text,omitempty"`

	// IDs is a read-only collection of managed objects fetched for a given list
	// of ids, for example "?ids=41,43,68". List always sends q and the platform
	// ignores ids next to it, so List and ListAll fail when IDs is set: use
	// ManagedObjects.List with IDs for that.
	IDs []string `url:"ids,omitempty"`

	// Query is the device query ("q"): the platform adds the device criterion
	// (fragmentType c8y_IsDevice) to it, so that only devices are returned. It
	// is sent as it is. When it is empty, List and ListAll send
	// "$filter=(has(c8y_IsDevice))" instead of an empty "q".
	Query string `url:"q"`

	managedobjects.GetOptions

	// Pagination options
	pagination.PaginationOptions
}

// emptyQuery is the device query which List and ListAll send when
// ListOptions.Query is empty: an empty "q" has no defined meaning.
var emptyQuery = "$filter=(has(" + FragmentIsDevice + "))"

// List devices. The Data of the result is the page as a JSON array: read it
// with Items() or Collect(), or use ListAll for every page. With an empty
// opt.Query the request has q=$filter=(has(c8y_IsDevice)), never an empty q.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	if err := rejectIDs(opt); err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	return httpcore.ExecuteCollection(ctx, s.listB(opt), httpcore.ResultPropertyManagedObjects, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// rejectIDs fails a list with IDs: List always sends a query and the platform
// ignores ids next to it.
func rejectIDs(opt ListOptions) error {
	return inventoryfold.Reject("Query", inventoryfold.Unsupported{Field: "IDs", Set: len(opt.IDs) > 0})
}

// ListAll returns an iterator for all devices. By default it uses the _id
// keyset optimisation; set ListOptions.Strategy to override.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	return managedobjects.ListAllByCursor(ctx, opt, opt.Strategy, opt.Query, opt.PaginationOptions, func(paging pagination.PaginationOptions, query string) op.Result[jsonmodels.ManagedObject] {
		o := opt
		o.PaginationOptions, o.Query = paging, query
		return s.List(ctx, o)
	})
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	// the platform ignores type and fragmentType when q is set (checked by
	// TestLive_DevicesList_QueryCombinedWithFilters), so they go into q
	opt.Query = inventoryfold.Fold(opt.Query, inventoryfold.Filters{Type: opt.Type, FragmentType: opt.FragmentType})
	opt.Type, opt.FragmentType = "", ""
	if opt.Query == "" {
		opt.Query = emptyQuery
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL("/inventory/managedObjects")
	return httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyManagedObjects)
}

// FindOptions filter devices
type FindOptions struct {
	// Type filters by managed object type. With a Query it is folded into the
	// query as "(type eq '<Type>')", because the platform ignores the type
	// parameter when query is set.
	Type string `url:"type,omitempty"`

	// FragmentType filters by fragment. With a Query it is folded into the
	// query as "has(<FragmentType>)".
	FragmentType string `url:"fragmentType,omitempty"`

	// IDs is a read-only collection of managed objects fetched for a given list
	// of ids, for example "?ids=41,43,68". The platform ignores ids when query
	// is set, so Find fails when IDs and Query are both set, without a request.
	// Without a Query it is sent as it is.
	IDs []string `url:"ids,omitempty"`

	// Query is the inventory query ("query"). It is sent as it is, except that
	// Type and FragmentType are folded into it.
	Query string `url:"query,omitempty"`

	managedobjects.GetOptions

	// Pagination options
	pagination.PaginationOptions
}

// Find managed objects. With a Query, Type and FragmentType are folded into it
// (the platform ignores them as separate parameters then) and IDs makes the
// call fail before any request. Without a Query the options are sent as they
// are.
func (s *Service) Find(ctx context.Context, opt FindOptions) op.Result[jsonmodels.ManagedObject] {
	if err := inventoryfold.Reject("Query", inventoryfold.Unsupported{Field: "IDs", Set: opt.Query != "" && len(opt.IDs) > 0}); err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	return httpcore.ExecuteCollection(ctx, s.findB(opt), httpcore.ResultPropertyManagedObjects, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

func (s *Service) findB(opt FindOptions) *httpcore.TryRequest {
	opt.Query, opt.Type, opt.FragmentType = inventoryfold.FoldTypeAndFragmentType(opt.Query, opt.Type, opt.FragmentType)
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL("/inventory/managedObjects")
	return httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyManagedObjects)
}

// CreateOptions are the options to create a device. It is
// managedobjects.CreateOptions: Name and Type set their keys, Fragments are
// merged under their keys, and Body is the base document which the other
// fields are applied over. Service.GetOrCreate adds the c8y_IsDevice fragment.
type CreateOptions = managedobjects.CreateOptions

// GetOptions are the options to get a device. It is managedobjects.GetOptions:
// WithParents, WithChildren, WithChildrenCount, SkipChildrenNames,
// WithLatestValues and WithGroups say what to return besides the device.
type GetOptions = managedobjects.GetOptions

// UpdateOptions are the options to update a device. It is
// managedobjects.UpdateOptions: only the fields which are set (Name, Type,
// Fragments, and the keys of Body) are changed.
type UpdateOptions = managedobjects.UpdateOptions

// UpsertOptions are the options to create or update a device: those of
// managedobjects.UpsertOptions.
type UpsertOptions = managedobjects.UpsertOptions

// DeleteOptions are the options to delete a device. It is
// managedobjects.DeleteOptions: Cascade deletes the hierarchy of the device,
// ForceCascade does so without checking the type, and WithDeviceUser deletes
// the credentials of the device too.
type DeleteOptions = managedobjects.DeleteOptions

// Create creates a device. It adds the marker c8y_IsDevice: {} to a map body and
// to the typed fields (Name, Type, Fragments), when they do not set it, as
// Service.GetOrCreate does; a managed object without the marker is not a device
// in the platform. A raw body (json.RawMessage, []byte, string, io.Reader) is
// sent unchanged, so the caller adds the marker. The map of the caller is not
// modified.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return lookup.Family{MO: s.managedObjects}.Create(ctx, opt, createDefaults)
}

// createDefaults adds the keys of a device which a created document does not
// set.
func createDefaults(m map[string]any) {
	lookup.SetDefault(m, FragmentIsDevice, map[string]any{})
}

// Get retrieves a device by reference (an id, or a resolver form such as
// name: or ext:).
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.ManagedObject] {
	return s.managedObjects.Get(ctx, ref, opt)
}

// Update updates a device by reference. With only opt.Body set, the request
// body is Body unchanged (see managedobjects.UpdateOptions).
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.managedObjects.Update(ctx, ref, opt)
}

// Delete deletes a device by reference.
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	return s.managedObjects.Delete(ctx, ref, opt)
}

// GetOrCreate returns the device which ref names and creates it from opt when
// there is none. It works like managedobjects.GetOrCreate (see there for the
// reference forms), and a device which is created gets the c8y_IsDevice
// fragment.
//
// The result has Status [op.StatusCreated] when it created the object and
// [op.StatusOK] when it found one, and Meta["found"] is a bool (true when it
// found one).
//
// Only a not found result creates: any other lookup error (401, 500, a timeout)
// ends the call with that error, and nothing is created. In a dry run the lookup
// and the read of the found object are sent for real; the create is not sent,
// and its result has ID() == core.DryRunID, so test Result.DryRun before you
// use the id.
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	opt.Fragments = append(slices.Clone(opt.Fragments), model.Frag(FragmentIsDevice, map[string]any{}))
	return s.managedObjects.GetOrCreate(ctx, ref, opt)
}

// Upsert updates the device which ref names, and creates it when there is none.
// It works like managedobjects.Upsert (see there for the references and the
// states of the result), with these differences: the reference only matches a
// device, and a device which is created gets the c8y_IsDevice fragment. An
// external id of another kind of object is an error ([core.ErrWrongKind]).
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.ManagedObject] {
	opt.CreateFragments = append([]model.Fragment{model.Frag(FragmentIsDevice, map[string]any{})}, opt.CreateFragments...)
	return s.managedObjects.Upsert(ctx, deviceRef(ref), opt)
}

// ListSupportedMeasurementsOptions are the options of [Service.ListSupportedMeasurements].
// It has no fields yet.
type ListSupportedMeasurementsOptions struct{}

// ListSupportedMeasurements gets supported measurement types for a device
func (s *Service) ListSupportedMeasurements(ctx context.Context, id string, opt ListSupportedMeasurementsOptions) op.Result[jsonmodels.SupportedMeasurements] {
	return s.managedObjects.ListSupportedMeasurements(ctx, id, managedobjects.ListSupportedMeasurementsOptions{})
}

// ListSupportedSeriesOptions are the options of [Service.ListSupportedSeries].
// It has no fields yet.
type ListSupportedSeriesOptions struct{}

// ListSupportedSeries gets supported series for a device
func (s *Service) ListSupportedSeries(ctx context.Context, id string, opt ListSupportedSeriesOptions) op.Result[jsonmodels.SupportedSeries] {
	return s.managedObjects.ListSupportedSeries(ctx, id, managedobjects.ListSupportedSeriesOptions{})
}

func init() { servicefactory.Register(newService) }

func init() { servicefactory.Register1(newServiceWithManagedObjects) }
