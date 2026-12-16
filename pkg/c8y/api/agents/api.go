// Package agents provides access to Cumulocity agents. An agent is a managed
// object carrying the com_cumulocity_model_Agent fragment (in addition to
// c8y_IsDevice), so this service wraps the managed-objects API and scopes reads
// and name resolution to that fragment — a plain managed-object lookup would
// also match ordinary devices.
//
// List and ListAll with an empty ListOptions.Query list only agents: the query
// is [ScopeToAgents]("") (the agent fragment), sent as the query parameter, so
// an agent which is not a device is listed too. A query of the caller is sent
// as it is and is not scoped, so add [ScopeToAgents] to it.
package agents

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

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
	// FragmentIsAgent marks a managed object as an agent.
	FragmentIsAgent = "com_cumulocity_model_Agent"
	// FragmentIsDevice marks a managed object as a device (agents are devices).
	FragmentIsDevice = "c8y_IsDevice"
)

// GetOptions are the options to get an agent (see managedobjects.GetOptions).
type GetOptions = managedobjects.GetOptions

// CreateOptions are the options to create an agent (see managedobjects.CreateOptions).
type CreateOptions = managedobjects.CreateOptions

// UpdateOptions are the options to update an agent (see managedobjects.UpdateOptions).
type UpdateOptions = managedobjects.UpdateOptions

// DeleteOptions are the options to delete an agent (see managedobjects.DeleteOptions).
type DeleteOptions = managedobjects.DeleteOptions

// Service interacts with agents.
type Service struct {
	svc            httpcore.Service
	managedObjects *managedobjects.Service
}

// newService creates an agents service.
func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:            *s,
		managedObjects: servicefactory.New[*managedobjects.Service](s),
	}
}

// ByID creates a direct-ID reference (no lookup).
func ByID(id string) string { return id }

// ByName creates a reference resolved by agent name (wildcards allowed).
// By default (api.NameLookupStrict) a name which matches more than one agent fails with an error for which api.IsAmbiguous is true.
// Set ClientOptions.NameLookup or api.WithNameLookup to api.NameLookupFirstMatch to take the first match.
func ByName(name string) string { return "name:" + name }

// ListOptions filters agents.
type ListOptions struct {
	// Type filters by managed object type. It is folded into the query as
	// "(type eq '<Type>')", because the platform ignores the type parameter
	// next to a query.
	Type string `url:"type,omitempty"`
	// FragmentType filters by fragment. It is folded into the query as
	// "has(<FragmentType>)".
	FragmentType string `url:"fragmentType,omitempty"`
	// Query is the fully-built inventory query (e.g. from
	// model.InventoryQuery), sent as the query parameter. It finds every object
	// with the agent fragment. When it is empty, it is [ScopeToAgents]("") and
	// only agents are listed. A query of the caller is sent as it is and is not
	// scoped: add [ScopeToAgents] to list only agents. To list only the agents
	// which are devices (c8y_IsDevice), use Devices.List with a device query
	// (the q parameter) and [ScopeToAgents].
	Query string `url:"query,omitempty"`

	managedobjects.GetOptions
	pagination.PaginationOptions
}

// List returns a page of agents. With an empty opt.Query it lists the objects
// with the com_cumulocity_model_Agent fragment. A query of the caller is passed
// through as it is, except that Type and FragmentType are folded into it (the
// platform ignores them next to a query), so add [ScopeToAgents] to restrict it
// to agents.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	opt.Query, opt.Type, opt.FragmentType = inventoryfold.FoldTypeAndFragmentType(cmp.Or(opt.Query, ScopeToAgents("")), opt.Type, opt.FragmentType)
	return httpcore.ExecuteCollection(ctx, s.listB(opt), httpcore.ResultPropertyManagedObjects, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// ListAll returns an iterator over every agent matching opt. By default it uses
// the _id keyset optimisation; set ListOptions.Strategy to override.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	opt.Query = cmp.Or(opt.Query, ScopeToAgents(""))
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

// Get returns an agent by reference (id, name:, or query:).
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.ManagedObject] {
	return s.agents().Get(ctx, ref, opt)
}

