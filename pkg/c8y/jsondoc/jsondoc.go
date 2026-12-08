package jsondoc

import (
	"encoding/json"
	"iter"
	"log/slog"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// JSONDoc is a JSON document which is read with gjson paths and changed with
// sjson. It keeps the bytes of the response and does not decode them into a
// struct. A JSONDoc is a value: Set and Delete return a new document.
type JSONDoc struct {
	raw []byte
}

// New wraps raw as a JSONDoc. It does not copy raw, so the caller must not
// change it afterwards.
func New(raw []byte) JSONDoc {
	return JSONDoc{raw: raw}
	// return JSONDoc{raw: append([]byte(nil), raw...)}
}

// Empty returns the document {}.
func Empty() JSONDoc {
	return JSONDoc{raw: []byte(`{}`)}
}

// Bytes returns a copy of the document. Use Raw to avoid the copy.
func (d JSONDoc) Bytes() []byte {
	return append([]byte(nil), d.raw...)
}

// String returns the document as JSON text, or "" for an empty document. It
// makes fmt print a document, and every view that embeds one, as JSON instead
// of a list of byte numbers:
//
//	fmt.Println(alarm) // {"id":"1"}
func (d JSONDoc) String() string {
	return string(d.raw)
}

// LogValue implements slog.LogValuer. A slog.JSONHandler writes the document
// as an embedded JSON object and a slog.TextHandler writes it as JSON text,
// instead of a list of byte numbers:
//
//	slog.Info("created", "alarm", alarm) // "alarm":{"id":"1"}
func (d JSONDoc) LogValue() slog.Value {
	if len(d.raw) == 0 {
		return slog.StringValue("")
	}
	return slog.AnyValue(json.RawMessage(d.raw))
}

// Raw returns the underlying bytes without copying.
// The caller must not modify the returned slice.
func (d JSONDoc) Raw() []byte {
	return d.raw
}

// MarshalJSON implements json.Marshaler to allow JSONDoc to be
// marshalled by returning the raw bytes directly
func (d JSONDoc) MarshalJSON() ([]byte, error) {
	return d.raw, nil
}

// UnmarshalJSON implements json.Unmarshaler to allow JSONDoc to be
// unmarshaled by simply assigning the raw bytes rather than parsing
func (d *JSONDoc) UnmarshalJSON(data []byte) error {
	d.raw = append([]byte(nil), data...)
	return nil
}

// Get returns the value at the gjson path, for example "c8y_Battery.level".
// Without a path, or with an empty one, it returns the whole document. A
// missing path returns a result for which Exists is false.
func (d JSONDoc) Get(path ...string) gjson.Result {
	if len(path) == 0 || path[0] == "" {
		return gjson.ParseBytes(d.raw)
	}
	return gjson.GetBytes(d.raw, path[0])
}

// Exists reports whether the gjson path is present in the document.
func (d JSONDoc) Exists(path string) bool {
	return d.Get(path).Exists()
}

// GetJSONDoc returns the document itself. It lets a JSONDoc satisfy Unwrapper.
func (d JSONDoc) GetJSONDoc() JSONDoc {
	return d
}

// Length returns the number of items of an array document, 1 for any other
// document and 0 for an empty one.
func (d JSONDoc) Length() int {
	if len(d.raw) == 0 {
		return 0
	}
	res := gjson.ParseBytes(d.raw)
	if res.IsArray() {
		return len(res.Array())
	}
	return 1
}

// Set returns a copy of the document with the value set at the sjson path. The
// receiver is not changed.
func (d JSONDoc) Set(path string, value any) (JSONDoc, error) {
	out, err := sjson.SetBytes(d.raw, path, value)
	if err != nil {
		return JSONDoc{}, err
	}
	return JSONDoc{raw: out}, nil
}

// Delete returns a copy of the document without the value at the sjson path.
// The receiver is not changed.
func (d JSONDoc) Delete(path string) (JSONDoc, error) {
	out, err := sjson.DeleteBytes(d.raw, path)
	if err != nil {
		return JSONDoc{}, err
	}
	return JSONDoc{raw: out}, nil
}

// Iter yields each item of an array document, or the document itself for an
// object. Any other document yields nothing.
func (d JSONDoc) Iter() iter.Seq[JSONDoc] {
	root := gjson.ParseBytes(d.raw)

	if root.IsObject() {
		return func(yield func(JSONDoc) bool) {
			yield(JSONDoc{raw: []byte(root.Raw)})
		}
	}

	if root.IsArray() {
		return func(yield func(JSONDoc) bool) {
			root.ForEach(func(_, v gjson.Result) bool {
				return yield(JSONDoc{raw: []byte(v.Raw)})
			})
		}
	}

	// Return empty iterator for invalid JSON
	return func(yield func(JSONDoc) bool) {}
}

// IterBytes returns an iterator that yields items as ByteProvider interface.
// This satisfies the types.CollectionIterator interface.
func (d JSONDoc) IterBytes() iter.Seq[types.ByteProvider] {
	return func(yield func(types.ByteProvider) bool) {
		for doc := range d.Iter() {
			if !yield(doc) {
				return
			}
		}
	}
}

// DecodeIter transforms an iterator of types that embed JSONDoc by JSON unmarshaling to type T.
// Items that fail to unmarshal are skipped.
// Works with both iter.Seq[JSONDoc] and iter.Seq[jsonmodels.X] (any type embedding JSONDoc).
// The input type is inferred from the iterator, you only need to specify the output type.
// Example: jsondoc.DecodeIter[CustomModel](iterator.Items())
// Example: jsondoc.DecodeIter[CustomModel](result.Data.Iter())
func DecodeIter[T any, F Unwrapper](seq iter.Seq[F]) iter.Seq[*T] {
	return func(yield func(*T) bool) {
		for doc := range seq {
			v, err := decodePtr[T](doc.GetJSONDoc())
			if err != nil {
				continue
			}
			if !yield(v) {
				return
			}
		}
	}
}

// DecodeIterErr transforms an iterator of types that embed JSONDoc by JSON unmarshaling to type T.
// Unlike DecodeIter, this yields both the value and any decoding error, allowing callers to handle errors.
// Works with both iter.Seq[JSONDoc] and iter.Seq[jsonmodels.X] (any type embedding JSONDoc).
// The input type is inferred from the iterator, you only need to specify the output type.
// Example: for item, err := range jsondoc.DecodeIterErr[CustomModel](iterator.Items()) { }
func DecodeIterErr[T any, F Unwrapper](seq iter.Seq[F]) iter.Seq2[*T, error] {
	return func(yield func(*T, error) bool) {
		for doc := range seq {
			v, err := decodePtr[T](doc.GetJSONDoc())
			if !yield(v, err) {
				return
			}
		}
	}
}

// DecodeSeq2 transforms an error-aware iterator (Seq2) of types that embed JSONDoc by JSON unmarshaling to type T.
// This propagates both input sequence errors and decoding errors.
// Use this with iterator.Items() which returns Seq2[T, error].
// Example: for item, err := range jsondoc.DecodeSeq2[CustomModel](iterator.Items()) { }
func DecodeSeq2[T any, F Unwrapper](seq iter.Seq2[F, error]) iter.Seq2[*T, error] {
	return func(yield func(*T, error) bool) {
		for doc, err := range seq {
			if err != nil {
				// Propagate input errors
				if !yield(nil, err) {
					return
				}
				continue
			}
			// Decode and yield (may have decoding error)
			v, err := decodePtr[T](doc.GetJSONDoc())
			if !yield(v, err) {
				return
			}
		}
	}
}

// Unwrapper is a constraint for types that can provide access to their embedded JSONDoc.
type Unwrapper interface {
	GetJSONDoc() JSONDoc
}

// IterWith transforms an iterator of types that embed JSONDoc using a constructor function.
// Works with both iter.Seq[JSONDoc] and iter.Seq[jsonmodels.X] (any type embedding JSONDoc).
// Example: jsondoc.IterWith(result.Data.Iter(), jsonmodels.NewMicroservice)
// Example: jsondoc.IterWith(iterator.Items(), customConstructor)
func IterWith[F Unwrapper, T any](seq iter.Seq[F], constructor func([]byte) T) iter.Seq[T] {
	return func(yield func(T) bool) {
		for doc := range seq {
			item := constructor(doc.GetJSONDoc().Bytes())
			if !yield(item) {
				return
			}
		}
	}
}

// IterWithErr transforms an iterator of types that embed JSONDoc using a fallible constructor.
// Items that fail to construct are skipped (similar to DecodeIter behaviour).
// Works with both iter.Seq[JSONDoc] and iter.Seq[jsonmodels.X] (any type embedding JSONDoc).
// Example: jsondoc.IterWithErr(result.Data.Iter(), parseCustomModel)
// Example: jsondoc.IterWithErr(iterator.Items(), parseCustomModel)
func IterWithErr[F Unwrapper, T any](seq iter.Seq[F], constructor func([]byte) (T, error)) iter.Seq[T] {
	return func(yield func(T) bool) {
		for doc := range seq {
			item, err := constructor(doc.GetJSONDoc().Bytes())
			if err != nil {
				continue // Skip items that fail to construct
			}
			if !yield(item) {
				return
			}
		}
	}
}

// IterToChan sends the values of seq on the returned channel and closes it
// when seq ends. The goroutine which feeds the channel ends only when the
// caller has read every value, so read the channel to the end.
func IterToChan[T any](seq iter.Seq[T]) <-chan T {
	ch := make(chan T)

	go func() {
		defer close(ch)
		for v := range seq {
			ch <- v
		}
	}()

	return ch
}

// Facade is embedded in the response views of package jsonmodels. It adds the
// JSONDoc methods (Get, Exists, Decode, GetAs and the others) to each view.
type Facade struct {
	JSONDoc
}

// GetJSONDoc returns the embedded JSONDoc. This allows Facade types to satisfy the Unwrapper interface.
func (f Facade) GetJSONDoc() JSONDoc {
	return f.JSONDoc
}

// decodePtr decodes d into a new T.
func decodePtr[T any](d JSONDoc) (*T, error) {
	var out T
	if err := json.Unmarshal(d.raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
