// Package contentline reads and changes iCalendar and vCard texts line by line,
// so that everything that is not changed stays as it was written. Both formats
// have the same form of lines.
package contentline

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-ical"
)

// Component is what is between BEGIN and END, such as an event or a contact.
type Component struct {
	Name  string
	Parts []Part
}

// Part is a property, a component inside, or a line that is neither.
type Part struct {
	Raw string // with its folds, but without the last line break
	// Group is what stands before the name of a property in a vCard: item1 in
	// item1.TEL. Properties with the same group belong together.
	Group string
	Prop  *ical.Prop
	Child *Component
}

// ErrIncomplete means that the text does not have the component, or not its end.
var ErrIncomplete = errors.New("not a complete object")

// Card is the name of the component of a vCard. Its lines can have groups, and
// parameters without a name.
const Card = "VCARD"

// Read reads the first component with this name in data. What comes before and
// after it has no meaning.
func Read(data, name string) (*Component, error) {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	var stack []*Component
	for i := 0; i < len(lines); i++ {
		from, soft := i, name == Card && isQuotedPrintable(lines[i])
		parts := []string{lines[i]} // a photo has thousands
		for ; i+1 < len(lines); i++ {
			last, next := &parts[len(parts)-1], lines[i+1]
			if soft && strings.HasSuffix(*last, "=") {
				*last = strings.TrimSuffix(*last, "=")
				parts = append(parts, next)
			} else if next != "" && (next[0] == ' ' || next[0] == '\t') {
				parts = append(parts, next[1:])
			} else {
				break
			}
		}
		raw, plain := strings.Join(lines[from:i+1], "\r\n"), strings.Join(parts, "")
		group, prop := readLine(plain, name == Card)
		switch {
		case prop != nil && prop.Name == "BEGIN":
			c := &Component{Name: strings.ToUpper(strings.TrimSpace(prop.Value))}
			if len(stack) == 0 && c.Name != name {
				return nil, ErrIncomplete
			}
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.Parts = append(top.Parts, Part{Child: c})
			}
			stack = append(stack, c)
		case len(stack) == 0:
		case prop != nil && prop.Name == "END":
			top := stack[len(stack)-1]
			if strings.ToUpper(strings.TrimSpace(prop.Value)) != top.Name {
				return nil, ErrIncomplete
			}
			if stack = stack[:len(stack)-1]; len(stack) == 0 {
				return top, nil
			}
		case strings.TrimSpace(plain) != "":
			top := stack[len(stack)-1]
			top.Parts = append(top.Parts, Part{Raw: raw, Group: group, Prop: prop})
		}
	}
	return nil, ErrIncomplete
}

// isQuotedPrintable reports whether the value can go on in the next line,
// although that does not begin with a space: vCard 2.1 breaks such texts with a
// "=" at the end.
func isQuotedPrintable(line string) bool {
	head, _, ok := strings.Cut(line, ":")
	return ok && strings.Contains(strings.ToUpper(head), "QUOTED-PRINTABLE")
}

// readLine splits an unfolded line. The property is nil if it is none.
func readLine(s string, card bool) (group string, p *ical.Prop) {
	end := strings.IndexAny(s, ";:")
	if end <= 0 {
		return "", nil
	}
	name := s[:end]
	if at := strings.LastIndexByte(name, '.'); card && at >= 0 {
		group, name = name[:at], name[at+1:]
	}
	p = &ical.Prop{Name: strings.ToUpper(name), Params: ical.Params{}}
	for s = s[end:]; s[0] == ';'; {
		end := strings.IndexAny(s[1:], "=;:")
		if end < 0 {
			return "", nil
		}
		name, rest := s[1:1+end], s[1+end:]
		if rest[0] != '=' {
			if !card {
				return "", nil
			}
			p.Params.Add("", name) // vCard 2.1 leaves out TYPE= and ENCODING=
			s = rest
			continue
		}
		rest = rest[1:]
		for {
			var value string
			if strings.HasPrefix(rest, `"`) {
				var ok bool
				if value, rest, ok = strings.Cut(rest[1:], `"`); !ok {
					return "", nil
				}
			} else if end := strings.IndexAny(rest, ",;:"); end >= 0 {
				value, rest = rest[:end], rest[end:]
			}
			p.Params.Add(name, value)
			if !strings.HasPrefix(rest, ",") {
				break
			}
			rest = rest[1:]
		}
		if s = rest; s == "" {
			return "", nil
		}
	}
	if s[0] != ':' {
		return "", nil
	}
	p.Value = s[1:]
	return group, p
}

func (c *Component) String() string {
	var b strings.Builder
	c.write(&b)
	return b.String()
}

func (c *Component) write(b *strings.Builder) {
	b.WriteString("BEGIN:" + c.Name + "\r\n")
	for _, p := range c.Parts {
		if p.Child != nil {
			p.Child.write(b)
		} else {
			b.WriteString(p.Raw + "\r\n")
		}
	}
	b.WriteString("END:" + c.Name + "\r\n")
}

