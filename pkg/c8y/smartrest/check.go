package smartrest

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ErrUnknownTemplate is the error of [Record.Check] for a template which is
// not in the catalog. Test for it with errors.Is.
var ErrUnknownTemplate = errors.New("smartrest: unknown template")

// layout is how the values of a row belong to the fields of its template.
type layout struct {
	// single holds the values of the fields which are not repeated. A row can
	// have fewer values than there are fields.
	single []string
	// repeated holds the values of the last field when it is repeated: one
	// value each, or the values of one group each.
	repeated [][]string
	// extra holds the values for which the template has no field.
	extra []string
}

func (t *Template) layout(values []string) layout {
	values = trimEmpty(values)
	singles, size := len(t.Fields), 0
	if singles > 0 && t.Fields[singles-1].Repeated {
		singles--
		size = max(len(t.Fields[singles].Fields), 1)
	}
	n := min(singles, len(values))
	l := layout{single: values[:n]}
	values = values[n:]
	if size == 0 {
		l.extra = values
		return l
	}
	for len(values) > 0 {
		n = min(size, len(values))
		l.repeated = append(l.repeated, values[:n])
		values = values[n:]
	}
	return l
}

// Check compares the row with the catalog. It returns an error for which
// errors.Is(err, ErrUnknownTemplate) is true for a template which the catalog
// does not know, and otherwise one error which lists every missing required
// field, value of a wrong type and surplus value. It does not change the row.
// Nothing calls Check by itself, so a program can send what the catalog does
// not know.
func (r Record) Check() error {
	t := templateByID(r.ID)
	if t == nil {
		return fmt.Errorf("%w: %q", ErrUnknownTemplate, r.ID)
	}
	l := t.layout(r.Fields)
	var problems []string
	for i, f := range t.Fields {
		if f.Repeated {
			problems = append(problems, f.checkRepeated(l.repeated)...)
			continue
		}
		value := ""
		if i < len(l.single) {
			value = l.single[i]
		}
		problems = append(problems, f.check(f.Name, value)...)
	}
	if len(l.extra) > 0 {
		problems = append(problems, fmt.Sprintf("too many values: %d, the template has %d fields", len(l.single)+len(l.extra), len(t.Fields)))
	}
	// the platform requires one of the two values of the signal strength
	if t.ID == "210" && r.Field("rssi") == "" && r.Field("ber") == "" {
		problems = append(problems, required("rssi or ber"))
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("smartrest: %s %s: %s", t.ID, t.Name, strings.Join(problems, "; "))
}

func (f Field) checkRepeated(items [][]string) []string {
	if len(items) == 0 {
		if f.Required {
			return []string{required(f.Name)}
		}
		return nil
	}
	var problems []string
	filled := false
	for i, item := range items {
		if f.Type != TypeGroup {
			filled = filled || item[0] != ""
			problems = append(problems, f.check(f.Name, item[0])...)
			continue
		}
		for j, sub := range f.Fields {
			value := ""
			if j < len(item) {
				value = item[j]
			}
			problems = append(problems, sub.check(fmt.Sprintf("%s[%d].%s", f.Name, i, sub.Name), value)...)
		}
	}
	if f.Type != TypeGroup && f.Required && !filled && len(problems) == 0 {
		problems = append(problems, required(f.Name))
	}
	return problems
}

func required(name string) string { return name + " is required" }

// check returns what is wrong with one value of the field.
func (f Field) check(name, value string) []string {
	if value == "" {
		// an empty value of a repeated field is reported for the field
		if f.Required && !f.Repeated {
			return []string{required(name)}
		}
		return nil
	}
	ok, kind := true, ""
	switch f.Type {
	case TypeNumber:
		n, err := strconv.ParseFloat(value, 64)
		ok, kind = err == nil && !math.IsNaN(n) && !math.IsInf(n, 0), "a number"
	case TypeInteger:
		_, err := strconv.ParseInt(value, 10, 64)
		ok, kind = err == nil, "an integer"
	case TypeBoolean:
		ok, kind = strings.EqualFold(value, "true") || strings.EqualFold(value, "false"), "a boolean"
	case TypeDate:
		_, err := time.Parse(time.RFC3339Nano, value)
		ok, kind = err == nil, "an RFC 3339 date"
	}
	if ok {
		return nil
	}
	return []string{fmt.Sprintf("%s is not %s: %q", name, kind, value)}
}
