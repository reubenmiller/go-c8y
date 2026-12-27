// Package repoitem holds the code shared by the repository services (software
// items, software versions, firmware items, firmware versions, firmware patches
// and configurations): the update by reference, the get-or-create and upsert
// flows and the helpers to write a request body.
package repoitem

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/lookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/tidwall/sjson"
)

// Resolve resolves a reference of a service to an id.
type Resolve func(ctx context.Context, ref string, meta map[string]any) (string, error)

// Update resolves ref, builds the request body from opt and sends the request
// which build returns for the id and the body. A deferred or dry run still
// resolves the reference.
func Update[T any](
	ctx context.Context,
	resolve Resolve,
	ref string,
	opt managedobjects.UpdateOptions,
	build func(id string, body any) *httpcore.TryRequest,
	newT func([]byte) T,
) op.Result[T] {
	meta := map[string]any{"identifier": ref}
	id, err := resolve(ctxhelpers.ResolutionContext(ctx), ref, meta)
	if err != nil {
		return httpcore.FailedBefore[T](err)
	}
	meta["id"] = id

	body, err := opt.Document()
	if err != nil {
		return op.Failed[T](err, false)
	}
	return httpcore.Execute(ctx, build(id, body), newT, meta)
}

// Find looks an existing item up. It returns the item and true when there is
// one, false when there is none, and an error when the lookup failed.
type Find[T any] func(ctx context.Context) (op.Result[T], bool, error)

// FindByRef finds the item a reference names: the reference is resolved to an
// id and get reads the item. A reference which matches nothing is not an
// error.
func FindByRef[T any](resolve Resolve, ref string, get func(ctx context.Context, id string) op.Result[T]) Find[T] {
	return func(ctx context.Context) (op.Result[T], bool, error) {
		if strings.TrimSpace(ref) == "" {
			return op.Result[T]{}, false, core.EmptyReference("reference of the item to look up")
		}
		if err := lookup.NoExternalCreate(ref); err != nil {
			return op.Result[T]{}, false, err
		}
		lookupCtx := ctxhelpers.ResolutionContext(ctx)
		id, err := resolve(lookupCtx, ref, nil)
		if err != nil {
			return op.Result[T]{}, false, lookupError(ref, err)
		}
		found := get(lookupCtx, id)
		if found.Err != nil {
			return op.Result[T]{}, false, lookupError(ref, found.Err)
		}
		method := "id"
		if scheme, _, ok := strings.Cut(ref, ":"); ok {
			method = scheme
			if scheme == refpart.TypedName {
				method = "name"
			}
		}
		if found.Meta == nil {
			found.Meta = map[string]any{}
		}
		found.Meta["lookupMethod"] = method
		return found, true, nil
	}
}

// lookupError turns a not found error into nil and names the reference in any
// other error. GetOrCreate and Upsert put the operation in front of it.
func lookupError(ref string, err error) error {
	if core.IsNotFound(err) {
		return nil
	}
	return fmt.Errorf("%q: %w", ref, err)
}

// GetOrCreate returns the item find finds and runs create when there is none.
// A failed lookup fails the operation: nothing is created and Meta["found"] is
// not set. The whole flow is one deferred operation, so confirmation and dry
// run apply to it.
func GetOrCreate[T any](ctx context.Context, operation string, find Find[T], create func(context.Context) op.Result[T]) op.Result[T] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[T]{}, func(execCtx context.Context) op.Result[T] {
		var findErr error
		r := op.GetOrCreateR(execCtx,
			func(ctx context.Context) (op.Result[T], bool) {
				var found op.Result[T]
				var ok bool
				found, ok, findErr = find(ctx)
				return found, ok
			},
			func(ctx context.Context) op.Result[T] {
				if findErr != nil {
					// The text names the operation and the reference:
					// getOrCreate "name:tedge": <cause>
					return httpcore.FailedBefore[T](fmt.Errorf("%s %w", operation, findErr))
				}
				return create(ctx)
			})
		if findErr != nil {
			delete(r.Meta, "found") // the lookup failed: nothing is known
		}
		return r
	}), "operation", operation))
}

// Upsert updates the item find finds with update and runs create when there is
// none. A failed lookup fails the operation. Like GetOrCreate it is one
// deferred operation.
func Upsert[T any](
	ctx context.Context,
	operation string,
	find Find[T],
	update func(context.Context, op.Result[T]) op.Result[T],
	create func(context.Context) op.Result[T],
) op.Result[T] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[T]{}, func(execCtx context.Context) op.Result[T] {
		var findErr error
		r := op.UpsertR(execCtx,
			func(ctx context.Context) (op.Result[T], bool) {
				var found op.Result[T]
				var ok bool
				found, ok, findErr = find(ctx)
				return found, ok
			},
			update,
			func(ctx context.Context) op.Result[T] {
				if findErr != nil {
					// The text names the operation and the reference:
					// upsert "name:tedge": <cause>
					return httpcore.FailedBefore[T](fmt.Errorf("%s %w", operation, findErr))
				}
				return create(ctx)
			})
		if findErr != nil {
			delete(r.Meta, "found") // the lookup failed: nothing is known
		}
		return r
	}), "operation", operation))
}

