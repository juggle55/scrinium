package contentline

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/juggle55/scrinium/internal/phrase"
)

// Entry is an event or a contact from a file, ready to be stored on its own.
type Entry struct {
	UID, Title, Text string
	// Invented is true if the file has no UID. This one depends on the content.
	Invented bool
	Print    Print
}

// Problem is what cannot be taken over from a file.
type Problem struct {
	Title  string      `json:"title"` // empty if it has none
	Line   int         `json:"line"`  // where it begins, from 1
	Reason phrase.Text `json:"reason"`
}

// Contents is what a file has.
type Contents struct {
	Name, Color string // of the calendar, if the file says so
	Entries     []Entry
	Problems    []Problem
	Others      int // tasks and the like
}

// Block is a component as it stands in a file.
type Block struct {
	Name string
	Text string
	Line int // from 1
	// Broken means that the end is missing, or belongs to something else.
	Broken bool
}

// Group is what one outer component has, such as a VCALENDAR.
type Group struct {
	Head   []string // the lines between the blocks
	Blocks []Block
}

// Take finds the components called inner. If something is broken, it goes on
// with the next one: a file can have thousands, and one mistake. Without outer,
// there is one group.
func Take(data, outer string, inner ...string) (groups []Group) {
	t := taker{data: data, outer: outer, inner: inner}
	if outer == "" {
		t.groups = []Group{{}}
	}
	previous := ""
	for at, line := 0, 1; at < len(data); line++ {
		end := len(data)
		if n := strings.IndexByte(data[at:], '\n'); n >= 0 {
			end = at + n + 1
		}
		text := strings.TrimRight(data[at:end], "\r\n")
		t.line(text, previous, at, end, line)
		previous, at = text, end
	}
	t.close(len(data), true)
	return t.groups
}

type taker struct {
	data, outer string
	inner       []string
	groups      []Group
	open        []string // names of the components around the line
	from, begun int      // where the block begins, and in which line
}

func (t *taker) close(end int, broken bool) {
	if len(t.open) == 0 {
		return
	}
	g := &t.groups[len(t.groups)-1]
	g.Blocks = append(g.Blocks, Block{t.open[0], t.data[t.from:end], t.begun, broken})
	t.open = nil
}

func (t *taker) line(text, previous string, at, end, number int) {
	name, begins := boundary(text, "BEGIN:")
	switch {
	case begins && name == t.outer:
		t.close(at, true)
		t.groups = append(t.groups, Group{})
	case len(t.groups) == 0: // before the first one
	case begins && slices.Contains(t.inner, name) && !(len(t.open) > 0 && isAgent(previous)):
		t.close(at, true)
		t.open, t.from, t.begun = []string{name}, at, number
	case begins && len(t.open) > 0:
		t.open = append(t.open, name)
	case begins:
	default:
		name, ends := boundary(text, "END:")
		switch {
		case ends && len(t.open) == 0:
		case ends && name == t.open[len(t.open)-1]:
			if len(t.open) == 1 {
				t.close(end, false)
			} else {
				t.open = t.open[:len(t.open)-1]
			}
		case ends && slices.Contains(t.open, name):
			t.close(end, true)
		case ends:
			t.close(at, true)
		case len(t.open) == 0:
			g := &t.groups[len(t.groups)-1]
			g.Head = append(g.Head, text)
		}
	}
}

// isAgent reports whether a contact has another one inside (vCard 2.1).
func isAgent(line string) bool {
	return len(line) >= 5 && strings.EqualFold(line[:5], "AGENT")
}

func boundary(line, prefix string) (name string, ok bool) {
	if len(line) < len(prefix) || len(line) > 100 || !strings.EqualFold(line[:len(prefix)], prefix) {
		return "", false
	}
	return strings.ToUpper(strings.TrimSpace(line[len(prefix):])), true
}

// HeadValue returns the value of a property outside of the blocks.
func (g Group) HeadValue(name string) string {
	for _, line := range g.Head {
		if len(line) > len(name) && strings.EqualFold(line[:len(name)], name) {
			if _, p := readLine(line, false); p != nil && p.Name == name {
				return Line(Unescape(p.Value))
			}
		}
	}
	return ""
}

// Print is the same for two components that say the same.
type Print [sha256.Size]byte

// UID is for what has none: the same content gets the same one again.
func (p Print) UID() string { return hex.EncodeToString(p[:16]) + "@import" }

// Fingerprint leaves out the properties for which skip is true, and what
// servers change: the order, the case of names, the way of escaping, empty
// properties. Parameters are left out if skipParam says so.
func (c *Component) Fingerprint(skip, skipParam func(name string) bool) Print {
	var lines []string
	for _, p := range c.Parts {
		switch {
		case p.Child != nil:
			sum := p.Child.Fingerprint(skip, skipParam)
			lines = append(lines, "BEGIN:"+p.Child.Name+string(sum[:]))
		case p.Prop == nil:
			lines = append(lines, p.Raw)
		case !skip(p.Prop.Name):
			value := strings.TrimRight(Unescape(p.Prop.Value), ";\n ")
			if value == "" {
				continue
			}
			line := []string{strings.ToLower(p.Group), p.Prop.Name}
			for name, values := range p.Prop.Params {
				if name = strings.ToUpper(name); skipParam(name) {
					continue
				}
				for v := range strings.SplitSeq(strings.Join(values, ","), ",") {
					line = append(line, name+"="+strings.ToLower(v))
				}
			}
			slices.Sort(line[2:])
			lines = append(lines, strings.Join(append(line, value), "\x00"))
		}
	}
	slices.Sort(lines)
	return sha256.Sum256([]byte(strings.Join(lines, "\x01")))
}
