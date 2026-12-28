// Package deviceprofiles provides access to Cumulocity device profiles. A device
// profile is a managed object of type c8y_Profile carrying the c8y_DeviceProfile
// and c8y_Filter fragments, so this service wraps the managed-objects API and
// scopes reads and name resolution to that type — a plain managed-object lookup
// would also match ordinary devices.
//
// List and ListAll with an empty ListOptions.Query list only device profiles:
// the query is [ScopeToDeviceProfiles]("") (the type c8y_Profile). A query of
// the caller is sent as it is and is not scoped, so add [ScopeToDeviceProfiles]
// to it.
package deviceprofiles

import (
	"cmp"
	"context"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/inventoryfold"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/lookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refkind"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

const (
	// TypeProfile is the type of a device profile managed object.
	TypeProfile = "c8y_Profile"
	// FragmentDeviceProfile holds the device profile definition.
	FragmentDeviceProfile = "c8y_DeviceProfile"
	// FragmentFilter restricts which devices a profile may be applied to.
	FragmentFilter = "c8y_Filter"
)

// GetOptions are the options to get a device profile (see managedobjects.GetOptions).
type GetOptions = managedobjects.GetOptions

// CreateOptions are the options to create a device profile (see managedobjects.CreateOptions).
type CreateOptions = managedobjects.CreateOptions

// UpdateOptions are the options to update a device profile (see managedobjects.UpdateOptions).
type UpdateOptions = managedobjects.UpdateOptions

// UpsertOptions are the options to create or update a device profile (see managedobjects.UpsertOptions).
type UpsertOptions = managedobjects.UpsertOptions

// DeleteOptions are the options to delete a device profile (see managedobjects.DeleteOptions).
type DeleteOptions = managedobjects.DeleteOptions

// kind is a managed object which is a device profile.
var kind = refkind.HasType("device profile", TypeProfile)

// Service interacts with device profiles.
type Service struct {
	svc            httpcore.Service
	managedObjects *managedobjects.Service
}

// newService creates a device-profiles service.
func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:            *s,
		managedObjects: servicefactory.New[*managedobjects.Service](s),
	}
}

// ByID creates a direct-ID reference (no lookup).
func ByID(id string) string { return id }

// ByName creates a reference resolved by device-profile name (wildcards allowed).
// By default (api.NameLookupStrict) a name which matches more than one profile fails with an error for which api.IsAmbiguous is true.
// Set ClientOptions.NameLookup or api.WithNameLookup to api.NameLookupFirstMatch to take the first match.
func ByName(name string) string { return "name:" + name }

// ListOptions filters device profiles. The Query field is the fully-built q
// expression (e.g. from model.InventoryQuery). An empty Query lists only device
// profiles ([ScopeToDeviceProfiles]("")); a query of the caller is not scoped.
//
// With a Query, Type and FragmentType are folded into it as conditions: the
// platform ignores them as separate parameters then.
type ListOptions struct {
	Type         string `url:"type,omitempty"`
	FragmentType string `url:"fragmentType,omitempty"`
	// Query empty: only device profiles. A query of the caller is sent as it is.
	Query string `url:"query,omitempty"`

	managedobjects.GetOptions
	pagination.PaginationOptions
}

// List returns a page of device profiles. An empty opt.Query lists the objects
// of type c8y_Profile; a query of the caller is sent as it is.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	opt.Query, opt.Type, opt.FragmentType = inventoryfold.FoldTypeAndFragmentType(cmp.Or(opt.Query, ScopeToDeviceProfiles("")), opt.Type, opt.FragmentType)
	return httpcore.ExecuteCollection(ctx, s.listB(opt), httpcore.ResultPropertyManagedObjects, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// ListAll returns an iterator over every device profile matching opt. By
// default it uses the _id keyset optimisation; set ListOptions.Strategy to
// override.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	opt.Query = cmp.Or(opt.Query, ScopeToDeviceProfiles(""))
	return managedobjects.ListAllByCursor(ctx, opt, opt.Strategy, opt.Query, opt.PaginationOptions, func(paging pagination.PaginationOptions, query string) op.Result[jsonmodels.ManagedObject] {
		o := opt
		o.PaginationOptions, o.Query = paging, query
		return s.List(ctx, o)
	})
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL("/inventory/managedObjects")
	return httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyManagedObjects)
}

// Get returns a device profile by reference (id, name:, or query:).
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.ManagedObject] {
	return s.profiles().Get(ctx, ref, opt)
}

