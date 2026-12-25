package repoitem

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/lookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refkind"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// ItemUpsert is the upsert of a software item, a firmware item or a
// configuration. It follows the rules of managedobjects.Service.Upsert.
type ItemUpsert[T upsert.Object] struct {
	// Ref names the item.
	Ref string

	// Body is the base document of the wanted state and Values are the typed
	// fields which are set over it.
	Body   any
	Values map[string]any

	// Annotations are written with a create and an update, but are never a
	// reason for an update.
	Annotations []model.Fragment

	// CreateFragments are only sent with a create.
	CreateFragments []model.Fragment

	// KeepExisting returns an existing item as it is.
	KeepExisting bool

	// Kind is the kind of item, and Type the value of its "type" property. A
	// new item gets the type: without it the next upsert would not find it.
	Kind refkind.Kind
	Type string

	// TypeKey is the property of the type of a "nameType:" reference.
	TypeKey string

	// Global adds the c8y_Global fragment to a new item which has none.
	Global bool

	// File is uploaded as the binary of the item, and URL wins over the url of
	// that binary.
	File core.UploadFileOptions
	URL  string

	// Get reads the item of a reference.
	Get func(ctx context.Context, ref string) op.Result[T]

	// Create creates an item from the body. It uploads File.
	Create func(ctx context.Context, body map[string]any) op.Result[T]

	// Update writes the body to the item with the id.
	Update func(ctx context.Context, id string, body any) op.Result[T]

	NewT     func([]byte) T
	MO       *managedobjects.Service
	Binaries *binaries.Service
	Log      *slog.Logger
}

// Run creates or updates the item as one deferred operation.
func (u ItemUpsert[T]) Run(ctx context.Context) op.Result[T] {
	fail := func(err error) op.Result[T] {
		return op.Failed[T](fmt.Errorf("upsert %q: %w", u.Ref, err), false)
	}
	wanted, err := u.wanted()
	if err != nil {
		return fail(err)
	}
	raw, err := json.Marshal(wanted)
	if err != nil {
		return fail(err)
	}
	body, err := model.MergeFragments(raw, u.Annotations)
	if err != nil {
		return fail(err)
	}
	// an id or a query can name any object, but a name or an external id has
	// to still match the item after the write
	scheme, _, _ := strings.Cut(u.Ref, ":")
	findsAgain := scheme == "name" || scheme == refpart.TypedName || scheme == refkind.Scheme
	if given, ok := wanted["type"]; ok && findsAgain && given != u.Type {
		return fail(fmt.Errorf("a %s has the type %q, and the body has %v", u.Kind.Name, u.Type, given))
	}

	// the binary which was uploaded for a create, when another client was first
	var uploadedURL, uploadedID string

	return upsert.Request[T]{
		Ref:          u.Ref,
		TypeKey:      u.TypeKey,
		Body:         json.RawMessage(body),
		Raw:          raw,
		Always:       !u.File.IsZero(),
		KeepExisting: u.KeepExisting,
		Kind:         u.Kind,
		Get:          u.Get,
		CreateBody: func(name string) (any, error) {
			return u.createBody(raw, name)
		},
		Create: func(ctx context.Context, body any) op.Result[T] {
			return u.Create(ctx, body.(map[string]any))
		},
		GetOrCreateExternal: func(ctx context.Context, typ, externalID string, body any) op.Result[T] {
			document := body.(map[string]any)
			ref := managedobjects.ByExternalID(typ, externalID)
			create := func(ctx context.Context) op.Result[T] {
				return FromManagedObject(u.MO.GetOrCreate(ctx, ref, managedobjects.CreateOptions{Body: document}), u.NewT)
			}
			if u.File.IsZero() {
				return create(ctx)
			}
			// Do not upload the file for an item which exists: the update does
			// that, after its own checks.
			found := u.Get(ctxhelpers.ResolutionContext(ctx), u.Ref)
			if !core.IsNotFound(found.Err) {
				if found.Err != nil {
					found.Err = fmt.Errorf("upsert %q: %w", u.Ref, found.Err)
				} else {
					found.Status = op.StatusOK
				}
				return found
			}
			_, binaryID, err := UploadAndSetURL(ctx, u.Binaries, document, u.File)
			if err != nil {
				return httpcore.FailedBefore[T](fmt.Errorf("upsert %q: %w", u.Ref, err))
			}
			if u.URL != "" {
				document["url"] = u.URL
			}
			res := create(ctx)
			switch {
			case res.Err == nil && res.Status == op.StatusCreated:
				return LinkCreated(ctx, u.MO, res, binaryID)
			case res.Err == nil && !res.DryRun && !u.KeepExisting && u.Kind.Is(jsonmodels.NewManagedObject(res.Data.Bytes())):
				// the update uses the uploaded binary: a reader cannot be read twice
				uploadedURL, _ = document["url"].(string)
				uploadedID = binaryID
			case binaryID != "":
				// nothing uses the binary
				if del := u.Binaries.Delete(ctx, binaryID, binaries.DeleteOptions{}).IgnoreNotFound(); del.Err != nil {
					u.Log.Info("failed to delete the unused binary", "binaryID", binaryID, "err", del.Err)
				}
			}
			return res
		},
		Update: func(ctx context.Context, id string, body any) op.Result[T] {
			url, binaryID := uploadedURL, uploadedID
			var err error
			switch {
			case url != "":
				body, err = SetURL(body, url)
			case u.URL == "" && !u.File.IsZero():
				body, binaryID, err = UploadAndSetURL(ctx, u.Binaries, body, u.File)
			}
			if err != nil {
				return httpcore.FailedBefore[T](err)
			}
			link := LinkBinary(ctx, u.MO, id, binaryID)
			return WithLink(u.Update(ctx, id, body), link)
		},
	}.Run(ctx)
}

