package source

import (
	"strings"
	"unicode"
)

// DefaultSchemes are the reference schemes understood by the SDK's resolvers.
// ParseRef keeps a value carrying one of them unchanged.
var DefaultSchemes = []string{"id", "name", "ext", "query", "devicename", "deviceext", "devicequery"}

// ParseRef turns free-form user input (for example a CLI flag value) into a
// resolver reference, using the convention every resolver in the SDK accepts:
//
//   - ""                 -> ""
//   - "12345"            -> "12345"           (all digits: an id)
//   - "name:dev01", "ext:c8y_Serial:ABC", "query:...", "id:1",
//     "devicename:dev01", "deviceext:...", "devicequery:..." -> unchanged
//   - "dev01"            -> "name:dev01"      (anything else is a name)
//   - "83001,1.0.0"      -> "83001"           (comma list: the first id wins,
//     otherwise the first non-empty part is a name)
//
// A reference whose value is only white space, such as "name: ", keeps it: it
// is looked up as it is, and is not turned into a reference without a value.
//
// extraSchemes adds service-specific schemes (e.g. "contextPath") that are
// kept unchanged as well.
func ParseRef(value string, extraSchemes ...string) string {
	given := value
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if hasScheme(value, extraSchemes) {
		if strings.IndexByte(value, ':') == len(value)-1 {
			return strings.TrimLeftFunc(given, unicode.IsSpace)
		}
		return value
	}
	if strings.Contains(value, ",") {
		name := ""
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if IsID(part) {
				return part
			}
			if name == "" {
				name = part
			}
		}
		if name == "" {
			return ""
		}
		value = name
		if hasScheme(value, extraSchemes) {
			return value
		}
	}
	if IsID(value) {
		return value
	}
	return "name:" + value
}

// IsID reports whether s looks like a Cumulocity id (non-empty, all digits).
func IsID(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func hasScheme(value string, extra []string) bool {
	idx := strings.IndexByte(value, ':')
	if idx <= 0 {
		return false
	}
	prefix := value[:idx]
	for _, s := range DefaultSchemes {
		if prefix == s {
			return true
		}
	}
	for _, s := range extra {
		if prefix == s {
			return true
		}
	}
	return false
}
