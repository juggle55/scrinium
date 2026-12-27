package ics

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// A task is a VTODO (RFC 5545, section 3.6.2). What it has in common with an event is read as
// one: the rule, the exceptions and the reminders.
//
// Programs treat repeating tasks differently. Tasks.org and Nextcloud move the only date on to the
// next one when it is done. jtx Board and Thunderbird keep the series, and store what was done as
// occurrences of their own. Both are read here. Scrinium writes the first way, because what is
// stored then is an ordinary task for everyone.

// Tasks is one object with a task: usually one VTODO, or a series with its changed occurrences.
type Tasks struct {
	UID     string
	series  *todo // nil if there are only occurrences
	changed []*todo
}

// todo is one VTODO.
type todo struct {
	*Event        // its start is DTSTART, or else DUE
	due    moment // only with hasDue
	hasDue bool
	// starts is whether there is a DTSTART.
	starts bool
}

// Priority is what programs show. The numbers of iCalendar go from 1 to 9.
type Priority string

const (
	NoPriority Priority = ""
	High       Priority = "high"
	Medium     Priority = "medium"
	Low        Priority = "low"
)

// ParseTask reads the task in an object, or returns nil if there is none. Errors never contain
// contents.
func ParseTask(data string) (t *Tasks, err error) {
	defer func() {
		if catchPanics && recover() != nil {
			t, err = nil, errNoCalendar
		}
	}()
	if !strings.Contains(data, "VTODO") && !strings.Contains(strings.ToUpper(data), "VTODO") {
		return nil, nil
	}
	cal, err := ical.NewDecoder(strings.NewReader(data)).Decode()
	if err != nil {
		return nil, errNoCalendar // err may quote it
	}
	return parseTask(cal, newZones(cal))
}

func parseTask(cal *ical.Calendar, zones *zones) (*Tasks, error) {
	var out *Tasks
	for _, c := range cal.Children {
		if c.Name != ical.CompToDo {
			continue
		}
		x, err := parseTodo(c, zones)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = &Tasks{UID: x.uid}
		}
		switch {
		case x.uid != out.UID: // against the rules (RFC 4791, section 4.1)
		case x.replaces != nil:
			out.changed = append(out.changed, x)
		case out.series == nil:
			out.series = x
		}
	}
	return out, nil
}

func parseTodo(c *ical.Component, zones *zones) (*todo, error) {
	x := &todo{}
	start, due := c.Props.Get(ical.PropDateTimeStart), c.Props.Get(ical.PropDue)
	// As an event, it needs a start. Without any date, it gets one that nobody sees.
	props := ical.Props{}
	for name, values := range c.Props {
		props[name] = values
	}
	x.starts = start != nil
	like := *ical.NewProp(ical.PropDateTimeStart)
	switch {
	case start != nil:
		like = *start
	case due != nil:
		like.Value, like.Params = due.Value, due.Params
	default:
		like.Value = "20000101"
		delete(props, ical.PropRecurrenceRule)
		delete(props, ical.PropRecurrenceDates)
	}
	props[ical.PropDateTimeStart] = []ical.Prop{like}
	var err error
	if x.Event, err = parseEvent(&ical.Component{Name: ical.CompEvent, Props: props, Children: c.Children}, zones); err != nil {
		return nil, err
	}
	switch {
	case due != nil:
		if x.due, err = parseMoment(due.Value, due, zones); err != nil {
			return nil, err
		}
		x.hasDue = true
	case start != nil && c.Props.Get(ical.PropDuration) != nil:
		x.due, x.hasDue = x.endMoment(), true
	}
	return x, nil
}

// at returns the task on another date of its series.
func (x *todo) at(start moment) *todo {
	event, out := *x.Event, *x
	by := start.wall.Sub(event.start.wall)
	event.start = start
	out.Event = &event
	out.due.wall = x.due.wall.Add(by)
	return &out
}

func (x *todo) number(name string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(x.text(name)))
	return n
}