// wanted returns Body with Values set over it, as a new map.
func (u ItemUpsert[T]) wanted() (map[string]any, error) {
	wanted := map[string]any{}
	if u.Body != nil {
		raw, ok := u.Body.([]byte)
		if !ok {
			var err error
			if raw, err = json.Marshal(u.Body); err != nil {
				return nil, err
			}
		}
		decoded, err := upsert.DecodeObject(raw)
		if err != nil {
			return nil, err
		}
		if decoded != nil {
			wanted = decoded
		}
	}
	maps.Copy(wanted, u.Values)
	return wanted, nil
}

// createBody returns the body of a new item from the wanted state.
func (u ItemUpsert[T]) createBody(wanted []byte, name string) (map[string]any, error) {
	document, err := upsert.DecodeObject(wanted)
	if err != nil {
		return nil, err
	}
	if name != "" {
		document["name"] = name
	}
	if scheme, value, _ := strings.Cut(u.Ref, ":"); scheme == refpart.TypedName {
		if _, typ, ok := refpart.SplitTypedName(value); ok && typ != "" {
			document[u.TypeKey] = typ
		}
	}
	raw, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	// as managedobjects.Service.Upsert: the create fragments go over the body
	for _, fragments := range [][]model.Fragment{u.CreateFragments, u.Annotations} {
		if raw, err = model.MergeFragments(raw, fragments); err != nil {
			return nil, err
		}
	}
	if document, err = upsert.DecodeObject(raw); err != nil {
		return nil, err
	}
	lookup.SetDefault(document, "type", u.Type)
	if u.Global {
		lookup.SetDefault(document, "c8y_Global", map[string]any{})
	}
	if document["type"] != u.Type {
		return nil, fmt.Errorf("a %s has the type %q, and the body has %v", u.Kind.Name, u.Type, document["type"])
	}
	if value, _ := document["name"].(string); value == "" {
		return nil, errors.New("a new " + u.Kind.Name + " needs a name")
	}
	return document, nil
}
