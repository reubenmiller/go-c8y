package op

import (
	"encoding/json"
	"iter"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// DocumentSource is implemented by every value that can be rendered as a
// stream of JSON documents: an op.Result and a pagination iterator. It lets a
// consumer such as a CLI render the outcome of any service call through one
// code path, without choosing an adapter per result type.
type DocumentSource interface {
	Documents() iter.Seq2[jsondoc.JSONDoc, error]
}

// Documents returns the result as a stream of JSON documents:
//
//   - a failed result yields its error once;
//   - a result with nothing to show yields nothing: dry runs and deferred
//     results (the request was not sent), 204 No Content and skipped results;
//   - Data implementing jsondoc.Unwrapper yields its document (if non-empty),
//     or one document per item when it is a JSON array (a collection);
//   - json.RawMessage / []byte Data yields it as is;
//   - any other Data is JSON-encoded (e.g. the map of a tenant-options call).
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (r Result[T]) Documents() iter.Seq2[jsondoc.JSONDoc, error] {
	// the logic is in a function which is not generic, so that it is compiled
	// once in this package and not in every package that uses the SDK
	return documents(r.Err, r.DryRun || r.IsDeferred(), r.Status, any(r.Data))
}

// documents is not inlined: an inlined copy would copy its closure into every
// caller, which is the wrapper of every Result instantiation.
//
//go:noinline
func documents(err error, skip bool, status Status, value any) iter.Seq2[jsondoc.JSONDoc, error] {
	return func(yield func(jsondoc.JSONDoc, error) bool) {
		if err != nil {
			yield(jsondoc.Empty(), err)
			return
		}
		if skip {
			return // dry run or deferred: nothing was received
		}
		switch status {
		case StatusNoContent, StatusSkipped:
			return
		}
		yieldValue(value, yield)
	}
}

// yieldValue yields the documents of the data of a result (see Result.Documents).
func yieldValue(value any, yield func(jsondoc.JSONDoc, error) bool) {
	switch data := value.(type) {
	case nil:
		return
	case DocumentSource:
		// e.g. a realtime stream: the result holds the source of documents
		for doc, err := range data.Documents() {
			if !yield(doc, err) {
				return
			}
		}
	case jsondoc.Unwrapper:
		yieldDocument(data.GetJSONDoc(), yield)
	case json.RawMessage:
		yieldBytes(data, yield)
	case []byte:
		yieldBytes(data, yield)
	default:
		raw, err := json.Marshal(data)
		if err != nil {
			yield(jsondoc.Empty(), err)
			return
		}
		if string(raw) != "null" {
			yieldBytes(raw, yield)
		}
	}
}

// yieldDocument yields the document, or one document per item when it is a
// JSON array (a collection): the plucked items of a collection response, like
// a page of a pagination iterator. An empty document yields nothing.
func yieldDocument(doc jsondoc.JSONDoc, yield func(jsondoc.JSONDoc, error) bool) {
	if len(doc.Raw()) == 0 {
		return
	}
	if value := doc.Get(); value.IsArray() {
		for _, item := range value.Array() {
			if !yield(jsondoc.New([]byte(item.Raw)), nil) {
				return
			}
		}
		return
	}
	yield(doc, nil)
}

// yieldBytes yields the JSON bytes as one document, unless they are empty.
func yieldBytes(raw []byte, yield func(jsondoc.JSONDoc, error) bool) {
	if len(raw) == 0 {
		return
	}
	yield(jsondoc.New(raw), nil)
}
