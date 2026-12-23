// Package refpart builds and reads the parts of a resolver reference.
//
// A reference is one string with its parts separated by ":". A name may hold a
// ":" itself, so a part which other parts follow is escaped, and the name of a
// "name:<name>" reference is everything after the prefix.
package refpart

import "strings"

// TypedName is the scheme of a lookup by name and type:
// "nameType:<escaped type>:<name>".
const TypedName = "nameType"

var (
	escaper = strings.NewReplacer("%", "%25", ":", "%3A")
	// only what Escape writes is read back, so any other "%" stays
	unescaper = strings.NewReplacer("%25", "%", "%3A", ":")
)

// Escape returns the part without a ":".
func Escape(part string) string { return escaper.Replace(part) }

// Unescape returns the part which Escape was given.
func Unescape(part string) string { return unescaper.Replace(part) }

// Name returns the reference of a name and an optional type.
func Name(name, typ string) string {
	if typ == "" {
		return "name:" + name
	}
	return TypedName + ":" + Escape(typ) + ":" + name
}

// SplitTypedName splits the text after "nameType:" into the name and the type.
func SplitTypedName(value string) (name, typ string, ok bool) {
	typ, name, ok = strings.Cut(value, ":")
	return name, Unescape(typ), ok
}
