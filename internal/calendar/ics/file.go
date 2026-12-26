package ics

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	propCalendarName  = "X-WR-CALNAME"
	propCalendarColor = "X-APPLE-CALENDAR-COLOR"
	compJournal       = "VJOURNAL"

	ownParams = "X-SCRINIUM-"
)

// --- reading files -------------------------------------------------------------------

// ReadFile takes a file with any number of events apart into objects that can be
// stored. Nobody is invited or answered by storing them, whatever the server
// does by itself.
func ReadFile(data string, now time.Time) contentline.Contents {
	return readFile(data, ical.CompEvent, now)
}

// ReadTasks does the same for the tasks in a file.
func ReadTasks(data string, now time.Time) contentline.Contents {
	return readFile(data, ical.CompToDo, now)
}

func readFile(data, component string, now time.Time) (out contentline.Contents) {
	for _, g := range contentline.Take(data, ical.CompCalendar, ical.CompEvent, ical.CompToDo, compJournal, ical.CompFreeBusy, ical.CompTimezone) {
		out.Name = cmp.Or(out.Name, g.HeadValue(propCalendarName))
		out.Color = cmp.Or(out.Color, g.HeadValue(propCalendarColor))
		readGroup(g, component, now, &out)
	}
	return out
}

// IsFile reports whether a text begins as a calendar does. A page that says that there is none
// has one mistake after the other, but no calendar.
func IsFile(data string) bool {
	line, _, _ := strings.Cut(strings.TrimSpace(data), "\n")
	return strings.EqualFold(strings.TrimSpace(line), "BEGIN:VCALENDAR")
}

// RefreshInterval returns how often a file wants to be loaded again (RFC 7986, section 5.7, and
// what was there before), or 0.
func RefreshInterval(data string) time.Duration {
	for _, g := range contentline.Take(data, ical.CompCalendar, ical.CompEvent, ical.CompToDo, compJournal, ical.CompFreeBusy, ical.CompTimezone) {
		for _, name := range []string{"REFRESH-INTERVAL", "X-PUBLISHED-TTL"} {
			if d, ok := parseDuration(g.HeadValue(name)); ok && d > 0 {
				return d
			}
		}
	}
	return 0
}

// fileEvent is one VEVENT or VTODO of a file.
type fileEvent struct {
	block contentline.Block
	c     *contentline.Component
}

func (e fileEvent) problem(reason phrase.Phrase) contentline.Problem {
	return contentline.Problem{Title: titleOf(e.c), Line: e.block.Line, Reason: reason.Say()}
}

func titleOf(c *contentline.Component) string {
	if c == nil {
		return ""
	}
	return shorten(contentline.Line(contentline.Unescape(c.Value(ical.PropSummary))), 100)
}

func readGroup(g contentline.Group, component string, now time.Time, out *contentline.Contents) {
	zones := map[string]*contentline.Component{}
	byUID := map[string][]fileEvent{}
	var order []string
	for _, b := range g.Blocks {
		switch b.Name {
		case component:
		case ical.CompEvent, ical.CompToDo:
			continue // ReadFile or ReadTasks has them
		case ical.CompTimezone:
			if c, err := contentline.Read(b.Text, b.Name); err == nil && !b.Broken {
				zones[c.Value(ical.PropTimezoneID)] = c
			}
			continue
		default:
			if component == ical.CompEvent {
				out.Others++
			}
			continue
		}
		c, err := contentline.Read(b.Text, b.Name)
		if err != nil || b.Broken {
			c, _ = contentline.Read(b.Text+"\r\nEND:"+b.Name, b.Name) // for the title
			out.Problems = append(out.Problems, fileEvent{b, c}.problem(phrase.ImportDamaged))
			continue
		}
		key := c.Value(ical.PropUID)
		if strings.TrimSpace(key) == "" {
			key = "\x00" + strconv.Itoa(b.Line) // stays alone
		}
		if byUID[key] == nil {
			order = append(order, key)
		}
		byUID[key] = append(byUID[key], fileEvent{b, c})
	}
	for _, key := range order {
		entry, problems := join(byUID[key], g, zones, now)
		out.Problems = append(out.Problems, problems...)
		if entry != nil {
			out.Entries = append(out.Entries, *entry)
		}
	}
}