// SetFields sets the keys of values on a body which is a map or a JSON
// document (json.RawMessage or bytes); a body of another kind is returned
// unchanged. A map is changed in place.
func SetFields(body any, values map[string]any) (any, error) {
	if len(values) == 0 {
		return body, nil
	}
	switch b := body.(type) {
	case map[string]any:
		for key, value := range values {
			b[key] = value
		}
		return b, nil
	case json.RawMessage:
		return setKeys(b, values)
	case []byte:
		return setKeys(b, values)
	default:
		return body, nil
	}
}

// setKeys sets the values on a JSON document. The keys are set in sorted
// order, so the keys which the document does not have are appended in a fixed
// order.
func setKeys(body []byte, values map[string]any) (any, error) {
	var err error
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if body, err = sjson.SetBytes(body, key, values[key]); err != nil {
			return nil, err
		}
	}
	return json.RawMessage(body), nil
}

// SetURL writes the url onto a body which is nil, a map, a json.RawMessage or
// bytes; another kind of body is returned unchanged.
func SetURL(body any, url string) (any, error) {
	switch b := body.(type) {
	case nil:
		return map[string]any{"url": url}, nil
	case map[string]any:
		b["url"] = url
		return b, nil
	case json.RawMessage:
		return sjson.SetBytes(b, "url", url)
	case []byte:
		return sjson.SetBytes(b, "url", url)
	default:
		return body, nil
	}
}

// UploadAndSetURL uploads the binary file and writes its self url onto the
// body, returning the updated body and the uploaded binary's id.
//
// In a dry run the upload is reported to the dry-run handler (as
// POST /inventory/binaries) and not sent. There is no binary then, so the url
// and the id have the placeholder ctxhelpers.DryRunBinaryID. Outside a dry run
// the upload is sent without the request approver (like a name to id
// resolution), so a confirmation is asked once, for the write.
func UploadAndSetURL(ctx context.Context, bins *binaries.Service, body any, file core.UploadFileOptions) (any, string, error) {
	if ctxhelpers.IsDryRun(ctx) {
		res := bins.Create(ctx, binaries.CreateOptions(file))
		if res.Err != nil {
			return body, "", fmt.Errorf("failed to upload binary: %w", res.Err)
		}
		out, err := SetURL(body, ctxhelpers.DryRunURL(res.Request, ctxhelpers.DryRunBinaryID))
		return out, ctxhelpers.DryRunBinaryID, err
	}
	res := bins.Create(ctxhelpers.ResolutionContext(ctx), binaries.CreateOptions(file))
	if res.Err != nil {
		return body, "", fmt.Errorf("failed to upload binary: %w", res.Err)
	}
	out, err := SetURL(body, res.Data.Self())
	if err != nil {
		return body, "", err
	}
	return out, res.Data.ID(), nil
}

// LinkBinary links an uploaded binary to the item as a child addition. It does
// nothing without an id, and a binary which is linked already is not an error.
// In a dry run the link is reported, with a placeholder for a new item.
func LinkBinary(ctx context.Context, mo *managedobjects.Service, moID, binaryID string) op.Result[core.NoContent] {
	if ctxhelpers.IsDryRun(ctx) && (moID == "" || moID == core.DryRunID) {
		moID = ctxhelpers.DryRunID
	}
	if moID == "" || binaryID == "" {
		return op.Result[core.NoContent]{}
	}
	res := mo.ChildAdditions.Assign(ctx, moID, childadditions.AssignOptions{ChildID: binaryID}).IgnoreConflict()
	// only the outcome of the link matters here, not the reference
	return res.Map(func(jsonmodels.ManagedObject) core.NoContent { return core.NoContent{} })
}

// UploadBinary uploads the file of a version unless url is given or there is no
// file. It returns the url of the binary and, for an uploaded file, the id of
// the binary (placeholders in a dry run, as there is no binary then).
func UploadBinary(ctx context.Context, bins *binaries.Service, url string, file core.UploadFileOptions) (string, string, error) {
	// An empty UploadFileOptions would be sent as a multipart upload of an
	// empty file, which panics the HTTP client under --dry and creates a bogus
	// binary against a real tenant.
	if url != "" || file.IsZero() {
		return url, "", nil
	}
	res := bins.Create(ctx, binaries.CreateOptions(file))
	if res.Err != nil {
		return "", "", fmt.Errorf("failed to upload binary: %w", res.Err)
	}
	if ctxhelpers.IsDryRun(ctx) {
		return ctxhelpers.DryRunURL(res.Request, ctxhelpers.DryRunBinaryID), ctxhelpers.DryRunBinaryID, nil
	}
	return res.Data.Self(), res.Data.ID(), nil
}

