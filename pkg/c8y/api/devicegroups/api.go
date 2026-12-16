// Package devicegroups provides access to Cumulocity device groups. A device
// group is a managed object carrying the c8y_IsDeviceGroup fragment, so this
// service wraps the managed-objects API and scopes reads and name resolution
// to that fragment — a plain managed-object lookup would also match ordinary
// devices.
//
// List and ListAll with an empty ListOptions.Query list only device groups: the
// query is [ScopeToGroups]("") (the c8y_IsDeviceGroup fragment). A query of the
// caller is sent as it is and is not scoped, so add [ScopeToGroups] to it. A
// subgroup made by hand with the type c8y_DeviceSubgroup and without the
// c8y_IsDeviceGroup fragment is not listed by default; to list those, set
// Type to [TypeDeviceSubGroup] with a query of your own, for example
// "$filter=type eq 'c8y_DeviceSubgroup'". Subgroups made by the UI or by
// [Service.Create] have the fragment.
package devicegroups

import (
	"cmp"
	"context"
	"fmt"
	"strconv"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/inventoryfold"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/lookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

const (
	// FragmentIsDeviceGroup marks a managed object as a device group.
	FragmentIsDeviceGroup = "c8y_IsDeviceGroup"
	// TypeDeviceGroup is the type of a root device group.
	TypeDeviceGroup = "c8y_DeviceGroup"
	// TypeDeviceSubGroup is the type of a nested device group (as created by
	// the Cumulocity UI; note the lowercase "g").
	TypeDeviceSubGroup = "c8y_DeviceSubgroup"
)

// GetOptions are the options to get a device group (see managedobjects.GetOptions).
type GetOptions = managedobjects.GetOptions

// CreateOptions are the options to create a device group (see managedobjects.CreateOptions).
type CreateOptions = managedobjects.CreateOptions

// UpdateOptions are the options to update a device group (see managedobjects.UpdateOptions).
type UpdateOptions = managedobjects.UpdateOptions

// DeleteOptions are the options to delete a device group (see managedobjects.DeleteOptions).
type DeleteOptions = managedobjects.DeleteOptions

// Service interacts with device groups.
type Service struct {
	svc            httpcore.Service
	managedObjects *managedobjects.Service
}

// newService creates a device-groups service.
func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:            *s,
		managedObjects: servicefactory.New[*managedobjects.Service](s),
	}
}

// ByID creates a direct-ID reference (no lookup).
func ByID(id string) string { return id }

// ByName creates a reference resolved by group name (wildcards allowed).
// By default (api.NameLookupStrict) a name which matches more than one group fails with an error for which api.IsAmbiguous is true.
// Set ClientOptions.NameLookup or api.WithNameLookup to api.NameLookupFirstMatch to take the first match.
func ByName(name string) string { return "name:" + name }

// ListOptions filters device groups.
//
// Type and FragmentType are folded into the query as conditions: the platform
// ignores them as separate parameters next to a query.
type ListOptions struct {
	Type         string `url:"type,omitempty"`
	FragmentType string `url:"fragmentType,omitempty"`
	// Query is the fully-built inventory query (e.g. from model.InventoryQuery),
	// sent as the query parameter. When it is empty, it is
	// [ScopeToGroups]("") and only device groups are listed. A query of the
	// caller is sent as it is and is not scoped: add [ScopeToGroups] to list
	// only device groups.
	Query string `url:"query,omitempty"`

	managedobjects.GetOptions
	pagination.PaginationOptions
}

// List returns a page of device groups. With an empty opt.Query it lists the
// groups with the c8y_IsDeviceGroup fragment. A query of the caller is passed
// through as it is, except that Type and FragmentType are folded into it, so
// add [ScopeToGroups] to restrict it to device groups.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	opt.Query, opt.Type, opt.FragmentType = inventoryfold.FoldTypeAndFragmentType(cmp.Or(opt.Query, ScopeToGroups("")), opt.Type, opt.FragmentType)
	return httpcore.ExecuteCollection(ctx, s.listB(opt), httpcore.ResultPropertyManagedObjects, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// ListAll returns an iterator over every device group matching opt. By default
// it uses the _id keyset optimisation; set ListOptions.Strategy to override.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	opt.Query = cmp.Or(opt.Query, ScopeToGroups(""))
	return managedobjects.ListAllByCursor(ctx, opt, opt.Strategy, opt.Query, opt.PaginationOptions, func(paging pagination.PaginationOptions, query string) op.Result[jsonmodels.ManagedObject] {
		o := opt
		o.PaginationOptions, o.Query = paging, query
		return s.List(ctx, o)
	})
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	params := httpcore.QueryParameters(opt)
	// Device-group listing always pins withChildren explicitly (v1 behaviour):
	// the embedded GetOptions tag is omitempty, so a false value would otherwise
	// be dropped, but the platform defaults withChildren to true for groups, which
	// is slow. Emit it unconditionally unless the user asked for the children.
	params.Set("withChildren", strconv.FormatBool(opt.WithChildren))
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(params).
		SetURL("/inventory/managedObjects")
	return httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyManagedObjects)
}