// join makes one object of an event and its changed occurrences.
func join(list []fileEvent, g contentline.Group, zones map[string]*contentline.Component, now time.Time) (entry *contentline.Entry, problems []contentline.Problem) {
	first := list[0]
	entry = &contentline.Entry{UID: first.c.Value(ical.PropUID)}
	cal := &contentline.Component{Name: ical.CompCalendar}
	cal.Add(contentline.NewProp(ical.PropVersion, "2.0"))
	cal.Add(contentline.NewProp(ical.PropProductID, cmp.Or(g.HeadValue(ical.PropProductID), "-//Scrinium//Scrinium//EN")))
	if scale := g.HeadValue(ical.PropCalendarScale); scale != "" {
		cal.Add(contentline.NewProp(ical.PropCalendarScale, scale))
	}
	seen := map[string]contentline.Print{}
	missing := false
	used := map[string]bool{}
	for _, e := range list {
		clean(e.c)
		id := ""
		if p := e.c.Get(ical.PropRecurrenceID); p != nil {
			id = p.Value
		}
		sum := print(e.c)
		if before, twice := seen[id]; twice {
			if before != sum {
				problems = append(problems, e.problem(phrase.ImportTwice))
			}
			continue
		}
		seen[id] = sum
		if id == "" {
			first = e // its title is the one of the series
		}
		if e.c.Get(ical.PropDateTimeStamp) == nil { // RustiCal refuses events without it
			e.c.Add(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
		}
		for name := range zoneNames(e.c) {
			if used[name] {
				continue
			}
			used[name] = true
			if zone := zones[name]; zone != nil {
				cal.Insert(firstChild(cal), contentline.Part{Child: zone})
			} else {
				missing = missing || location(name) != nil
			}
		}
		cal.Parts = append(cal.Parts, contentline.Part{Child: e.c})
	}
	entry.Title = titleOf(first.c)
	if strings.TrimSpace(entry.UID) == "" {
		entry.UID, entry.Invented = print(first.c).UID(), true
		first.c.Set(contentline.NewProp(ical.PropUID, entry.UID))
	}
	entry.Text = cal.String()
	if len(entry.Text) > maxSize {
		return nil, append(problems, first.problem(phrase.ImportTooLarge))
	}
	if first.c.Name == ical.CompToDo {
		if task, err := ParseTask(entry.Text); err != nil || task == nil || task.UID != entry.UID {
			return nil, append(problems, first.problem(phrase.ImportDamaged))
		}
		if missing {
			if e, err := newTaskEditor(entry.Text, now); err == nil && e.addZones() == nil {
				entry.Text = e.cal.String()
			}
		}
	} else if obj, err := Parse(entry.Text); err != nil || obj.UID != entry.UID {
		return nil, append(problems, first.problem(phrase.ImportDamaged))
	} else if missing {
		if e, err := newEditor(entry.Text, now); err == nil && e.addZones() == nil {
			entry.Text = e.cal.String()
		}
	}
	entry.Print, _ = Print(entry.Text)
	return entry, problems
}

// clean removes what Scrinium notes for itself, and tells servers that send
// invitations and answers by themselves not to do so (RFC 6638, 7.1). Who takes
// part counts as told by the program that the file comes from.
func clean(c *contentline.Component) {
	withoutOwn(c)
	if c.Get(ical.PropOrganizer) == nil {
		return
	}
	for i, part := range c.Parts {
		if p := part.Prop; p != nil && (p.Name == ical.PropAttendee || p.Name == ical.PropOrganizer) && !strings.EqualFold(p.Params.Get(paramAgent), "CLIENT") {
			c.Parts[i] = contentline.NewPart(withParams(p, func(params ical.Params) { params.Set(paramAgent, "CLIENT") }))
		}
	}
}

func withoutOwn(c *contentline.Component) {
	for i, part := range c.Parts {
		if part.Child != nil {
			withoutOwn(part.Child)
		}
		if part.Prop == nil {
			continue
		}
		for name := range part.Prop.Params {
			if strings.HasPrefix(strings.ToUpper(name), ownParams) {
				c.Parts[i] = contentline.NewPart(withParams(part.Prop, func(params ical.Params) {
					for name := range params {
						if strings.HasPrefix(strings.ToUpper(name), ownParams) {
							delete(params, name)
						}
					}
				}))
				break
			}
		}
	}
}

// zoneNames returns the time zones that a component names.
func zoneNames(c *contentline.Component) map[string]bool {
	out := map[string]bool{}
	for _, part := range c.Parts {
		if part.Child != nil {
			for name := range zoneNames(part.Child) {
				out[name] = true
			}
		} else if part.Prop != nil {
			if name := part.Prop.Params.Get(ical.ParamTimezoneID); name != "" {
				out[name] = true
			}
		}
	}
	return out
}

// Print is the same for two objects with the same events and tasks. When they were
// written does not count: Google says the time of the export.
func Print(data string) (sum contentline.Print, ok bool) {
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil {
		return sum, false
	}
	return printAll(cal), true
}

func printAll(cal *contentline.Component) contentline.Print {
	events := &contentline.Component{Name: ical.CompCalendar}
	for _, c := range eventsAndTasks(cal) {
		events.Parts = append(events.Parts, contentline.Part{Child: c})
	}
	return print(events)
}

func print(c *contentline.Component) contentline.Print {
	return c.Fingerprint(
		func(name string) bool {
			return slices.Contains([]string{ical.PropDateTimeStamp, ical.PropCreated, ical.PropLastModified}, name)
		},
		func(name string) bool { return name == paramAgent || strings.HasPrefix(name, ownParams) })
}

// --- writing files -------------------------------------------------------------------

// File writes many objects as one calendar. Each has to be shown to Look first,
// because the descriptions of the time zones come before the events.
type File struct {
	Name, Color string
	Now         time.Time
	zones       map[string]*fileZone
}

// fileZone is a time zone that at least one object describes.
type fileZone struct {
	versions []zoneVersion
	year     int // of the first event
}

type zoneVersion struct {
	name string // in the file
	sum  contentline.Print
	c    *contentline.Component
}

// Look notes the time zones of an object.
func (f *File) Look(data string) {
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil {
		return
	}
	if f.zones == nil {
		f.zones = map[string]*fileZone{}
	}
	for _, c := range cal.Children(ical.CompTimezone) {
		id := c.Value(ical.PropTimezoneID)
		z := f.zones[id]
		if z == nil {
			z = &fileZone{year: 9999}
			f.zones[id] = z
		}
		sum := print(c)
		if !slices.ContainsFunc(z.versions, func(v zoneVersion) bool { return v.sum == sum }) {
			name := id
			for n := len(z.versions) + 1; n > 1 && (name == id || f.zones[name] != nil); n++ {
				name = fmt.Sprintf("%s (%d)", id, n)
			}
			z.versions = append(z.versions, zoneVersion{name, sum, c})
		}
	}
	for _, c := range cal.Children(ical.CompEvent) {
		if p := c.Get(ical.PropDateTimeStart); p != nil && len(p.Value) >= 4 {
			if z := f.zones[p.Params.Get(ical.ParamTimezoneID)]; z != nil {
				if year, err := strconv.Atoi(p.Value[:4]); err == nil {
					z.year = min(z.year, year)
				}
			}
		}
	}
}

// Begin writes what comes before the events.
func (f *File) Begin(w io.Writer) error {
	head := &contentline.Component{Name: ical.CompCalendar}
	head.Add(contentline.NewProp(ical.PropVersion, "2.0"))
	head.Add(contentline.NewProp(ical.PropProductID, "-//Scrinium//Scrinium//EN"))
	head.Add(contentline.TextProp(propCalendarName, f.Name))
	if f.Color != "" {
		head.Add(contentline.TextProp(propCalendarColor, f.Color))
	}
	for _, id := range slices.Sorted(maps.Keys(f.zones)) {
		z := f.zones[id]
		if len(z.versions) > 1 {
			// Everyone knows the usual zones by their names, but the descriptions
			// can begin with different years. One for all of them is the answer.
			if loc := named(id); loc != nil && z.year < 9999 {
				if c, err := writeZone(loc, time.Date(z.year, 1, 1, 0, 0, 0, 0, time.UTC), f.Now); err == nil {
					c.Set(contentline.NewProp(ical.PropTimezoneID, id))
					z.versions = []zoneVersion{{name: id, c: c}}
				}
			}
		}
		for _, v := range z.versions {
			if v.name != id {
				v.c = v.c.Clone()
				v.c.Set(contentline.NewProp(ical.PropTimezoneID, v.name))
			}
			head.Parts = append(head.Parts, contentline.Part{Child: v.c})
		}
	}
	_, err := io.WriteString(w, strings.TrimSuffix(head.String(), "END:"+ical.CompCalendar+"\r\n"))
	return err
}

// Add writes an object. What is no calendar object is left out: it would make
// the whole file unreadable.
func (f *File) Add(w io.Writer, data string) error {
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil {
		return nil
	}
	renamed := map[string]string{}
	for _, c := range cal.Children(ical.CompTimezone) {
		id := c.Value(ical.PropTimezoneID)
		if z := f.zones[id]; z != nil && len(z.versions) > 1 {
			sum := print(c)
			for _, v := range z.versions {
				if v.sum == sum && v.name != id {
					renamed[id] = v.name
				}
			}
		}
	}
	var b strings.Builder
	for _, part := range cal.Parts {
		if part.Child == nil || part.Child.Name == ical.CompTimezone {
			continue
		}
		withoutOwn(part.Child)
		if len(renamed) > 0 {
			renameZones(part.Child, renamed)
		}
		b.WriteString(part.Child.String())
	}
	_, err = io.WriteString(w, b.String())
	return err
}

// End writes what comes after the events.
func (f *File) End(w io.Writer) error {
	_, err := io.WriteString(w, "END:"+ical.CompCalendar+"\r\n")
	return err
}

func renameZones(c *contentline.Component, names map[string]string) {
	for i, part := range c.Parts {
		if part.Child != nil {
			renameZones(part.Child, names)
		} else if part.Prop != nil {
			if name := names[part.Prop.Params.Get(ical.ParamTimezoneID)]; name != "" {
				c.Parts[i] = contentline.NewPart(withParams(part.Prop, func(params ical.Params) { params.Set(ical.ParamTimezoneID, name) }))
			}
		}
	}
}
