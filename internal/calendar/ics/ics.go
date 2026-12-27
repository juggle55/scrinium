// Package ics reads calendar objects and calculates when their events take
// place. It has to cope with whatever other programs write.
package ics

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

const (
	dateFormat = "20060102"
	wallFormat = "20060102T150405"
)

// Object is one calendar object: an event, a series with its changed
// occurrences, or only some occurrences of a series.
type Object struct {
	UID     string
	events  []*Event // without a RECURRENCE-ID; normally one
	changed []*Event
}

// whole is the event itself, or its changed occurrences if there is nothing else.
func (o *Object) whole() []*Event {
	if len(o.events) == 0 {
		return o.changed
	}
	return o.events
}

// moment is a time as an event states it.
type moment struct {
	wall time.Time
	date bool // a day without a time
	zone zone // nil for days, and for times that count wherever one is
}

// at returns the moment for someone in loc.
func (m moment) at(loc *time.Location) time.Time {
	if m.zone == nil {
		return ianaZone{loc}.toUTC(m.wall)
	}
	return m.zone.toUTC(m.wall)
}

// Event is one VEVENT.
type Event struct {
	uid        string
	props      ical.Props
	alarms     []*ical.Component
	start      moment
	days       int           // length: first full days,
	length     time.Duration // then the rest
	rule       *rule
	extra      []moment
	exceptions matcher
	replaces   *moment // the occurrence that a changed one stands for
}

// catchPanics keeps a bug here or in the libraries from ending the program.
// The fuzz test wants to see it.
var catchPanics = true

var (
	errNoStart    = errors.New("event without a start")
	errNoCalendar = errors.New("not a valid calendar object")
)

// Parse reads an object. It returns an object without events if it holds
// something else, such as a task. Errors never contain contents.
func Parse(data string) (obj *Object, err error) {
	defer func() {
		if catchPanics && recover() != nil {
			obj, err = nil, errors.New("panic while reading an object")
		}
	}()
	cal, err := ical.NewDecoder(strings.NewReader(data)).Decode()
	if err != nil {
		return nil, errNoCalendar // err may quote it
	}
	zones := newZones(cal)
	obj = &Object{}
	for _, c := range cal.Children {
		if c.Name != ical.CompEvent {
			continue
		}
		e, err := parseEvent(c, zones)
		if err != nil {
			return nil, err
		}
		if obj.UID == "" {
			obj.UID = e.uid
		}
		if e.replaces != nil {
			obj.changed = append(obj.changed, e)
		} else {
			obj.events = append(obj.events, e)
		}
	}
	return obj, nil
}

// HasEvents is false for tasks and the like.
func (o *Object) HasEvents() bool { return len(o.events)+len(o.changed) > 0 }

func parseEvent(c *ical.Component, zones *zones) (*Event, error) {
	e := &Event{props: c.Props, exceptions: matcher{}}
	if p := c.Props.Get(ical.PropUID); p != nil {
		e.uid = p.Value
	}
	p := c.Props.Get(ical.PropDateTimeStart)
	if p == nil {
		return nil, errNoStart
	}
	var err error
	if e.start, err = parseMoment(p.Value, p, zones); err != nil {
		return nil, err
	}
	e.readLength(zones)
	if p := c.Props.Get(ical.PropRecurrenceID); p != nil {
		m, err := parseMoment(p.Value, p, zones)
		if err != nil {
			return nil, err
		}
		e.replaces = &m
	} else {
		if p := c.Props.Get(ical.PropRecurrenceRule); p != nil {
			e.rule = parseRule(p.Value, e.start)
		}
		for _, p := range c.Props.Values(ical.PropRecurrenceDates) {
			for v := range strings.SplitSeq(p.Value, ",") {
				v, _, _ = strings.Cut(v, "/") // a period; its length is ignored
				if m, err := parseMoment(v, &p, zones); err == nil {
					e.extra = append(e.extra, m)
				}
			}
		}
		for _, p := range c.Props.Values(ical.PropExceptionDates) {
			for v := range strings.SplitSeq(p.Value, ",") {
				if m, err := parseMoment(v, &p, zones); err == nil {
					e.exceptions.add(m, e.start, nil)
				}
			}
		}
	}
	for _, child := range c.Children {
		if child.Name == ical.CompAlarm {
			e.alarms = append(e.alarms, child)
		}
	}
	return e, nil
}

