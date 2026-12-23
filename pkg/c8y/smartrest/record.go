package smartrest

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/mqttmsg"
)

// The topics of the static templates.
const (
	// TopicUpstream is where a device publishes rows. See [Topic] for child
	// devices and processing modes.
	TopicUpstream = "s/us"
	// TopicDownstream is where a device receives operations and replies.
	TopicDownstream = "s/ds"
	// TopicErrors is where the platform reports rows it could not process.
	TopicErrors = "s/e"
)

// timeLayout is RFC 3339 with milliseconds, as [Row] writes a time.
const timeLayout = "2006-01-02T15:04:05.000Z07:00"

// Record is one SmartREST row.
type Record struct {
	// ID is the template ID, the first value of the row.
	ID string
	// Name of the template in the catalog, empty for an unknown template.
	Name string
	// Fields are the values after the template ID.
	Fields []string
}

// Row builds a record. id is the number of a template or its name in the
// catalog, without regard to case. Values are written like this: a string as
// it is, integers in base 10, floats without an exponent, a bool as true or
// false, a time.Time as RFC 3339 with milliseconds, nil and an empty string as
// an empty field, a []string as several fields, and anything else with
// fmt.Sprint. Row does not check the values, see [Record.Check].
func Row(id string, values ...any) Record {
	r := Record{ID: id}
	if t := findTemplate(id); t != nil {
		r.ID, r.Name = t.ID, t.Name
	}
	for _, value := range values {
		switch v := value.(type) {
		case []string:
			r.Fields = append(r.Fields, v...)
		default:
			r.Fields = append(r.Fields, formatValue(v))
		}
	}
	return r
}

func formatValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	case time.Time:
		return v.Format(timeLayout)
	default:
		// integers and booleans are written by Sprint as required
		return fmt.Sprint(v)
	}
}

// Encode writes rows, joined with a line feed. Trailing empty values of a row
// are left out, and a row without values is only its ID. The quoting follows
// the direction of the template, see the package documentation.
func Encode(records ...Record) []byte {
	var buf []byte
	for i, r := range records {
		if i > 0 {
			buf = append(buf, '\n')
		}
		buf = appendRow(buf, r)
	}
	return buf
}

func appendRow(buf []byte, r Record) []byte {
	downstream := false
	if t := templateByID(r.ID); t != nil {
		downstream = t.Direction == Downstream
	}
	// The error rows of s/e have an unquoted free text.
	raw := isErrorID(r.ID)
	fields := trimEmpty(r.Fields)
	buf = appendField(buf, r.ID, downstream, raw)
	for _, field := range fields {
		buf = append(buf, ',')
		buf = appendField(buf, field, downstream, raw)
	}
	return buf
}

func appendField(buf []byte, v string, downstream, raw bool) []byte {
	quote := !raw && strings.ContainsAny(v, "\",\r\n")
	if !raw && !downstream {
		quote = quote || strings.HasPrefix(v, " ") || strings.HasSuffix(v, " ")
	}
	if !quote {
		return append(buf, v...)
	}
	escaped := `""`
	if downstream {
		escaped = `\"`
	}
	buf = append(buf, '"')
	buf = append(buf, strings.ReplaceAll(v, `"`, escaped)...)
	return append(buf, '"')
}

// trimEmpty returns the values without the trailing empty ones.
func trimEmpty(values []string) []string {
	n := len(values)
	for n > 0 && values[n-1] == "" {
		n--
	}
	return values[:n]
}

func isErrorID(id string) bool {
	return id == "40" || id == "41" || id == "50"
}

// String returns the encoded row.
func (r Record) String() string {
	return string(appendRow(nil, r))
}

// Field returns the first value of the named field of the template, without
// regard to case. It returns an empty string when the template is unknown, has
// no such field or the row has no value for it. For a field inside a group use
// the JSON of the record, or Fields.
func (r Record) Field(name string) string {
	t := templateByID(r.ID)
	if t == nil {
		return ""
	}
	for i, f := range t.Fields {
		if strings.EqualFold(f.Name, name) {
			if f.Type != TypeGroup && i < len(r.Fields) {
				return r.Fields[i]
			}
			return ""
		}
	}
	return ""
}

// Message returns the rows as a message for the topic s/us. Set the topic of
// the result with [Topic] to send them for a child device or with another
// processing mode.
func Message(records ...Record) mqttmsg.Message {
	return mqttmsg.Message{Topic: TopicUpstream, Payload: Encode(records...)}
}

// Topic returns the topic on which a device publishes rows: s/us for the
// default and the persistent processing mode, t/us for transient, q/us for
// quiescent and c/us for CEP, followed by /<childID> when a child ID is given.
// A child ID must not have /, + or #; Topic does not check it.
func Topic(childID string, mode types.ProcessingMode) string {
	topic := TopicUpstream
	switch mode {
	case types.ProcessingModeTransient:
		topic = "t/us"
	case types.ProcessingModeQuiescent:
		topic = "q/us"
	case types.ProcessingModeCEP:
		topic = "c/us"
	}
	if childID != "" {
		topic += "/" + childID
	}
	return topic
}
