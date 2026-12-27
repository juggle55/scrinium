package ics

import (
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// Message writes what a participant gets. before and after are the versions that
// Notices has compared, after the note of Sent.
func (n Notice) Message(before, after string, now time.Time) (method, text string, err error) {
	source := after
	if n.Kind == NoticeCancel && n.only == nil {
		source = before // it says who and what is cancelled
	}
	e, err := newEditor(source, now)
	if err != nil {
		return "", "", err
	}
	method = "REQUEST"
	if n.Kind == NoticeCancel {
		method = "CANCEL"
	}
	cal := newCalendar(productID)
	cal.Add(contentline.NewProp(propMethod, method))

	var about []*Event
	sequence := 0
	switch {
	case n.Kind != NoticeCancel && n.only != nil:
		for _, x := range e.obj.changed {
			if slices.Contains(n.only, x.replaces.key()) {
				about = append(about, x)
			}
		}
	case n.Kind != NoticeCancel:
		about = append(slices.Clone(e.obj.events), e.obj.changed...)
	case n.only != nil:
		sequence = e.lastSequence()
	default:
		about = e.obj.whole()
		sequence = e.lastSequence() + 1
		if after != "" {
			now, err := newEditor(after, now)
			if err != nil {
				return "", "", err
			}
			sequence = max(sequence, now.lastSequence())
		}
	}
	add := func(c *contentline.Component) { cal.Parts = append(cal.Parts, contentline.Part{Child: c}) }
	for _, event := range about {
		c := public(e.components[event], now)
		if n.Kind == NoticeCancel {
			c.Remove(ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropStatus, ical.PropDescription, ical.PropURL)
			c.Set(contentline.NewProp(ical.PropSequence, strconv.Itoa(sequence)))
			if after == "" {
				c.Set(contentline.NewProp(ical.PropStatus, "CANCELLED"))
			} else {
				// It goes on without this one, and only they may leave it.
				eachAttendee(c, func(p *ical.Prop) *ical.Prop {
					if isAttendee(p, n.Addr) {
						return p
					}
					return nil
				})
			}
		}
		add(c)
	}
	if n.Kind == NoticeCancel {
		for _, key := range n.only {
			m, err := momentOf(key, e.event)
			if err != nil {
				return "", "", err
			}
			c := public(e.series, now)
			c.Remove(ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropDescription, ical.PropURL, ical.PropDuration, ical.PropDateTimeEnd)
			c.Set(e.sameKind(ical.PropDateTimeStart, m))
			c.Add(e.sameKind(ical.PropRecurrenceID, m))
			c.Set(contentline.NewProp(ical.PropSequence, strconv.Itoa(sequence)))
			c.Set(contentline.NewProp(ical.PropStatus, "CANCELLED"))
			add(c)
		}
	}
	used := map[string]bool{}
	for _, c := range cal.Children(ical.CompEvent) {
		for _, p := range c.Parts {
			if p.Prop != nil {
				used[p.Prop.Params.Get(ical.ParamTimezoneID)] = true
			}
		}
	}
	for _, z := range e.cal.Children(ical.CompTimezone) {
		if used[z.Value(ical.PropTimezoneID)] {
			cal.Parts = slices.Insert(cal.Parts, firstChild(cal), contentline.Part{Child: z.Clone()})
		}
	}
	if err := (&editor{cal: cal, now: now}).addZones(); err != nil {
		return "", "", err
	}
	text = cal.String()
	if _, err := ReadInvitation(text, method); err != nil {
		return "", "", err
	}
	return method, text, nil
}

// momentOf returns the start of an occurrence by its key.
func momentOf(key string, series *Event) (moment, error) {
	m, err := parseMoment(key, ical.NewProp(ical.PropDateTimeStart), newZones(&ical.Calendar{Component: &ical.Component{}}))
	if err != nil {
		return m, err
	}
	return series.inSeries(m), nil
}

// publicProps is everything that others get to see. A list of what is allowed
// cannot forget something private.
var publicProps = []string{ical.PropUID, ical.PropRecurrenceID, ical.PropSequence, ical.PropDateTimeStart, ical.PropDateTimeEnd, ical.PropDuration,
	ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropSummary, ical.PropLocation, ical.PropDescription, ical.PropURL,
	ical.PropStatus, ical.PropOrganizer, ical.PropAttendee}

var publicPeople = []string{ical.ParamCommonName, "CUTYPE", ical.ParamRole, ical.ParamParticipationStatus, "RSVP", "MEMBER", "DELEGATED-FROM", "DELEGATED-TO"}

func public(c *contentline.Component, now time.Time) *contentline.Component {
	out := &contentline.Component{Name: ical.CompEvent}
	for _, part := range c.Parts {
		if part.Prop == nil || !slices.Contains(publicProps, part.Prop.Name) {
			continue
		}
		p := part.Prop
		if p.Name == ical.PropOrganizer || p.Name == ical.PropAttendee {
			p = withParams(p, func(params ical.Params) {
				maps.DeleteFunc(params, func(name string, _ []string) bool { return !slices.Contains(publicPeople, name) })
			})
		}
		out.Add(p)
	}
	out.Add(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
	if out.Get(ical.PropSequence) == nil {
		out.Add(contentline.NewProp(ical.PropSequence, "0"))
	}
	return out
}