func parseMoment(value string, p *ical.Prop, zones *zones) (moment, error) {
	value = strings.TrimSpace(value)
	if t, err := time.Parse(dateFormat, value); err == nil {
		return moment{wall: t, date: true}, nil
	}
	t, err := time.Parse(wallFormat, strings.TrimSuffix(value, "Z"))
	if err != nil {
		return moment{}, errors.New("event with an invalid time")
	}
	m := moment{wall: t}
	if strings.HasSuffix(value, "Z") {
		m.zone = ianaZone{time.UTC}
	} else if id := p.Params.Get(ical.ParamTimezoneID); id != "" {
		m.zone = zones.find(id)
	}
	return m, nil
}

// readLength reads the end or the duration. What makes no sense counts as
// missing: such an event lasts one day, or has no length.
func (e *Event) readLength(zones *zones) {
	defer func() {
		if e.start.date {
			e.days, e.length = max(1, e.days+int(e.length/(24*time.Hour))), 0
		} else if e.days < 0 || e.length < 0 {
			e.days, e.length = 0, 0
		}
	}()
	if p := e.props.Get(ical.PropDateTimeEnd); p != nil {
		end, err := parseMoment(p.Value, p, zones)
		switch {
		case err != nil || end.date != e.start.date:
		case end.zone != nil && e.start.zone != nil:
			e.length = end.zone.toUTC(end.wall).Sub(e.start.zone.toUTC(e.start.wall))
		default:
			e.length = end.wall.Sub(e.start.wall)
		}
	} else if p := e.props.Get(ical.PropDuration); p != nil {
		// A day can have 23 or 25 hours, 24 hours are always the same.
		day, rest, timed := strings.Cut(strings.ToUpper(strings.TrimSpace(p.Value)), "T")
		if d, ok := parseDuration(day); ok {
			e.days = int(d / (24 * time.Hour))
		}
		if d, ok := parseDuration("PT" + rest); timed && ok {
			e.length = d
		}
		if strings.HasPrefix(day, "-") {
			e.days, e.length = 0, 0
		}
	}
}

const maxDuration = 100 * 366 * 24 * time.Hour

func parseDuration(s string) (time.Duration, bool) {
	p := ical.NewProp(ical.PropDuration)
	p.Value = s
	d, err := p.Duration()
	return d, err == nil && d > -maxDuration && d < maxDuration
}

// end returns the end of the occurrence that starts at m.
func (e *Event) end(m moment, loc *time.Location) time.Time {
	m.wall = m.wall.AddDate(0, 0, e.days)
	return m.at(loc).Add(e.length)
}

// matcher finds occurrences by their original start. Programs do not always
// write it the way the series does, so there are three ways to match.
type matcher map[string]*Event

func (x matcher) add(m, series moment, e *Event) {
	switch {
	case m.date || series.date:
		x["d"+m.wall.Format(dateFormat)] = e
	case m.zone == nil || series.zone == nil:
		x["w"+m.wall.Format(wallFormat)] = e
	default:
		x[fmt.Sprint("i", m.zone.toUTC(m.wall).Unix())] = e
	}
}

func (x matcher) has(m moment) bool {
	if len(x) == 0 {
		return false
	}
	if _, ok := x["d"+m.wall.Format(dateFormat)]; ok {
		return true
	}
	if _, ok := x["w"+m.wall.Format(wallFormat)]; ok {
		return true
	}
	if m.zone == nil {
		return false
	}
	_, ok := x[fmt.Sprint("i", m.zone.toUTC(m.wall).Unix())]
	return ok
}