// Clone copies the lists. Properties are never changed in place, only replaced.
func (c *Component) Clone() *Component {
	out := &Component{Name: c.Name, Parts: make([]Part, len(c.Parts))}
	copy(out.Parts, c.Parts)
	for i, p := range out.Parts {
		if p.Child != nil {
			out.Parts[i].Child = p.Child.Clone()
		}
	}
	return out
}

// Children returns the components inside with this name.
func (c *Component) Children(name string) (out []*Component) {
	for _, p := range c.Parts {
		if p.Child != nil && p.Child.Name == name {
			out = append(out, p.Child)
		}
	}
	return out
}

// Get returns the first property with this name, or nil.
func (c *Component) Get(name string) *ical.Prop {
	for _, p := range c.Parts {
		if p.Prop != nil && p.Prop.Name == name {
			return p.Prop
		}
	}
	return nil
}

// Value returns the value of the first property with this name.
func (c *Component) Value(name string) string {
	if p := c.Get(name); p != nil {
		return p.Value
	}
	return ""
}

// Remove drops all properties with these names.
func (c *Component) Remove(names ...string) {
	c.Keep(func(p Part) bool {
		for _, name := range names {
			if p.Prop != nil && p.Prop.Name == name {
				return false
			}
		}
		return true
	})
}

// Keep drops the parts that are not wanted.
func (c *Component) Keep(wanted func(Part) bool) {
	var parts []Part
	for _, p := range c.Parts {
		if wanted(p) {
			parts = append(parts, p)
		}
	}
	c.Parts = parts
}

// Set replaces a property where it is, or adds it behind the others.
func (c *Component) Set(p *ical.Prop) {
	done := false
	c.Keep(func(old Part) bool { // removes what is there more than once
		if old.Prop == nil || old.Prop.Name != p.Name {
			return true
		}
		first := !done
		done = true
		return first
	})
	if !done {
		c.Add(p)
		return
	}
	for i, old := range c.Parts {
		if old.Prop != nil && old.Prop.Name == p.Name {
			c.Parts[i] = GroupPart(old.Group, p)
		}
	}
}

// Add puts a property behind the others.
func (c *Component) Add(p *ical.Prop) {
	at := 0
	for i, old := range c.Parts {
		if old.Child == nil {
			at = i + 1
		}
	}
	c.Insert(at, NewPart(p))
}

// Insert puts a part at an index of Parts.
func (c *Component) Insert(at int, p Part) {
	c.Parts = append(c.Parts[:at:at], append([]Part{p}, c.Parts[at:]...)...)
}

// NewProp returns a property without parameters.
func NewProp(name, value string) *ical.Prop {
	return &ical.Prop{Name: name, Params: ical.Params{}, Value: value}
}

// TextProp returns a property with an escaped text.
func TextProp(name, value string) *ical.Prop { return NewProp(name, Escape(value)) }

var escaper = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`)

// Escape writes a text so that nothing in it can end the line.
func Escape(s string) string {
	return escaper.Replace(Clean(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")))
}

// NewPart writes a property, with its parameters in the order of their names.
func NewPart(p *ical.Prop) Part { return GroupPart("", p) }

// GroupPart does the same for a property that belongs to a group.
func GroupPart(group string, p *ical.Prop) Part {
	var b strings.Builder
	if group != "" {
		b.WriteString(group + ".")
	}
	b.WriteString(p.Name)
	for _, name := range slices.Sorted(maps.Keys(p.Params)) {
		b.WriteString(";" + name)
		if name != "" {
			b.WriteByte('=')
		}
		for i, v := range p.Params[name] {
			if i > 0 {
				b.WriteByte(',')
			}
			v = strings.ReplaceAll(Line(v), `"`, "'")
			if strings.ContainsAny(v, ",;:") {
				v = `"` + v + `"`
			}
			b.WriteString(v)
		}
	}
	b.WriteString(":" + oneLine.Replace(p.Value))
	return Part{Raw: fold(b.String()), Group: group, Prop: p}
}

// oneLine is a second barrier: no value may start a new line, escaped or not.
var oneLine = strings.NewReplacer("\r", "", "\n", "")

// maxLine is the longest line in bytes, without its end (RFC 5545, 3.1).
const maxLine = 75

func fold(s string) string {
	var b strings.Builder
	for limit := maxLine; len(s) > limit; limit = maxLine - 1 { // the space counts
		end := limit
		for end > 1 && !utf8.RuneStart(s[end]) {
			end--
		}
		b.WriteString(s[:end] + "\r\n ")
		s = s[end:]
	}
	b.WriteString(s)
	return b.String()
}

// Clean removes control characters except line breaks and tabs.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
}

// Line makes one line of a text, for titles and names.
func Line(s string) string { return strings.Join(strings.Fields(Clean(s)), " ") }

// Unescape reads a text value. Unlike go-ical, it accepts commas that are not
// escaped, and keeps what it does not know.
func Unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		case '\\', ';', ',':
			b.WriteByte(s[i])
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
