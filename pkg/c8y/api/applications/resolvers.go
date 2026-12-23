package applications

import (
	"context"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
)

// nameResolver looks up an application by name with optional type filter
type nameResolver struct {
	Name   string
	Type   string
	Lookup func(ctx context.Context, name, appType string) (string, map[string]any, error)
}

func (n nameResolver) ResolveID(ctx context.Context) (source.ResolveResult, error) {
	if n.Lookup == nil {
		return source.ResolveResult{}, fmt.Errorf("no lookup function configured for application name")
	}
	id, meta, err := n.Lookup(ctx, n.Name, n.Type)
	if err != nil {
		return source.ResolveResult{}, err
	}
	if meta == nil {
		meta = make(map[string]any)
	}
	meta["namePattern"] = n.Name
	meta["source"] = "name"
	if n.Type != "" {
		meta["type"] = n.Type
	}
	return source.ResolveResult{ID: id, Meta: meta}, nil
}

func (n nameResolver) String() string {
	return refpart.Name(n.Name, n.Type)
}

// newResolvers builds the reference schemes specific to applications:
//   - "12345" -> direct ID
//   - "id:12345" -> direct ID
//   - "name:cockpit" -> name lookup; the name is all that follows "name:"
//   - "nameType:HOSTED:cockpit" -> name lookup with type filter (see ByName)
//   - "custom:..." -> custom resolver (if registered)
func (s *Service) newResolvers() *source.Registry {
	byName := func(name, appType string) source.Resolver {
		return nameResolver{
			Name: name,
			Type: appType,
			// s.lookupByName is read at resolve time, so it can be replaced.
			Lookup: func(ctx context.Context, name, appType string) (string, map[string]any, error) {
				return s.lookupByName(ctx, name, appType)
			},
		}
	}
	return source.NewRegistry("application", map[string]source.SchemeParser{
		"name": func(value string) (source.Resolver, error) {
			return byName(value, ""), nil
		},
		refpart.TypedName: func(value string) (source.Resolver, error) {
			name, appType, ok := refpart.SplitTypedName(value)
			if !ok {
				return nil, fmt.Errorf("invalid application reference, expected %s:type:name", refpart.TypedName)
			}
			return byName(name, appType), nil
		},
	})
}