// ReplaceFile is the new binary of an update of an item: it uploads the file
// unless url is given, links the uploaded binary to the item and writes the url
// onto body. It returns the result of the link (see WithLink). Without a url and
// a file it does nothing.
func ReplaceFile(ctx context.Context, mo *managedobjects.Service, bins *binaries.Service, itemID string, body map[string]any, url string, file core.UploadFileOptions) (op.Result[core.NoContent], error) {
	if url == "" && file.IsZero() {
		return op.Result[core.NoContent]{}, nil
	}
	url, binaryID, err := UploadBinary(ctx, bins, url, file)
	if err != nil {
		return op.Result[core.NoContent]{}, err
	}
	body["url"] = url
	return LinkBinary(ctx, mo, itemID, binaryID), nil
}

// LinkCreated links the uploaded binary to the item which created holds. A
// failed create is returned as it is, and a failed link fails the result (see
// WithLink).
func LinkCreated[T interface{ ID() string }](ctx context.Context, mo *managedobjects.Service, created op.Result[T], binaryID string) op.Result[T] {
	if created.Err != nil {
		return created
	}
	return WithLink(created, LinkBinary(ctx, mo, created.Data.ID(), binaryID))
}

// FromManagedObject returns the result of CreateWithBinary as the result of an
// item. A failed link keeps the data of the created object.
func FromManagedObject[T any](r op.Result[jsonmodels.ManagedObject], newT func([]byte) T) op.Result[T] {
	if r.Err != nil && len(r.Data.Bytes()) == 0 {
		return op.Failed[T](r.Err, r.Retryable)
	}
	out := op.Result[T]{
		Data:       newT(r.Data.Bytes()),
		Status:     r.Status,
		HTTPStatus: r.HTTPStatus,
		Meta:       r.Meta,
		DryRun:     r.DryRun,
		Request:    r.Request,
	}
	// not op.Failed: the data of the item is kept
	out.Err = r.Err
	return out
}

// WithLink returns the result of the write of an item after the link of its
// binary: a failed link fails it. The data of the written item is kept. It is
// not retryable, as a resend would write the item again.
func WithLink[T any](written op.Result[T], link op.Result[core.NoContent]) op.Result[T] {
	if written.Err != nil || link.Err == nil {
		return written
	}
	written.Err = link.Err
	written.Status = op.StatusFailed
	written.HTTPStatus = link.HTTPStatus
	written.Retryable = false
	return written
}

// BinaryID returns the id of the binary which a url of the inventory binaries
// points to (a relative url, or a full one with a query), or "" for any other url.
func BinaryID(url string) string {
	const marker = "/inventory/binaries/"
	// a relative url: /inventory/binaries/{id}
	if strings.HasPrefix(url, marker) {
		return strings.Split(url, "/")[3]
	}
	// a full url: https://tenant.cumulocity.com/inventory/binaries/{id}, with an optional query
	if parts := strings.Split(url, marker); len(parts) == 2 {
		return strings.Split(parts[1], "?")[0]
	}
	return ""
}

// DeleteBinaryAt deletes the binary a url points to when it is a binary of the
// inventory, as the cleanup of an item which got a new file. It logs and goes
// on when the delete fails: the binary may be gone already.
func DeleteBinaryAt(ctx context.Context, bins *binaries.Service, log *slog.Logger, url string) {
	id := BinaryID(url)
	if id == "" {
		return
	}
	if res := bins.Delete(ctx, id, binaries.DeleteOptions{}).IgnoreNotFound(); res.Err != nil {
		log.Info("failed to delete old binary", "binaryID", id, "err", res.Err)
	}
}

// DeleteReplacedBinary deletes the old binary of an item after an update wrote
// a new url, as the cleanup of an item which got a new file or url. It does
// nothing when the url did not change, so an update that writes the url the
// item already has keeps its binary.
func DeleteReplacedBinary(ctx context.Context, bins *binaries.Service, log *slog.Logger, oldURL, newURL string) {
	if oldURL == newURL {
		return
	}
	DeleteBinaryAt(ctx, bins, log, oldURL)
}

// Version is a firmware or software version as the updater of an Upsert reads
// it.
type Version interface {
	ID() string
	URL() string
	Bytes() []byte
}