// done is also true for one that was cancelled: nobody has to do it any more.
func (x *todo) done() bool {
	switch strings.ToUpper(strings.TrimSpace(x.text(ical.PropStatus))) {
	case "COMPLETED", "CANCELLED":
		return true
	case "NEEDS-ACTION", "IN-PROCESS":
		return false
	}
	return x.text(ical.PropCompleted) != "" || x.number(ical.PropPercentComplete) >= 100
}

func (x *todo) doneAt() time.Time {
	for _, name := range []string{ical.PropCompleted, ical.PropLastModified} {
		if t, err := time.Parse(wallFormat+"Z", strings.TrimSpace(x.text(name))); err == nil {
			return t
		}
	}
	return time.Time{}
}

// open returns the first date of the series that has to be done, not before one that fits, or nil
// if there is none. It can be an occurrence that was changed on its own.
func (t *Tasks) open(fits func(*todo) bool) (next *todo) {
	s := t.series
	defer func() {
		if catchPanics && recover() != nil {
			next = s // at least it shows
		}
	}()
	if s == nil {
		for _, x := range t.changed {
			if !x.done() && fits(x) && (next == nil || x.start.wall.Before(next.start.wall)) {
				next = x
			}
		}
		return next
	}
	if s.done() {
		return nil
	}
	if !s.repeats() {
		if fits(s) {
			return s
		}
		return nil
	}
	added := map[int64]bool{}
	for _, m := range s.extra {
		added[m.wall.Unix()] = true
	}
	s.Event.starts(s.start.wall, time.Date(maxYear, 1, 1, 0, 0, 0, 0, time.UTC), NewBudget(), func(m moment) bool {
		if next != nil && !m.wall.Before(next.start.wall) {
			return added[m.wall.Unix()] // those come before the rule, and can be later than its dates
		}
		if m.wall.Before(s.start.wall) || s.exceptions.has(m) {
			return true
		}
		x := s.at(m)
		for _, changed := range t.changed {
			one := matcher{}
			one.add(*changed.replaces, s.start, changed.Event)
			if one.has(m) {
				x = changed
			}
		}
		if !x.done() && fits(x) {
			next = x
		}
		return true
	})
	return next
}

// Task is what there is to do, for someone somewhere.
type Task struct {
	UID    string
	Parent string // the UID of the task that it belongs to, or empty
	Title  string
	Notes  string
	// Key names the date of a series.
	Key string
	// Due is when it has to be done, or zero. For a whole day it is midnight at its beginning.
	Due    time.Time
	AllDay bool
	// Day is the due date like 2026-01-31, on the clock of the task.
	Day      string
	Priority Priority
	Repeats  bool
	// Done is only true for a series once all of it is.
	Done   bool
	DoneAt time.Time // zero if nobody knows

	now *todo
}

// Now returns the task as it is: the next date that is not done, or the last thing known.
func (t *Tasks) Now(loc *time.Location) Task {
	x := t.open(func(*todo) bool { return true })
	out := Task{UID: t.UID}
	if x == nil {
		out.Done = true
		if x = t.series; x == nil {
			x = t.changed[len(t.changed)-1]
		}
		out.DoneAt = x.doneAt()
		for _, c := range t.changed {
			if at := c.doneAt(); !x.done() && at.After(out.DoneAt) {
				out.DoneAt = at
			}
		}
	}
	out.now = x
	out.Title, out.Notes, out.Parent = x.Summary(), contentline.Clean(x.text(ical.PropDescription)), x.parent()
	out.Repeats = !out.Done && (t.series == nil || t.series.repeats())
	out.Priority = x.priority()
	if x.hasDue {
		out.Due, out.AllDay = x.due.at(loc), x.due.date
		out.Key, out.Day = x.due.key(), x.due.wall.Format(time.DateOnly)
	}
	return out
}

func (x *todo) priority() Priority {
	switch n := x.number(ical.PropPriority); {
	case n < 1 || n > 9:
		return NoPriority
	case n < 5:
		return High
	case n == 5:
		return Medium
	}
	return Low
}

