package ics

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-ical"
)

// component is a part of a calendar object that keeps its lines as they were
// written, so that changing one leaves the others alone.
type component struct {
	name  string
	parts []part
}

// part is a property, a component inside, or a line that is neither.
type part struct {
	raw   string // with its folds, but without the last line break
	prop  *ical.Prop
	child *component
}

var errNotEditable = errors.New("not a calendar object that can be changed")

// readText reads the first calendar in data. What comes before and after it
// has no meaning.
func readText(data string) (*component, error) {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	var stack []*component
	for i := 0; i < len(lines); i++ {
		raw, plain := lines[i], lines[i]
		for i+1 < len(lines) && len(lines[i+1]) > 0 && (lines[i+1][0] == ' ' || lines[i+1][0] == '\t') {
			i++
			raw += "\r\n" + lines[i]
			plain += lines[i][1:]
		}
		prop := readLine(plain)
		switch {
		case prop != nil && prop.Name == "BEGIN":
			c := &component{name: strings.ToUpper(strings.TrimSpace(prop.Value))}
			if len(stack) == 0 && c.name != ical.CompCalendar {
				return nil, errNotEditable
			}
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.parts = append(top.parts, part{child: c})
			}
			stack = append(stack, c)
		case len(stack) == 0:
		case prop != nil && prop.Name == "END":
			top := stack[len(stack)-1]
			if strings.ToUpper(strings.TrimSpace(prop.Value)) != top.name {
				return nil, errNotEditable
			}
			if stack = stack[:len(stack)-1]; len(stack) == 0 {
				return top, nil
			}
		case strings.TrimSpace(plain) != "":
			top := stack[len(stack)-1]
			top.parts = append(top.parts, part{raw: raw, prop: prop})
		}
	}
	return nil, errNotEditable
}

// readLine splits an unfolded line, or returns nil if it is not a property.
func readLine(s string) *ical.Prop {
	end := strings.IndexAny(s, ";:")
	if end <= 0 {
		return nil
	}
	p := &ical.Prop{Name: strings.ToUpper(s[:end]), Params: ical.Params{}}
	for s = s[end:]; s[0] == ';'; {
		name, rest, ok := strings.Cut(s[1:], "=")
		if !ok {
			return nil
		}
		for {
			var value string
			if strings.HasPrefix(rest, `"`) {
				if value, rest, ok = strings.Cut(rest[1:], `"`); !ok {
					return nil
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
			return nil
		}
	}
	if s[0] != ':' {
		return nil
	}
	p.Value = s[1:]
	return p
}

func (c *component) String() string {
	var b strings.Builder
	c.write(&b)
	return b.String()
}

func (c *component) write(b *strings.Builder) {
	b.WriteString("BEGIN:" + c.name + "\r\n")
	for _, p := range c.parts {
		if p.child != nil {
			p.child.write(b)
		} else {
			b.WriteString(p.raw + "\r\n")
		}
	}
	b.WriteString("END:" + c.name + "\r\n")
}

// clone copies the lists. Properties are never changed in place, only replaced.
func (c *component) clone() *component {
	out := &component{name: c.name, parts: make([]part, len(c.parts))}
	copy(out.parts, c.parts)
	for i, p := range out.parts {
		if p.child != nil {
			out.parts[i].child = p.child.clone()
		}
	}
	return out
}

func (c *component) children(name string) (out []*component) {
	for _, p := range c.parts {
		if p.child != nil && p.child.name == name {
			out = append(out, p.child)
		}
	}
	return out
}

func (c *component) get(name string) *ical.Prop {
	for _, p := range c.parts {
		if p.prop != nil && p.prop.Name == name {
			return p.prop
		}
	}
	return nil
}

func (c *component) value(name string) string {
	if p := c.get(name); p != nil {
		return p.Value
	}
	return ""
}

func (c *component) remove(names ...string) {
	c.keep(func(p part) bool {
		for _, name := range names {
			if p.prop != nil && p.prop.Name == name {
				return false
			}
		}
		return true
	})
}

func (c *component) keep(wanted func(part) bool) {
	var parts []part
	for _, p := range c.parts {
		if wanted(p) {
			parts = append(parts, p)
		}
	}
	c.parts = parts
}

// set replaces a property where it is, or adds it behind the others.
func (c *component) set(p *ical.Prop) {
	done := false
	c.keep(func(old part) bool { // removes what is there more than once
		if old.prop == nil || old.prop.Name != p.Name {
			return true
		}
		first := !done
		done = true
		return first
	})
	if !done {
		c.add(p)
		return
	}
	for i, old := range c.parts {
		if old.prop != nil && old.prop.Name == p.Name {
			c.parts[i] = newPart(p)
		}
	}
}

func (c *component) add(p *ical.Prop) {
	at := 0
	for i, old := range c.parts {
		if old.child == nil {
			at = i + 1
		}
	}
	c.insert(at, newPart(p))
}

func (c *component) insert(at int, p part) {
	c.parts = append(c.parts[:at:at], append([]part{p}, c.parts[at:]...)...)
}

func newProp(name, value string) *ical.Prop {
	return &ical.Prop{Name: name, Params: ical.Params{}, Value: value}
}

func textProp(name, value string) *ical.Prop { return newProp(name, escape(value)) }

var escaper = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`)

// escape writes a text so that nothing in it can end the line.
func escape(s string) string {
	return escaper.Replace(clean(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")))
}

// newPart writes a property, with its parameters in the order of their names.
func newPart(p *ical.Prop) part {
	var b strings.Builder
	b.WriteString(p.Name)
	for _, name := range slices.Sorted(maps.Keys(p.Params)) {
		b.WriteString(";" + name + "=")
		for i, v := range p.Params[name] {
			if i > 0 {
				b.WriteByte(',')
			}
			v = strings.ReplaceAll(line(v), `"`, "'")
			if strings.ContainsAny(v, ",;:") {
				v = `"` + v + `"`
			}
			b.WriteString(v)
		}
	}
	b.WriteString(":" + oneLine.Replace(p.Value))
	return part{raw: fold(b.String()), prop: p}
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