// Update updates an agent by reference. With only opt.Body set, the request
// body is Body unchanged (see managedobjects.UpdateOptions).
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.agents().Update(ctx, ref, opt)
}

// Delete deletes an agent by reference.
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	return s.agents().Delete(ctx, ref, opt)
}

// Create creates an agent managed object. The c8y_IsDevice and
// com_cumulocity_model_Agent fragments are added when the body (a map) does not
// already set them; other body shapes are passed through unchanged (the caller
// is responsible for including the fragments).
//
// The options are those of managedobjects.CreateOptions: Body is the base
// document and Name, Type and Fragments are applied over it.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return s.agents().Create(ctx, opt, s.createDefaults)
}

// GetOrCreate returns an agent which ref names and creates one from opt, with the
// defaults of [Service.Create], when there is none. The lookup is scoped to
// this kind of resource: "name:" and "query:" references only find an agent,
// so a device or another kind of group with the same name is not returned.
// The result has Meta["found"], and Status Created when it was created.
//
// An "ext:" reference works as for Devices.GetOrCreate: the external
// id is looked up, and when it is not found an agent (c8y_IsDevice and
// com_cumulocity_model_Agent) is created and the external id is bound to it.
// The object an external id names is returned as it is, also when it is not an
// agent. "ext:" is for GetOrCreate only: [Service.Get] and the other methods
// do not take it. The lookup and the create are two requests, so two callers
// which use the same name at the same time can both create one.
//
// Only a not found result creates: any other lookup error (401, 500, a timeout)
// ends the call with that error, and nothing is created. In a dry run the lookup
// and the read of the found object are sent for real; only the create is a
// dry-run request.
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	if strings.HasPrefix(ref, "ext:") {
		opt.Fragments = append(slices.Clone(opt.Fragments),
			model.Frag(FragmentIsDevice, map[string]any{}),
			model.Frag(FragmentIsAgent, map[string]any{}))
		return s.managedObjects.GetOrCreate(ctx, ref, opt)
	}
	return s.agents().GetOrCreate(ctx, ref, opt, s.createDefaults)
}

// createDefaults adds the keys of an agent which a created document does not set.
func (s *Service) createDefaults(m map[string]any) {
	lookup.SetDefault(m, FragmentIsDevice, map[string]any{})
	lookup.SetDefault(m, FragmentIsAgent, map[string]any{})
}

// agents is the shared implementation of Get, Update, Delete and Create.
func (s *Service) agents() lookup.Family {
	return lookup.Family{MO: s.managedObjects, Resolve: s.ResolveID}
}

// ResolveID resolves an agent reference to an id. A plain string is used as-is;
// "name:<name>" and "query:<q>" are looked up scoped to agents.
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.lookup().ResolveID(ctx, ref, meta)
}

// lookup describes how the "name:" and "query:" references are looked up.
func (s *Service) lookup() lookup.Scoped[jsonmodels.ManagedObject] {
	return lookup.Scoped[jsonmodels.ManagedObject]{
		NameLookup: s.svc.NameLookup,
		Resource:   "agent",
		NameQuery: func(name string) string {
			return model.NewInventoryQuery().
				HasFragment(FragmentIsAgent).
				AddFilterEqStr("name", name).
				AddOrderBy("name").
				Build()
		},
		ScopeQuery: ScopeToAgents,
		First: func(ctx context.Context, query string, pageSize int) op.Result[jsonmodels.ManagedObject] {
			opt := ListOptions{Query: query}
			opt.PageSize = pageSize
			return s.List(ctx, opt)
		},
	}
}

// ScopeToAgents builds a query that restricts results to agents, combining the
// com_cumulocity_model_Agent fragment check with the given raw filter expression
// (not an already-built $filter string). An empty filter yields the bare
// fragment check.
func ScopeToAgents(filter string) string {
	fragment := fmt.Sprintf("has(%s)", FragmentIsAgent)
	return model.NewInventoryQuery().AddFilterPart(fragment, filter).Build()
}

func init() { servicefactory.Register(newService) }
