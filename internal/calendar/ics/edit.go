package ics

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Change is what the user wants to be different. Nil fields stay as they are.
type Change struct {
	Title       *string         `json:"title"`
	Location    *string         `json:"location"`
	Description *string         `json:"description"`
	Times       *Times          `json:"times"`
	Repeat      *Repeat         `json:"repeat"`
	Reminder    *ReminderChange `json:"reminder"`
	// Attendees are all participants but the organizer. They belong to the whole
	// series.
	Attendees *[]Participant `json:"attendees"`
	// Organizer is who invites them, if nobody was invited yet.
	Organizer *Participant `json:"-"`
}

// Private reports whether a change is of no interest to participants.
func (c Change) Private() bool {
	return c.Title == nil && c.Location == nil && c.Description == nil && c.Times == nil && c.Repeat == nil && c.Attendees == nil
}

// ReminderChange sets the only reminder, or removes it.
type ReminderChange struct {
	SecondsBefore *int64 `json:"secondsBefore"` // null for no reminder
}

var (
	// ErrNotEditable means that Scrinium cannot change the event safely.
	ErrNotEditable = errors.New("not an event that can be changed")
	// ErrNoOccurrence means that the series does not have this occurrence.
	ErrNoOccurrence = errors.New("no such occurrence")
)

const (
	maxTitle       = 1000
	maxDescription = 100_000
	maxSize        = 10 << 20 // with everything that others have put into it
	maxRepeat      = 999
	minYear        = 1900
	maxYear        = 2200
)

// productID says which program has written a calendar.
const productID = "-//Scrinium//Scrinium//EN"

func newCalendar(product string) *contentline.Component {
	cal := &contentline.Component{Name: ical.CompCalendar}
	cal.Add(contentline.NewProp(ical.PropVersion, "2.0"))
	cal.Add(contentline.NewProp(ical.PropProductID, product))
	return cal
}

// Create writes a new event.
func Create(uid string, c Change, now time.Time) (string, error) {
	if c.Times == nil {
		return "", invalid.New(phrase.EventTimes.Say())
	}
	event := &contentline.Component{Name: ical.CompEvent}
	event.Add(contentline.NewProp(ical.PropUID, uid))
	event.Add(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
	event.Add(contentline.NewProp(ical.PropCreated, stamp(now)))
	cal := newCalendar(productID)
	cal.Parts = append(cal.Parts, contentline.Part{Child: event})
	e := &editor{cal: cal, obj: &Object{UID: uid}, now: now}
	if err := e.change(event, nil, c); err != nil {
		return "", err
	}
	if c.Attendees != nil && len(*c.Attendees) > 0 {
		if err := setPeople(event, *c.Attendees, c.Organizer, false); err != nil {
			return "", err
		}
		if len(*c.Attendees) > MaxAttendees {
			return "", invalid.New(phrase.TooManyParticipants.Say(fmt.Sprint(MaxAttendees)))
		}
	}
	event.Set(contentline.NewProp(ical.PropLastModified, stamp(now)))
	event.Set(contentline.NewProp(ical.PropSequence, "0"))
	return e.result()
}

// Edit changes an event. With only, it changes the occurrence with this key,
// otherwise the whole series. dropMisfits removes changed occurrences that do
// not fit any more, instead of returning a MisfitError.
func Edit(data, key string, only bool, c Change, dropMisfits bool, now time.Time, own Own) (string, error) {
	e, err := newEditor(data, now)
	if err != nil {
		return "", err
	}
	if only {
		target, event, err := e.occurrence(key)
		if err != nil {
			return "", err
		}
		if c.Repeat != nil {
			return "", invalid.New(phrase.EventOnlyOne.Say())
		}
		if c.Attendees != nil {
			return "", invalid.New(phrase.EventInviteAll.Say())
		}
		if err := e.change(target, event, c); err != nil {
			return "", err
		}
		return e.finish(data, own)
	}
	target, event := e.series, e.event
	if target == nil {
		return "", ErrNotEditable
	}
	if err := e.change(target, event, c); err != nil {
		return "", err
	}
	if c.Times != nil || c.Repeat != nil {
		if err := e.dropMisfits(dropMisfits); err != nil {
			return "", err
		}
	}
	if c.Attendees != nil {
		if err := e.setPeople(*c.Attendees, c.Organizer); err != nil {
			return "", err
		}
	}
	return e.finish(data, own)
}

// finish writes the result, with new versions for what differs from before.
func (e *editor) finish(before string, own Own) (string, error) {
	text, err := e.result()
	if err != nil {
		return "", err
	}
	return restamp(before, text, e.now, own, false)
}

// Remove deletes one occurrence. The result is empty if none is left.
func Remove(data, key string, now time.Time, own Own) (string, error) {
	e, err := newEditor(data, now)
	if err != nil {
		return "", err
	}
	event, start, err := e.find(key)
	if err != nil {
		return "", err
	}
	if event.replaces != nil {
		gone := e.components[event]
		e.cal.Keep(func(p contentline.Part) bool { return p.Child == nil || p.Child != gone })
	}
	if e.series == nil {
		if len(e.obj.changed) <= 1 {
			return "", nil
		}
		return e.finish(data, own)
	}
	if !e.event.repeats() {
		return "", nil
	}
	e.series.Add(e.sameKind(ical.PropExceptionDates, start))
	text, err := e.finish(data, own)
	if err != nil {
		return "", err
	}
	if left, err := Parse(text); err == nil && left.isEmpty() {
		return "", nil
	}
	return text, nil
}

// isEmpty reports whether no occurrence is left. It gives up looking after
// some time and says no then.
func (o *Object) isEmpty() bool {
	if len(o.changed) > 0 {
		return false
	}
	empty := true
	b := &Budget{Steps: 10_000}
	for _, e := range o.events {
		e.starts(time.Time{}, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), b, func(m moment) bool {
			empty = e.exceptions.has(m)
			return empty
		})
	}
	return empty && !b.Exceeded
}