// Get returns a device group by reference (id, name:, or query:).
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.ManagedObject] {
	return s.groups().Get(ctx, ref, opt)
}

// Update updates a device group by reference. With only opt.Body set, the request
// body is Body unchanged (see managedobjects.UpdateOptions).
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.groups().Update(ctx, ref, opt)
}

// Delete deletes a device group by reference.
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	return s.groups().Delete(ctx, ref, opt)
}

// Create creates a device group. When body is a map[string]any, the
// c8y_IsDeviceGroup fragment and a default type (c8y_DeviceGroup) are added when
// it does not already set them; other body types (e.g. a raw json.RawMessage
// built by a caller's own template) are passed through unchanged, so the caller
// is responsible for the fragment/type in that case.
//
// The options are those of managedobjects.CreateOptions: Body is the base
// document and Name, Type and Fragments are applied over it.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.groups().Create(ctx, opt, s.createDefaults)
}

// GetOrCreate returns a device group which ref names and creates one from opt, with the
// defaults of [Service.Create], when there is none. The lookup is scoped to
// this kind of resource: "name:" and "query:" references only find a device group,
// so a device or another kind of group with the same name is not returned.
// The result has Meta["found"], and Status Created when it was created.
//
// An "ext:" reference is not supported, as for [Service.Get]. The lookup and the
// create are two requests, so two callers which use the same name at the same
// time can both create one.
//
// Only a not found result creates: any other lookup error (401, 500, a timeout)
// ends the call with that error, and nothing is created. In a dry run the lookup
// and the read of the found object are sent for real; only the create is a
// dry-run request.
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.groups().GetOrCreate(ctx, ref, opt, s.createDefaults)
}

// createDefaults adds the keys of a device group which a created document does not set.
func (s *Service) createDefaults(m map[string]any) {
	lookup.SetDefault(m, FragmentIsDeviceGroup, map[string]any{})
	lookup.SetDefault(m, "type", TypeDeviceGroup)
}

// groups is the shared implementation of Get, Update, Delete and Create.
func (s *Service) groups() lookup.Family {
	return lookup.Family{MO: s.managedObjects, Resolve: s.ResolveID}
}

// ResolveID resolves a device-group reference to an id. A plain string is used
// as-is; "name:<name>" and "query:<q>" are looked up scoped to device groups.
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.lookup().ResolveID(ctx, ref, meta)
}

// lookup describes how the "name:" and "query:" references are looked up.
func (s *Service) lookup() lookup.Scoped[jsonmodels.ManagedObject] {
	return lookup.Scoped[jsonmodels.ManagedObject]{
		NameLookup: s.svc.NameLookup,
		Resource:   "device group",
		NameQuery: func(name string) string {
			return model.NewInventoryQuery().
				HasFragment(FragmentIsDeviceGroup).
				AddFilterEqStr("name", name).
				AddOrderBy("name").
				Build()
		},
		ScopeQuery: ScopeToGroups,
		First: func(ctx context.Context, query string, pageSize int) op.Result[jsonmodels.ManagedObject] {
			opt := ListOptions{Query: query}
			opt.PageSize = pageSize
			return s.List(ctx, opt)
		},
	}
}

// ScopeToGroups builds a query that restricts results to device groups,
// combining the c8y_IsDeviceGroup fragment check with the given raw filter
// expression (not an already-built $filter string). An empty filter yields the
// bare fragment check.
func ScopeToGroups(filter string) string {
	fragment := fmt.Sprintf("has(%s)", FragmentIsDeviceGroup)
	return model.NewInventoryQuery().AddFilterPart(fragment, filter).Build()
}

func init() { servicefactory.Register(newService) }
