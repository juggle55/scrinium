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

// Times say when an event takes place, in its own time zone.
type Times struct {
	AllDay bool `json:"allDay"`
	// Start and end look like 2026-01-31T10:00, or like 2026-01-31 for whole
	// days. The end is not included.
	Start string `json:"start"`
	End   string `json:"end"`
	// TimeZone is an IANA name, empty for times that count wherever one is, or
	// OwnZone.
	TimeZone string `json:"timeZone"`
}

// OwnZone stands for a time zone that has no name and that only the event
// itself describes.
const OwnZone = "own"

// Repeat is a repetition that the form can show.
type Repeat struct {
	Unit     Unit `json:"unit"`
	Interval int  `json:"interval"` // 2 means every second one
	// Weekdays are for weeks, from Monday (0) to Sunday (6).
	Weekdays []int `json:"weekdays"`
	// Monthly says what stays the same from month to month.
	Monthly Monthly `json:"monthly"`
	Count   int     `json:"count"` // 0 if it does not end after a number of times
	Until   string  `json:"until"` // the last day like 2026-01-31, or empty
}

// Unit is how often an event repeats.
type Unit string

const (
	Never      Unit = ""
	EveryDay   Unit = "day"
	EveryWeek  Unit = "week"
	EveryMonth Unit = "month"
	EveryYear  Unit = "year"
)

// Monthly is the way an event repeats every month.
type Monthly string

const (
	SameDate    Monthly = "date"        // on the 27th
	SameWeekday Monthly = "weekday"     // on the fourth Friday
	LastWeekday Monthly = "lastWeekday" // on the last Friday
)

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

// MisfitError means that occurrences which were changed on their own do not
// belong to the changed series any more.
type MisfitError struct{ Count int }

func (e *MisfitError) Error() string {
	return fmt.Sprintf("%d changed occurrences do not fit any more", e.Count)
}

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

func (m moment) same(n moment) bool {
	return m.wall.Equal(n.wall) && m.date == n.date && m.zone == n.zone
}

// inSeries returns m, the start of an occurrence, on the clock of the series.
// Programs do not always write both in the same way.
func (e *Event) inSeries(m moment) moment {
	switch {
	case m.date && !e.start.date:
		m.wall = m.wall.Add(clock(e.start.wall))
	case !m.date && e.start.date:
		m.wall = m.wall.Truncate(day)
	case m.zone != nil && e.start.zone != nil:
		m.wall = e.start.zone.toWall(m.zone.toUTC(m.wall))
	}
	return moment{m.wall, e.start.date, e.start.zone}
}

// sameKind writes a start the way the series writes its own.
func (e *editor) sameKind(name string, m moment) *ical.Prop {
	return likeProp(name, e.series.Get(ical.PropDateTimeStart), m)
}

func likeProp(name string, like *ical.Prop, m moment) *ical.Prop {
	p := contentline.NewProp(name, "")
	switch {
	case m.date:
		p.Params.Set(ical.ParamValue, string(ical.ValueDate))
		p.Value = m.wall.Format(dateFormat)
		return p
	case strings.HasSuffix(strings.TrimSpace(like.Value), "Z"):
		p.Value = m.wall.Format(wallFormat) + "Z"
		return p
	}
	if id := like.Params.Get(ical.ParamTimezoneID); id != "" {
		p.Params.Set(ical.ParamTimezoneID, id)
	}
	p.Value = m.wall.Format(wallFormat)
	return p
}

// endMoment returns the end on the clock of the start.
func (e *Event) endMoment() moment {
	m := e.start
	m.wall = m.wall.AddDate(0, 0, e.days)
	if m.zone == nil {
		m.wall = m.wall.Add(e.length)
	} else {
		m.wall = m.zone.toWall(m.zone.toUTC(m.wall).Add(e.length))
	}
	return m
}

// Times returns when the occurrence that starts at m takes place.
func (e *Event) times(m moment) Times {
	at := *e
	at.start = m
	end := at.endMoment()
	if m.date {
		return Times{AllDay: true, Start: m.wall.Format(time.DateOnly), End: end.wall.Format(time.DateOnly)}
	}
	t := Times{Start: m.wall.Format(formTime), End: end.wall.Format(formTime)}
	if m.zone != nil {
		if t.TimeZone = m.zone.name(); t.TimeZone == "" {
			t.TimeZone = OwnZone
		}
	}
	return t
}

const formTime = "2006-01-02T15:04"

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