// editor changes the text of one object. obj is what the text said before.
type editor struct {
	cal        *contentline.Component
	obj        *Object
	components map[*Event]*contentline.Component
	series     *contentline.Component // nil if there are only single occurrences
	event      *Event                 // what series said
	now        time.Time
}

func newEditor(data string, now time.Time) (*editor, error) {
	obj, err := Parse(data)
	if err != nil {
		return nil, ErrNotEditable
	}
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil {
		return nil, ErrNotEditable
	}
	e := &editor{cal: cal, obj: obj, components: map[*Event]*contentline.Component{}, now: now}
	list := cal.Children(ical.CompEvent)
	if len(obj.events) > 1 || len(obj.events)+len(obj.changed) != len(list) || len(list) == 0 {
		return nil, ErrNotEditable
	}
	changed := obj.changed
	for _, c := range list { // both lists have the order of the text
		if c.Get(ical.PropRecurrenceID) == nil {
			if e.series != nil || len(obj.events) == 0 {
				return nil, ErrNotEditable
			}
			e.series, e.event = c, obj.events[0]
			e.components[e.event] = c
			continue
		}
		if len(changed) == 0 {
			return nil, ErrNotEditable
		}
		e.components[changed[0]] = c
		changed = changed[1:]
	}
	for _, x := range obj.changed {
		if x.uid != obj.UID {
			return nil, ErrNotEditable
		}
	}
	return e, nil
}

// find returns an occurrence with its original start.
func (e *editor) find(key string) (*Event, moment, error) {
	o, ok := e.obj.Find(key, time.UTC)
	if !ok || key == "" {
		return nil, moment{}, ErrNoOccurrence
	}
	if o.Event.replaces == nil {
		return o.Event, o.start, nil
	}
	if e.event == nil {
		return o.Event, *o.Event.replaces, nil
	}
	return o.Event, e.event.inSeries(*o.Event.replaces), nil
}

// occurrence returns the component of one occurrence, and makes one if it did
// not differ from the series until now.
func (e *editor) occurrence(key string) (*contentline.Component, *Event, error) {
	event, start, err := e.find(key)
	if err != nil {
		return nil, nil, err
	}
	if event.replaces != nil {
		return e.components[event], event, nil
	}
	if !event.repeats() {
		return nil, nil, ErrNoOccurrence
	}
	if e.series.Get(ical.PropUID) == nil {
		return nil, nil, ErrNotEditable // nothing would connect it with the series
	}
	c := e.series.Clone()
	c.Remove(ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, "EXRULE", ical.PropRecurrenceID)
	id := e.sameKind(ical.PropRecurrenceID, start)
	for i, p := range c.Parts {
		if p.Prop != nil && p.Prop.Name == ical.PropUID {
			c.Insert(i+1, contentline.NewPart(id))
			break
		}
	}
	one := *event
	one.start, one.replaces, one.rule, one.extra = start, &start, nil, nil
	if end := c.Get(ical.PropDateTimeEnd); end != nil {
		e.writeEnd(c, &one, one.endMoment())
	}
	c.Set(e.sameKind(ical.PropDateTimeStart, start))

	at := 0
	for i, p := range e.cal.Parts {
		if p.Child != nil && p.Child.Name == ical.CompEvent {
			at = i + 1
		}
	}
	e.cal.Insert(at, contentline.Part{Child: c})
	keepKnowledge(c, event, &one)
	return c, &one, nil
}

// change applies c to one component. event is what it said before, or nil.
func (e *editor) change(target *contentline.Component, event *Event, c Change) error {
	for _, field := range []struct {
		name  string
		value *string
		max   int
		stale []string // says the same in another way, for some programs
	}{
		{ical.PropSummary, c.Title, maxTitle, nil},
		{ical.PropLocation, c.Location, maxTitle, []string{"X-APPLE-STRUCTURED-LOCATION"}},
		{ical.PropDescription, c.Description, maxDescription, []string{"X-ALT-DESC"}},
	} {
		if field.value == nil {
			continue
		}
		if len(*field.value) > field.max {
			return invalid.New(phrase.TooLong.Say())
		}
		text := strings.TrimSpace(*field.value)
		if field.name != ical.PropDescription {
			text = contentline.Line(text)
		}
		target.Remove(field.stale...)
		if text == "" {
			target.Remove(field.name)
			continue
		}
		target.Set(contentline.TextProp(field.name, text))
	}
	if c.Times != nil || (c.Repeat != nil && event != nil) {
		if err := e.changeTimes(target, event, c.Times, c.Repeat); err != nil {
			return err
		}
	}
	if c.Reminder != nil {
		if err := changeReminder(target, c.Reminder); err != nil {
			return err
		}
	}
	return nil
}

