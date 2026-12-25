package managedobjects

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refkind"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// UpsertOptions are the options of [Service.Upsert]. Body, Name, Type and
// Fragments are the wanted state and work as those of CreateOptions.
type UpsertOptions struct {
	// Body is the base document of the request.
	Body any

	// Name sets the "name" key when it is not empty.
	Name string

	// Type sets the "type" key when it is not empty.
	Type string

	// Fragments are custom top-level fields, deep-merged into the body.
	Fragments []model.Fragment

	// CreateFragments are only sent when the managed object is created, so an
	// update does not reset them.
	CreateFragments []model.Fragment

	// KeepExisting returns a managed object which exists as it is, and only
	// creates a missing one.
	KeepExisting bool
}

// Document returns the wanted state: Body with the typed fields applied (see
// CreateOptions.Document). It does not hold the CreateFragments.
func (opt UpsertOptions) Document() (any, error) {
	return document(opt.Body, opt.Name, opt.Type, opt.Fragments)
}

// Upsert updates the managed object which ref names, and creates it when there
// is none. Calling it again with the same options changes nothing.
//
// The result has one of these states, and Meta["found"] is a bool (false when it
// was created):
//   - [op.StatusCreated]: there was none, and it was created.
//   - [op.StatusUpdated]: it was found and updated. The update sends the options
//     only, so other fragments keep their value. A fragment of the options
//     replaces the whole fragment, and null removes it, as with Update.
//   - [op.StatusSkipped]: it was found and an update would change nothing, so
//     none was sent. This is also the state of any found object with
//     KeepExisting.
//
// The ref says how to find the managed object. It has to be a key which the
// created object also has, else each call would create one more:
//   - "ext:<type>:<external id>" (see ByExternalID) is the safest key. The
//     object is created together with its external id, and the platform accepts
//     an external id once, so callers at the same time do not create two.
//   - "name:dev01" (see ByName). An object without a name in the options gets
//     this one, and another name in the options is an error. More than one match is
//     always an error, and "*" is not accepted, as it is a wildcard of the lookup.
//     Names are not unique: two callers at the same time can both create one.
//   - "deviceext:" and "devicename:" (see ByDeviceExternalID and ByDeviceName)
//     are the same for devices only.
//   - an id, a query or a prefix registered with RegisterResolver only updates.
//     When nothing matches, the call fails with the not found error, as the
//     created object would not match the reference either.
//
// Any lookup error other than not found ends the call, and nothing is sent. In a
// dry run the lookup and the read are sent for real, the create or the update is
// not.
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.ManagedObject] {
	ref = source.ParseRef(ref)
	body, err := opt.Document()
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("upsert %q: %w", ref, err), false)
	}
	raw, err := rawJSON(body)
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("upsert %q: %w", ref, err), false)
	}
	request := upsert.Request[jsonmodels.ManagedObject]{
		Ref:          ref,
		Body:         body,
		Raw:          raw,
		KeepExisting: opt.KeepExisting,
		Get: func(ctx context.Context, _ string) op.Result[jsonmodels.ManagedObject] {
			return s.Get(ctx, ref, GetOptions{})
		},
		CreateBody: func(name string) (any, error) {
			return document(body, name, "", opt.CreateFragments)
		},
		Create: func(ctx context.Context, body any) op.Result[jsonmodels.ManagedObject] {
			return s.Create(ctx, CreateOptions{Body: body})
		},
		GetOrCreateExternal: s.executeGetOrCreateByExternalID,
		Update: func(ctx context.Context, id string, body any) op.Result[jsonmodels.ManagedObject] {
			return s.Update(ctx, id, UpdateOptions{Body: body})
		},
	}
	// "devicename:x" is "name:x" for devices only
	switch scheme, value, _ := strings.Cut(ref, ":"); scheme {
	case SchemeDeviceName, SchemeDeviceQuery:
		request.Ref = strings.TrimPrefix(scheme, "device") + ":" + value
	case SchemeDeviceExternalID:
		request.Ref = refkind.Scheme + ":" + value
		request.Kind = deviceKind
	}
	return request.Run(ctx)
}