// VersionUpdate is the update of an Upsert of a firmware or software version.
type VersionUpdate[T Version] struct {
	// Fragment holds the version and the url (c8y_Firmware, c8y_Software).
	Fragment string
	// Version and URL are the desired version number and url; File is the file
	// to upload as the new binary (it wins over URL).
	Version, URL string
	File         core.UploadFileOptions
	// Annotations are written with the update but are not part of the
	// comparison which skips an update.
	Annotations []model.Fragment
	// Upload returns the url of the new binary: URL, or the url of the uploaded File.
	Upload func(ctx context.Context) (url, binaryID string, err error)
	// MO links the uploaded binary to the version.
	MO *managedobjects.Service
	// Update writes body to the version with the id.
	Update func(ctx context.Context, id string, body map[string]any) op.Result[T]
	// Binaries and Log delete the old binary.
	Binaries *binaries.Service
	Log      *slog.Logger
}

// UpdateVersion updates the existing version to the desired state of u. It
// skips the update (and the binary replacement) when no file is uploaded and
// the version number and the url already match. Otherwise it uploads the new
// binary, writes the version and, after the update succeeded, deletes the old
// binary when a file or a url replaced it and the url changed.
func UpdateVersion[T Version](ctx context.Context, existing op.Result[T], u VersionUpdate[T]) op.Result[T] {
	if u.File.IsZero() {
		desired := map[string]any{"version": u.Version}
		if u.URL != "" {
			desired["url"] = u.URL
		}
		if op.DesiredStateMatches(map[string]any{u.Fragment: desired}, existing.Data.Bytes()) {
			result := op.Skipped(existing.Data, "no changes detected")
			result.HTTPStatus = existing.HTTPStatus
			return result
		}
	}

	url, binaryID, err := u.Upload(ctx)
	if err != nil {
		return httpcore.FailedBefore[T](err)
	}
	fragment := map[string]any{"version": u.Version}
	if url != "" {
		fragment["url"] = url
	}
	body := map[string]any{u.Fragment: fragment}
	for _, fr := range u.Annotations {
		if fr != nil {
			body[fr.FragmentKey()] = fr
		}
	}
	res := u.Update(ctx, existing.Data.ID(), body)
	if res.Err != nil {
		return res
	}
	link := LinkBinary(ctx, u.MO, existing.Data.ID(), binaryID)
	if !u.File.IsZero() || u.URL != "" {
		DeleteReplacedBinary(ctx, u.Binaries, u.Log, existing.Data.URL(), url)
	}
	return WithLink(res, link)
}

// Writer writes the Body of the create options of an item.
type Writer struct {
	// MO links an uploaded binary to the item.
	MO *managedobjects.Service
	// Binaries uploads the file of the options.
	Binaries *binaries.Service
	// Request builds the create request for a body.
	Request func(body any) *httpcore.TryRequest
}

// CreateFromBody creates an item from a body. When prepare is not nil it adds
// the defaults of the kind of item to the body, and the non-empty values are
// set over it. With a file, the file is uploaded as an inventory binary first,
// its url is written onto the body and the binary is linked to the new item as
// a child addition. The upload, the create and the link run in one deferred
// operation, so confirmation and dry run apply to all of them.
func CreateFromBody[T interface{ ID() string }](
	ctx context.Context,
	w Writer,
	body any,
	prepare func(any) any,
	values map[string]any,
	file core.UploadFileOptions,
	newT func([]byte) T,
) op.Result[T] {
	finish := func(body any) (any, error) {
		if prepare != nil {
			body = prepare(body)
		}
		return SetFields(body, values)
	}
	if file.IsZero() {
		body, err := finish(body)
		if err != nil {
			return op.Failed[T](err, false)
		}
		return httpcore.Execute(ctx, w.Request(body), newT)
	}
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[T]{}, func(execCtx context.Context) op.Result[T] {
		body, binaryID, err := UploadAndSetURL(execCtx, w.Binaries, body, file)
		if err != nil {
			return httpcore.FailedBefore[T](err)
		}
		body, err = finish(body)
		if err != nil {
			return op.Failed[T](err, false)
		}
		res := httpcore.Execute(execCtx, w.Request(body), newT)
		return LinkCreated(execCtx, w.MO, res, binaryID)
	}), "operation", "create"))
}

// Values returns the typed fields of create options which are not empty, by
// key: the text fields and the fragments (a fragment is set under its key, and
// a later list wins).
func Values(fields map[string]string, fragments ...[]model.Fragment) map[string]any {
	values := map[string]any{}
	for key, value := range fields {
		if value != "" {
			values[key] = value
		}
	}
	for _, list := range fragments {
		for _, fr := range list {
			if fr != nil {
				values[fr.FragmentKey()] = fr
			}
		}
	}
	return values
}