func stamp(t time.Time) string { return t.UTC().Format(wallFormat) + "Z" }

func (e *editor) zones() *zones {
	cal, err := ical.NewDecoder(strings.NewReader(e.cal.String())).Decode()
	if err != nil {
		return &zones{map[string]*ical.Component{}, map[string]zone{}}
	}
	return newZones(cal)
}

// changeReminder leaves events with several reminders alone.
func changeReminder(c *contentline.Component, r *ReminderChange) error {
	alarms := c.Children(ical.CompAlarm)
	if len(alarms) > 1 {
		return ErrNotEditable
	}
	if r.SecondsBefore == nil {
		c.Keep(func(p contentline.Part) bool { return p.Child == nil || p.Child.Name != ical.CompAlarm })
		return nil
	}
	before := time.Duration(*r.SecondsBefore) * time.Second
	if *r.SecondsBefore < -366*86400 || *r.SecondsBefore > 366*86400 {
		return invalid.New(phrase.EventReminder.Say())
	}
	trigger := contentline.NewProp(ical.PropTrigger, formatDuration(-before))
	if len(alarms) == 1 {
		alarms[0].Set(trigger)
		return nil
	}
	alarm := &contentline.Component{Name: ical.CompAlarm}
	alarm.Add(contentline.NewProp(ical.PropAction, "DISPLAY"))
	title := c.Value(ical.PropSummary)
	if title == "" {
		title = "⏰" // must not be empty, and nobody knows the language of those who read it
	}
	alarm.Add(contentline.NewProp(ical.PropDescription, title))
	alarm.Add(trigger)
	c.Parts = append(c.Parts, contentline.Part{Child: alarm})
	return nil
}

// formatDuration writes hours as such: a day may have 23 or 25 of them.
func formatDuration(d time.Duration) string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	days, rest := d/day, d%day
	out := sign + "P"
	if days > 0 {
		out += fmt.Sprintf("%dD", days)
	}
	if rest == 0 && days > 0 {
		return out
	}
	out += "T"
	hours, minutes, seconds := rest/time.Hour, rest%time.Hour/time.Minute, rest%time.Minute/time.Second
	if hours > 0 {
		out += fmt.Sprintf("%dH", hours)
	}
	if minutes > 0 || rest == 0 {
		out += fmt.Sprintf("%dM", minutes)
	}
	if seconds > 0 {
		out += fmt.Sprintf("%dS", seconds)
	}
	return out
}

// result returns the text, after adding time zones that are missing and
// checking that it can be read again.
func (e *editor) result() (string, error) {
	if err := e.addZones(); err != nil {
		return "", err
	}
	text := e.cal.String()
	if len(text) > maxSize {
		return "", invalid.New(phrase.TooLong.Say())
	}
	obj, err := Parse(text)
	if err != nil || obj.UID != e.obj.UID || !obj.HasEvents() || len(obj.events)+len(obj.changed) != len(e.cal.Children(ical.CompEvent)) {
		return "", ErrNotEditable
	}
	return text, nil
}

func eventsAndTasks(cal *contentline.Component) []*contentline.Component {
	return append(cal.Children(ical.CompEvent), cal.Children(ical.CompToDo)...)
}

func (e *editor) addZones() error {
	defined := map[string]bool{}
	for _, c := range e.cal.Children(ical.CompTimezone) {
		defined[c.Value(ical.PropTimezoneID)] = true
	}
	times := []*ical.Prop{}
	for _, c := range eventsAndTasks(e.cal) {
		times = append(times, c.Get(ical.PropDateTimeStart), c.Get(ical.PropDue))
	}
	for _, p := range times {
		if p == nil {
			continue
		}
		id := p.Params.Get(ical.ParamTimezoneID)
		loc := location(id) // not for the names of others
		if loc == nil || defined[id] {
			continue
		}
		start, err := parseMoment(p.Value, p, e.zones())
		if err != nil {
			return ErrNotEditable
		}
		zone, err := writeZone(loc, start.at(time.UTC), e.now)
		if err != nil {
			return err
		}
		defined[id] = true
		for i, old := range e.cal.Parts {
			if old.Child != nil {
				e.cal.Insert(i, contentline.Part{Child: zone})
				break
			}
		}
	}
	return nil
}

// Stamp tells versions of an object apart, however a server has rewritten
// them. Edit and Remove change it.
func Stamp(data string) string {
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil {
		return ""
	}
	var out []string
	for _, c := range eventsAndTasks(cal) {
		out = append(out, strings.Join([]string{c.Value(ical.PropRecurrenceID), c.Value(ical.PropSequence), c.Value(ical.PropLastModified), c.Value(ical.PropDateTimeStamp)}, " "))
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}