// parent returns the UID of the first task that it belongs to.
func (x *todo) parent() string {
	for _, p := range x.props.Values(ical.PropRelatedTo) {
		if isParent(p.Params) {
			return strings.TrimSpace(contentline.Unescape(p.Value))
		}
	}
	return ""
}

func isParent(params ical.Params) bool {
	kind := params.Get(ical.ParamRelationshipType)
	return kind == "" || strings.EqualFold(kind, "PARENT")
}

// TaskDue is when a task has to be done, in its own time zone.
type TaskDue struct {
	// At looks like 2026-01-31T10:00, or like 2026-01-31 for a day. It is empty without a date.
	At     string `json:"at"`
	AllDay bool   `json:"allDay"`
	// TimeZone is like that of Times.
	TimeZone string `json:"timeZone"`
}

// TaskDetails is what lists do not show.
type TaskDetails struct {
	Notes string `json:"notes"`
	// URL is empty unless it is a web address.
	URL string `json:"url"`
	// When is the due date as the task states it.
	When TaskDue `json:"when"`
	// Recurrence is the RRULE of the series, or empty.
	Recurrence string `json:"recurrence"`
	// Reminders count from the due date.
	Reminders []Reminder `json:"reminders"`
}

// Details returns the rest of a task.
func (t *Tasks) Details(now Task) TaskDetails {
	x := now.now
	d := TaskDetails{Notes: now.Notes, Reminders: []Reminder{}}
	if u, err := url.Parse(x.text(ical.PropURL)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		d.URL = u.String()
	}
	if x.hasDue {
		d.When = x.when()
	}
	if t.series != nil && t.series.rule != nil {
		d.Recurrence = contentline.Line(t.series.text(ical.PropRecurrenceRule))
	}
	for _, a := range x.alarms {
		p := a.Props.Get(ical.PropTrigger)
		if p == nil {
			continue
		}
		r, ok := x.Event.reminder(p)
		if r.At == "" && ok {
			d, _ := parseDuration(strings.TrimSpace(p.Value))
			r.SecondsBefore = -int64(d / time.Second)
			if x.starts && x.hasDue && !strings.EqualFold(p.Params.Get(ical.ParamRelated), "END") {
				r.SecondsBefore += int64(x.due.wall.Sub(x.start.wall) / time.Second)
			}
		}
		if ok {
			d.Reminders = append(d.Reminders, r)
		}
	}
	return d
}

func (x *todo) when() TaskDue {
	if x.due.date {
		return TaskDue{At: x.due.wall.Format(time.DateOnly), AllDay: true}
	}
	out := TaskDue{At: x.due.wall.Format(formTime)}
	if x.due.zone != nil {
		if out.TimeZone = x.due.zone.name(); out.TimeZone == "" {
			out.TimeZone = OwnZone
		}
	}
	return out
}

// Text is what a search looks at.
func (t *Tasks) Text() string {
	now := t.Now(time.UTC)
	return now.Title + "\n" + now.Notes
}

// TaskReminder is due at a time.
type TaskReminder struct {
	At time.Time
	// Name is the same as long as the date and the reminder are, wherever the user is.
	Name string
}

// Reminders returns what is due after from and not after to, for someone in loc. Only the date
// that has to be done now reminds: the next one is not known before.
func (t *Tasks) Reminders(from, to time.Time, loc *time.Location) (out []TaskReminder) {
	x := t.open(func(*todo) bool { return true })
	if x == nil {
		return nil
	}
	o := Occurrence{Start: x.start.at(loc), End: x.start.at(loc)}
	if x.hasDue {
		if o.End = x.due.at(loc); !x.starts {
			o.Start = o.End
		}
	}
	for _, a := range x.shownAlarms() {
		if a.at.IsZero() && !x.hasDue && !x.starts {
			continue // before what?
		}
		at := a.due(o, loc)
		if !at.After(from) || at.After(to) || !a.seen.IsZero() && !a.seen.Before(at) {
			continue
		}
		key := ""
		if x.hasDue || x.starts {
			key = x.start.key()
		}
		out = append(out, TaskReminder{at, "task " + key + " " + a.text})
	}
	return out
}
