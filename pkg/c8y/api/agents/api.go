// Package agents provides access to Cumulocity agents. An agent is a managed
// object carrying the com_cumulocity_model_Agent fragment (in addition to
// c8y_IsDevice), so this service wraps the managed-objects API and scopes reads
// and name resolution to that fragment — a plain managed-object lookup would
// also match ordinary devices.
package agents

import (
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
func ByName(name string) string { return "name:" + name }

// ListOptions filters agents. The Query field is the fully-built inventory
// query (e.g. from model.InventoryQuery). It is sent as the `q` parameter, like
// go-c8y-cli does, not as `query`. Restrict it to agents with ScopeToAgents when
// the caller has not already done so.
type ListOptions struct {
	// Type filters by managed object type. With a Query it is folded into the
	// query as "(type eq '<Type>')", because the platform ignores the type
	// parameter when q is set.
	Type string `url:"type,omitempty"`
	// FragmentType filters by fragment. With a Query it is folded into the
	// query as "has(<FragmentType>)".
	FragmentType string `url:"fragmentType,omitempty"`
	Query        string `url:"q,omitempty"`

	managedobjects.GetOptions
	pagination.PaginationOptions
}

// folded returns the options with Type and FragmentType folded into the query
// when a query is set: the platform ignores them as separate parameters then.
func (opt ListOptions) folded() ListOptions {
	if opt.Query == "" {
		return opt
	}
	opt.Query = inventoryfold.Fold(opt.Query, inventoryfold.Filters{Type: opt.Type, FragmentType: opt.FragmentType})
	opt.Type, opt.FragmentType = "", ""
	return opt
}

// List returns a page of managed objects matching opt's query. The query is
// passed through as it is, except that Type and FragmentType are folded into
// it (the platform ignores them next to q); the resolver and ScopeToAgents are
// responsible for restricting results to agents.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	opt = opt.folded()
	return httpcore.ExecuteCollection(ctx, s.listB(opt), httpcore.ResultPropertyManagedObjects, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// ListAll returns an iterator over every agent matching opts. By default it uses
// the _id keyset optimisation; set ListOptions.Strategy to override.
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	strategy, err := managedobjects.ResolveListStrategy(opts.Strategy, opts.Query, opts)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.ManagedObject](err)
	}
	return pagination.PaginateWith(
		ctx,
		pagination.PageRequest{PaginationOptions: opts.PaginationOptions},
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.ManagedObject] {
			o := opts
			o.PaginationOptions = req.PaginationOptions
			if req.AfterID != "" {
				o.Query = model.WithIDCursor(opts.Query, req.AfterID)
			}
			return s.List(ctx, o)
		},
		jsonmodels.NewManagedObject,
	)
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
	return s.agents().Create(ctx, opt, func(m map[string]any) {
		lookup.SetDefault(m, FragmentIsDevice, map[string]any{})
		lookup.SetDefault(m, FragmentIsAgent, map[string]any{})
	})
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
		Resource: "agent",
		NameQuery: func(name string) string {
			return model.NewInventoryQuery().
				HasFragment(FragmentIsAgent).
				AddFilterEqStr("name", name).
				AddOrderBy("name").
				Build()
		},
		ScopeQuery: ScopeToAgents,
		First: func(ctx context.Context, query string) op.Result[jsonmodels.ManagedObject] {
			opt := ListOptions{Query: query}
			opt.PageSize = 1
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
