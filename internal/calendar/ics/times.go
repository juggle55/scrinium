package ics

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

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

// MisfitError means that occurrences which were changed on their own do not
// belong to the changed series any more.
type MisfitError struct{ Count int }

func (e *MisfitError) Error() string {
	return fmt.Sprintf("%d changed occurrences do not fit any more", e.Count)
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
