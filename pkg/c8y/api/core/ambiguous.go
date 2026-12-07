package core

import (
	"errors"
	"fmt"
	"strings"
)

// ErrAmbiguous is matched (errors.Is) by the error of a lookup by name, query
// or similar which found more than one resource, for any resource (a user, a
// tenant, an asset, ...). Use errors.As with [*AmbiguousError] to get the
// resource, the reference and the ids of the matches.
var ErrAmbiguous = errors.New("reference matches more than one resource")

// AmbiguousError is the error of a lookup which matched more than one
// resource, so the reference cannot be resolved to a single id. It matches
// [ErrAmbiguous]. A resolver returns it wrapped in a [LookupError].
//
//	var ambiguous *core.AmbiguousError
//	if errors.As(err, &ambiguous) {
//		fmt.Println(ambiguous.Resource, ambiguous.Reference, ambiguous.Matches)
//	}
type AmbiguousError struct {
	// Resource is the kind of resource looked up, e.g. "user".
	Resource string

	// Reference is the reference which matched several resources, e.g. a name
	// or "name:device01".
	Reference string

	// Matches are the ids of the resources found. A resolver which stops
	// looking after the first few matches lists only these.
	Matches []string

	msg string
}

// NewAmbiguousError returns the error of a lookup of the resource which
// matched more than one resource. The message is the given format, so the text
// of an existing error does not change. With an empty format the message is
// `ambiguous <resource> "<reference>": <n> matches (<ids>)`, which lists at
// most five ids.
func NewAmbiguousError(resource, reference string, matches []string, format string, args ...any) *AmbiguousError {
	e := &AmbiguousError{Resource: resource, Reference: reference, Matches: matches}
	if format != "" {
		e.msg = fmt.Sprintf(format, args...)
	}
	return e
}

// Error describes the ambiguous lookup: the reference, and the ids (the first
// five) of the matches.
func (e *AmbiguousError) Error() string {
	if e.msg != "" {
		return e.msg
	}
	ids := make([]string, 0, len(e.Matches))
	for i, id := range e.Matches {
		if i == 5 {
			ids = append(ids, "...")
			break
		}
		ids = append(ids, id)
	}
	return fmt.Sprintf("ambiguous %s %q: %d matches (%s)", e.Resource, e.Reference, len(e.Matches), strings.Join(ids, ", "))
}

// Is reports whether target is [ErrAmbiguous].
func (e *AmbiguousError) Is(target error) bool { return target == ErrAmbiguous }

// IsAmbiguous reports whether err is (or wraps) the error of a lookup which
// matched more than one resource.
func IsAmbiguous(err error) bool {
	return errors.Is(err, ErrAmbiguous)
}