// changeTimes writes new times and a new rule. Without times, those of event
// stay.
func (e *editor) changeTimes(c *contentline.Component, event *Event, times *Times, repeat *Repeat) error {
	if times == nil {
		t := event.times(event.start)
		times = &t
	}
	start, end, err := e.read(*times, event)
	if err != nil {
		return err
	}
	if repeat != nil {
		if err := repeat.check(start); err != nil {
			return err
		}
		if repeat.Unit != Never {
			// The first occurrence has to follow the rule itself.
			r := parseRule(repeat.String(start), start)
			first, ok := r.iterator()()
			if r.ignored || !ok {
				return invalid.New(phrase.EventNeverHappens.Say())
			}
			end.wall = end.wall.Add(first.Sub(start.wall))
			start.wall = first
		}
	}

	like := e.like(c, event, start)
	if event == nil || !start.same(event.start) {
		c.Set(likeProp(ical.PropDateTimeStart, like, start))
	}
	if event != nil {
		if err := e.moveDates(c, event, start, like, repeat != nil); err != nil {
			return err
		}
	}
	if repeat != nil {
		if repeat.Unit == Never {
			c.Remove(ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, "EXRULE")
		} else {
			rule := repeat.String(start)
			if old := c.Value(ical.PropRecurrenceRule); old != "" {
				for part := range strings.SplitSeq(strings.ToUpper(old), ";") {
					if strings.HasPrefix(part, "WKST=") {
						rule += ";" + part
					}
				}
			}
			c.Set(contentline.NewProp(ical.PropRecurrenceRule, rule))
		}
	}

	if event == nil || !start.same(event.start) || !end.same(event.endMoment()) {
		at := Event{start: start}
		if event != nil {
			at.props = event.props
			at.days, at.length = event.days, event.length
		}
		if event != nil && c.Get(ical.PropDuration) != nil && at.endMoment().same(end) {
			return nil // still as long as before
		}
		e.writeEnd(c, &at, end)
	}
	return nil
}

// writeEnd writes the end on the clock of the start, instead of a duration.
func (e *editor) writeEnd(c *contentline.Component, at *Event, end moment) {
	like := c.Get(ical.PropDateTimeStart)
	c.Remove(ical.PropDuration)
	if end.same(at.start) && !end.date {
		c.Remove(ical.PropDateTimeEnd) // it has no length
		return
	}
	p := likeProp(ical.PropDateTimeEnd, like, end)
	if c.Get(ical.PropDateTimeEnd) != nil {
		c.Set(p)
		return
	}
	for i, old := range c.Parts {
		if old.Prop != nil && old.Prop.Name == ical.PropDateTimeStart {
			c.Insert(i+1, contentline.NewPart(p))
			return
		}
	}
}

// read turns what the form says into moments.
func (e *editor) read(t Times, event *Event) (start, end moment, err error) {
	format := formTime
	if t.AllDay {
		format = time.DateOnly
	}
	from, err1 := time.Parse(format, t.Start)
	to, err2 := time.Parse(format, t.End)
	if err1 != nil || err2 != nil || from.Year() < minYear || to.Year() > maxYear {
		return start, end, invalid.New(phrase.EventTimes.Say())
	}
	start = moment{wall: from, date: t.AllDay}
	if event != nil && !t.AllDay && from.Equal(event.start.wall.Truncate(time.Minute)) {
		start.wall = event.start.wall // the form does not show seconds
	}
	switch {
	case t.AllDay || t.TimeZone == "":
	case event != nil && event.start.zone != nil && t.TimeZone == event.times(event.start).TimeZone:
		start.zone = event.start.zone
	default:
		loc := location(t.TimeZone)
		if loc == nil {
			return start, end, invalid.New(phrase.EventZone.Say())
		}
		start.zone = ianaZone{loc}
	}
	end = start
	end.wall = to
	if event != nil && start.same(event.start) {
		if old := event.endMoment(); !t.AllDay && to.Equal(old.wall.Truncate(time.Minute)) {
			end.wall = old.wall
		}
	}
	if end.wall.Before(start.wall) || (t.AllDay && end.wall.Equal(start.wall)) {
		return start, end, invalid.New(phrase.EventEndsEarly.Say())
	}
	return start, end, nil
}

// like returns a property that shows how to write times in the zone of start.
// It keeps the way of the event as long as the zone stays the same, and adds the
// description of a new one.
func (e *editor) like(c *contentline.Component, event *Event, start moment) *ical.Prop {
	if event != nil && start.zone == event.start.zone && !event.start.date {
		return c.Get(ical.PropDateTimeStart)
	}
	p := contentline.NewProp(ical.PropDateTimeStart, "")
	if start.zone == nil {
		return p
	}
	name := start.zone.name()
	if name == "UTC" {
		p.Value = "Z"
		return p
	}
	p.Params.Set(ical.ParamTimezoneID, name)
	return p
}