// Update updates a device profile by reference. With only opt.Body set, the request
// body is Body unchanged (see managedobjects.UpdateOptions).
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.profiles().Update(ctx, ref, opt)
}

// Delete deletes a device profile by reference.
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	return s.profiles().Delete(ctx, ref, opt)
}

// Create creates a device-profile managed object. The c8y_Profile type and the
// c8y_DeviceProfile / c8y_Filter fragments are added when the body (a map) does
// not already set them; other body shapes are passed through unchanged (the
// caller is responsible for including them).
//
// The options are those of managedobjects.CreateOptions: Body is the base
// document and Name, Type and Fragments are applied over it.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.profiles().Create(ctx, opt, s.createDefaults)
}

// GetOrCreate returns a device profile which ref names and creates one from opt, with the
// defaults of [Service.Create], when there is none. The lookup is scoped to
// this kind of resource: "name:" and "query:" references only find a device profile,
// so a device or another kind of group with the same name is not returned.
//
// An "ext:" reference is not supported, as for [Service.Get]. The lookup and the
// create are two requests, so two callers which use the same name at the same
// time can both create one.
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
	return s.profiles().GetOrCreate(ctx, ref, opt, s.createDefaults)
}

// Upsert updates the device profile which ref names, and creates it when there is none.
// It works like managedobjects.Service.Upsert (see there for the references and
// the states of the result), with these differences: the reference only matches
// a device profile, and a new one gets the defaults of [Service.Create], which an update
// does not send. An external id of another kind of object is an error
// ([core.ErrWrongKind]), and so is a type other than c8y_Profile, as the profile
// would not be found again.
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.ManagedObject] {
	if err := checkProfileType(opt); err != nil {
		return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("upsert %q: %w", ref, err), false)
	}
	return s.profiles().Upsert(ctx, ref, opt, kind, func(m map[string]any) error {
		s.createDefaults(m)
		if m["type"] != TypeProfile {
			return fmt.Errorf("the type of a device profile is %s", TypeProfile)
		}
		return nil
	})
}

// checkProfileType returns an error when the wanted state has another type.
func checkProfileType(opt UpsertOptions) error {
	body, err := opt.Document()
	if err != nil {
		return err
	}
	values, err := upsert.Values(body)
	if err != nil {
		return err
	}
	if typ, ok := values["type"]; ok && typ != TypeProfile {
		return fmt.Errorf("the type of a device profile is %s, not %v", TypeProfile, typ)
	}
	return nil
}

// createDefaults adds the keys of a device profile which a created document does not set.
func (s *Service) createDefaults(m map[string]any) {
	lookup.SetDefault(m, "type", TypeProfile)
	lookup.SetDefault(m, FragmentDeviceProfile, map[string]any{})
	lookup.SetDefault(m, FragmentFilter, map[string]any{})
}

// profiles is the shared implementation of Get, Update, Delete and Create.
func (s *Service) profiles() lookup.Family {
	return lookup.Family{MO: s.managedObjects, Resolve: s.ResolveID}
}

// ResolveID resolves a device-profile reference to an id. A plain string is used
// as-is; "name:<name>" and "query:<q>" are looked up scoped to device profiles.
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.lookup().ResolveID(ctx, ref, meta)
}

// lookup describes how the "name:" and "query:" references are looked up.
func (s *Service) lookup() lookup.Scoped[jsonmodels.ManagedObject] {
	return lookup.Scoped[jsonmodels.ManagedObject]{
		NameLookup: s.svc.NameLookup,
		MO:         s.managedObjects,
		Is:         kind.Is,
		Resource:   "device profile",
		NameQuery: func(name string) string {
			return model.NewInventoryQuery().
				AddFilterEqStr("type", TypeProfile).
				AddFilterEqStr("name", name).
				AddOrderBy("name").
				Build()
		},
		ScopeQuery: ScopeToDeviceProfiles,
		First: func(ctx context.Context, query string, pageSize int) op.Result[jsonmodels.ManagedObject] {
			opt := ListOptions{Query: query}
			opt.PageSize = pageSize
			return s.List(ctx, opt)
		},
	}
}

// ScopeToDeviceProfiles builds a query that restricts results to device
// profiles, combining the c8y_Profile type check with the given raw filter
// expression (not an already-built $filter string). An empty filter yields the
// bare type check.
func ScopeToDeviceProfiles(filter string) string {
	typeFilter := fmt.Sprintf("type eq '%s'", TypeProfile)
	return model.NewInventoryQuery().AddFilterPart(typeFilter, filter).Build()
}

func init() { servicefactory.Register(newService) }
