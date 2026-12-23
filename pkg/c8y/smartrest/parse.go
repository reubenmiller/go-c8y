package smartrest

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// ErrUnclosedQuote is the error of [Parse] for a payload which ends inside a
// quoted value. Test for it with errors.Is.
var ErrUnclosedQuote = errors.New("smartrest: unclosed quote")

// Parse returns every row of a payload in order. A reply of the platform can
// hold several rows, for example the pending operations. The quoting follows
// the direction of the template, see the package documentation; an unknown
// template is read with the rule of the platform. The text of the error rows
// 40, 41 and 50 is one value although it can have commas. Empty lines are
// skipped. With an error, which names the line where the row starts, the rows
// before it are returned too.
func Parse(payload []byte) ([]Record, error) {
	var records []Record
	p := parser{data: payload}
	for p.pos < len(p.data) {
		start := p.pos
		record, err := p.row()
		if err != nil {
			return records, fmt.Errorf("%w: line %d", err, 1+bytes.Count(payload[:start], []byte{'\n'}))
		}
		if record.ID != "" || len(record.Fields) > 0 {
			records = append(records, record)
		}
	}
	return records, nil
}

type parser struct {
	data []byte
	pos  int
}

// row reads the row which starts at the position, and its line break.
func (p *parser) row() (Record, error) {
	// The ID decides the rule of the other fields. A quoted ID is only
	// possible for an own template.
	id, more, err := p.field(true)
	if err != nil {
		return Record{}, err
	}
	record := Record{ID: id}
	downstream := true
	if t := templateByID(id); t != nil {
		record.Name = t.Name
		downstream = t.Direction == Downstream
	}
	if more && isErrorID(id) {
		record.Fields = p.errorFields(id)
		return record, nil
	}
	for more {
		var field string
		if field, more, err = p.field(downstream); err != nil {
			return Record{}, err
		}
		record.Fields = append(record.Fields, field)
	}
	return record, nil
}

// field reads one value and its delimiter. more is true when the delimiter is
// a comma, so that the row has another value.
func (p *parser) field(downstream bool) (value string, more bool, err error) {
	var out []byte
	quoted := false
	if downstream && p.peek(0) == '"' {
		p.pos++
		if out, err = p.quotedDownstream(); err != nil {
			return "", false, err
		}
	}
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		switch {
		case quoted:
			if c != '"' {
				out = append(out, c)
			} else if p.peek(1) == '"' {
				out = append(out, '"')
				p.pos++
			} else {
				quoted = false
			}
		case c == ',':
			p.pos++
			return string(out), true, nil
		case p.lineBreak(0) > 0:
			p.pos += p.lineBreak(0)
			return string(out), false, nil
		case c == '"' && !downstream:
			quoted = true
		default:
			out = append(out, c)
		}
		p.pos++
	}
	if quoted {
		return "", false, ErrUnclosedQuote
	}
	return string(out), false, nil
}

// quotedDownstream reads the rest of a quoted value of the platform, up to and
// with the closing quote.
func (p *parser) quotedDownstream() ([]byte, error) {
	var out []byte
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		switch {
		case c == '\\' && p.peek(1) == '"':
			// The platform does not escape a backslash: at the end of a row
			// this is a backslash and the closing quote. A backslash before
			// two quotes and more text is a row of a device with an own
			// template, the platform writes no quote without a backslash.
			if p.endOfRow(2) {
				p.pos += 2
				return append(out, c), nil
			}
			if p.peek(2) == '"' && p.pos+3 < len(p.data) && p.peek(3) != ',' && p.lineBreak(3) == 0 {
				out = append(out, c)
			} else {
				out = append(out, '"')
				p.pos++
			}
		case c == '"':
			if p.peek(1) != '"' {
				p.pos++
				return out, nil
			}
			out = append(out, '"')
			p.pos++
		default:
			out = append(out, c)
		}
		p.pos++
	}
	return nil, ErrUnclosedQuote
}

// endOfRow reports whether the text at the offset is the end of the payload, or
// a line break which is followed by the end of the payload or by a template ID
// of three or more digits.
func (p *parser) endOfRow(offset int) bool {
	if p.pos+offset >= len(p.data) {
		return true
	}
	n := p.lineBreak(offset)
	if n == 0 {
		return false
	}
	offset += n
	if p.pos+offset >= len(p.data) {
		return true
	}
	digits := 0
	for isDigit(p.peek(offset + digits)) {
		digits++
	}
	end := offset + digits
	return digits >= 3 && (p.pos+end >= len(p.data) || p.peek(end) == ',' || p.lineBreak(end) > 0)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// peek returns the byte at the offset from the position, and 0 behind the end.
func (p *parser) peek(offset int) byte {
	if i := p.pos + offset; i < len(p.data) {
		return p.data[i]
	}
	return 0
}

// lineBreak returns the length of the line break at the offset: 1 for LF, 2 for
// CR LF and 0 when there is none.
func (p *parser) lineBreak(offset int) int {
	switch {
	case p.peek(offset) == '\n':
		return 1
	case p.peek(offset) == '\r' && p.peek(offset+1) == '\n':
		return 2
	default:
		return 0
	}
}

// errorFields reads the fields of a row of s/e after its ID: the template and
// the unquoted text. The text of 50 can have line breaks: it goes on until a
// line which starts another error row.
func (p *parser) errorFields(id string) []string {
	line := p.line()
	template, message, hasMessage := strings.Cut(line, ",")
	if !hasMessage {
		return []string{template}
	}
	if id == "50" {
		var text strings.Builder
		text.WriteString(message)
		for p.pos < len(p.data) && !p.startsErrorRow() {
			text.WriteByte('\n')
			text.WriteString(p.line())
		}
		message = strings.TrimRight(text.String(), "\r\n")
	}
	return []string{template, message}
}

// line returns the text up to the next line break, and moves behind it.
func (p *parser) line() string {
	rest := p.data[p.pos:]
	line, _, found := bytes.Cut(rest, []byte{'\n'})
	p.pos += len(line)
	if found {
		p.pos++
		line = bytes.TrimSuffix(line, []byte{'\r'})
	}
	return string(line)
}

func (p *parser) startsErrorRow() bool {
	rest := p.data[p.pos:]
	return bytes.HasPrefix(rest, []byte("40,")) || bytes.HasPrefix(rest, []byte("41,")) || bytes.HasPrefix(rest, []byte("50,"))
}