// moveDates moves the end of the rule, the exceptions and the extra dates of
// a series together with its start. Otherwise, deleted occurrences would come
// back.
func (e *editor) moveDates(c *contentline.Component, event *Event, start moment, like *ical.Prop, newRule bool) error {
	if start.same(event.start) || !event.repeats() {
		return nil
	}
	by := start.wall.Sub(event.start.wall)
	if r := event.rule; r != nil && !newRule {
		rule := c.Value(ical.PropRecurrenceRule)
		has := func(s string) bool { return strings.Contains(strings.ToUpper(rule), s) }
		if r.ignored || has("BYHOUR") || has("BYMINUTE") || has("BYSECOND") || (has("BY") && !sameDay(start.wall, event.start.wall)) {
			return invalid.New(phrase.EventNotMovable.Say())
		}
		if r.hasUntil {
			until := moment{r.opt.Until.Add(by), start.date, start.zone}.key()
			parts := strings.Split(rule, ";")
			for i, p := range parts {
				if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(p)), "UNTIL=") {
					parts[i] = "UNTIL=" + until
				}
			}
			c.Set(contentline.NewProp(ical.PropRecurrenceRule, strings.Join(parts, ";")))
		}
	}

	zones := e.zones()
	for i, old := range c.Parts {
		if old.Prop == nil || (old.Prop.Name != ical.PropExceptionDates && old.Prop.Name != ical.PropRecurrenceDates) {
			continue
		}
		var values []string
		var p *ical.Prop
		for v := range strings.SplitSeq(old.Prop.Value, ",") {
			m, err := parseMoment(v, old.Prop, zones)
			if err != nil {
				return ErrNotEditable // a period, for example
			}
			p = likeProp(old.Prop.Name, like, moment{event.inSeries(m).wall.Add(by), start.date, start.zone})
			values = append(values, p.Value)
		}
		p.Value = strings.Join(values, ",")
		c.Parts[i] = contentline.NewPart(p)
	}
	return nil
}

func (e *editor) zones() *zones {
	cal, err := ical.NewDecoder(strings.NewReader(e.cal.String())).Decode()
	if err != nil {
		return &zones{map[string]*ical.Component{}, map[string]zone{}}
	}
	return newZones(cal)
}

func sameDay(a, b time.Time) bool { return a.Truncate(day).Equal(b.Truncate(day)) }

func (r *Repeat) check(start moment) error {
	wrong := invalid.New(phrase.EventRepeat.Say())
	switch r.Unit {
	case Never:
		return nil
	case EveryDay, EveryWeek, EveryMonth, EveryYear:
	default:
		return wrong
	}
	if r.Interval < 1 || r.Interval > maxRepeat || r.Count < 0 || r.Count > maxRepeat || (r.Count > 0 && r.Until != "") {
		return wrong
	}
	if r.Until != "" {
		until, err := time.Parse(time.DateOnly, r.Until)
		if err != nil || until.Year() > maxYear {
			return wrong
		}
		if until.Before(start.wall.Truncate(day)) {
			return invalid.New(phrase.EventUntilEarly.Say())
		}
	}
	if r.Unit == EveryWeek && slices.ContainsFunc(r.Weekdays, func(d int) bool { return d < 0 || d > 6 }) {
		return wrong
	}
	if r.Unit == EveryMonth && r.Monthly != SameDate && r.Monthly != SameWeekday && r.Monthly != LastWeekday {
		return wrong
	}
	return nil
}

// String returns the RRULE for a series that starts at start.
func (r *Repeat) String(start moment) string {
	frequency := map[Unit]string{EveryDay: "DAILY", EveryWeek: "WEEKLY", EveryMonth: "MONTHLY", EveryYear: "YEARLY"}
	out := "FREQ=" + frequency[r.Unit]
	if r.Interval > 1 {
		out += fmt.Sprintf(";INTERVAL=%d", r.Interval)
	}
	weekday := weekdayCodes[(start.wall.Weekday()+6)%7]
	switch r.Unit {
	case EveryWeek:
		var days []string
		for i, code := range weekdayCodes {
			if slices.Contains(r.Weekdays, i) {
				days = append(days, code)
			}
		}
		if len(days) == 0 {
			days = []string{weekday}
		}
		out += ";BYDAY=" + strings.Join(days, ",")
	case EveryMonth:
		switch r.Monthly {
		case SameDate:
			out += fmt.Sprintf(";BYMONTHDAY=%d", start.wall.Day())
		case SameWeekday:
			out += fmt.Sprintf(";BYDAY=%d%s", (start.wall.Day()-1)/7+1, weekday)
		case LastWeekday:
			out += ";BYDAY=-1" + weekday
		}
	}
	if r.Count > 0 {
		out += fmt.Sprintf(";COUNT=%d", r.Count)
	}
	if until, err := time.Parse(time.DateOnly, r.Until); err == nil {
		// The time of the event itself, so that it is the same day everywhere.
		out += ";UNTIL=" + moment{until.Add(clock(start.wall)), start.date, start.zone}.key()
	}
	return out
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

// dropMisfits removes changed occurrences whose original start the series no
// longer has.
func (e *editor) dropMisfits(allowed bool) error {
	now, err := Parse(e.cal.String())
	if err != nil || len(now.events) != 1 {
		return ErrNotEditable
	}
	series, misfits := now.events[0], map[int]bool{}
	for i, x := range now.changed {
		one := matcher{}
		one.add(*x.replaces, series.start, x)
		found := false
		near := x.replaces.wall
		series.starts(near, near, NewBudget(), func(m moment) bool {
			found = one.has(m)
			return !found
		})
		if !found || !series.repeats() {
			misfits[i] = true
		}
	}
	if len(misfits) == 0 {
		return nil
	}
	if !allowed {
		return &MisfitError{len(misfits)}
	}
	n := -1
	e.cal.Keep(func(p contentline.Part) bool {
		if p.Child == nil || p.Child.Name != ical.CompEvent || p.Child.Get(ical.PropRecurrenceID) == nil {
			return true
		}
		n++
		return !misfits[n]
	})
	return nil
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
