package core

import (
	"errors"
	"fmt"
	"strings"
)

// ErrWrongKind is matched (errors.Is) by the error of a reference which names an
// object of another kind, for example the external id of a group where a device
// is needed. Use errors.As with [*WrongKindError] to get the id of the object.
var ErrWrongKind = errors.New("reference names an object of another kind")

// WrongKindError is the error of an "ext:" reference whose managed object is not
// of the kind which is looked up. It is not a not found error: a get-or-create
// must not create a second object for an external id which is taken. A resolver
// returns it wrapped in a [LookupError].
type WrongKindError struct {
	// Resource is the kind of resource looked up, e.g. "device".
	Resource string

	// Reference is the reference, e.g. "ext:c8y_Serial:ABC".
	Reference string

	// ID is the id of the managed object which the reference names.
	ID string
}

// Error names the reference, the managed object and the kind which was expected.
func (e *WrongKindError) Error() string {
	article := "a"
	if e.Resource != "" && strings.Contains("aeiou", e.Resource[:1]) {
		article = "an"
	}
	return fmt.Sprintf("%s: managed object %s is not %s %s", e.Reference, e.ID, article, e.Resource)
}

// Is reports whether target is [ErrWrongKind].
func (e *WrongKindError) Is(target error) bool { return target == ErrWrongKind }
