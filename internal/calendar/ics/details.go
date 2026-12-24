package ics

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// Details is what an event says about itself. All texts are plain text, and
// come from whoever sent the event.
type Details struct {
	Description string `json:"description"`
	// URL is empty unless it is a web address.
	URL string `json:"url"`
	// TimeZone is the zone of the event: an IANA name, or empty for whole days,
	// for local times and for zones without a name.
	TimeZone string `json:"timeZone"`
	// Recurrence is the RRULE of the series, or empty.
	Recurrence string     `json:"recurrence"`
	Organizer  *Person    `json:"organizer"` // null without one
	Attendees  []Person   `json:"attendees"`
	Reminders  []Reminder `json:"reminders"`
	// Times are the ones of this occurrence, as the event states them.
	Times Times `json:"times"`
}

// Person is the organizer or a participant.
type Person struct {
	Name string `json:"name"`
	Addr string `json:"addr"` // email address, or empty
	// Status is the answer: accepted, declined, tentative or needs-action.
	Status string `json:"status"`
	// Optional participants need not come.
	Optional bool `json:"optional"`
	// Comment is what they have said with their answer.
	Comment string `json:"comment"`
	// Told says whether they know the event as it is.
	Told Told `json:"told"`
}

// Told is what a participant knows about an event of the user.
type Told string

const (
	ToldUnknown Told = ""        // another program has invited them
	ToldCurrent Told = "current" // the event as it is
	ToldOld     Told = "old"     // an earlier version
	ToldNothing Told = "nothing" // they were not invited yet
)

// Reminder is either relative to the start or at a fixed time.
type Reminder struct {
	// SecondsBefore the start; negative after it.
	SecondsBefore int64  `json:"secondsBefore"`
	At            string `json:"at,omitempty"` // RFC 3339
}

// Summary returns the title.
func (e *Event) Summary() string { return contentline.Line(e.text(ical.PropSummary)) }

// Location returns the place.
func (e *Event) Location() string { return contentline.Line(e.text(ical.PropLocation)) }

// Cancelled reports whether the event does not take place.
func (e *Event) Cancelled() bool {
	return strings.EqualFold(strings.TrimSpace(e.text(ical.PropStatus)), "CANCELLED")
}

func (e *Event) text(name string) string {
	if p := e.props.Get(name); p != nil {
		return contentline.Unescape(p.Value)
	}
	return ""
}

// Details returns everything that lists do not show. For a changed occurrence,
// the rule is the one of its series.
func (o *Object) Details(x Occurrence) Details {
	e := x.Event
	d := Details{Times: e.times(x.start), Description: contentline.Clean(e.text(ical.PropDescription)), Attendees: []Person{}, Reminders: []Reminder{}}
	if u, err := url.Parse(e.text(ical.PropURL)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		d.URL = u.String()
	}
	if e.start.zone != nil {
		d.TimeZone = e.start.zone.name()
	}
	for _, series := range append([]*Event{e}, o.events...) {
		if p := series.props.Get(ical.PropRecurrenceRule); p != nil && series.uid == e.uid {
			d.Recurrence = contentline.Line(p.Value)
			break
		}
	}
	if p := e.props.Get(ical.PropOrganizer); p != nil {
		person := toPerson(p)
		d.Organizer = &person
	}
	for _, p := range e.props.Values(ical.PropAttendee) {
		person := toPerson(&p)
		switch k := readKnowledge(&p); {
		case k.state == never:
			person.Told = ToldNothing
		case k.state == told && k.fingerprint == e.fingerprint():
			person.Told = ToldCurrent
		case k.state == told:
			person.Told = ToldOld
		}
		d.Attendees = append(d.Attendees, person)
	}
	for _, a := range e.alarms {
		if r, ok := e.reminder(a.Props.Get(ical.PropTrigger)); ok {
			d.Reminders = append(d.Reminders, r)
		}
	}
	return d
}

func toPerson(p *ical.Prop) Person {
	out := Person{Name: contentline.Line(p.Params.Get(ical.ParamCommonName)), Status: strings.ToLower(contentline.Line(p.Params.Get(ical.ParamParticipationStatus))),
		Optional: strings.EqualFold(p.Params.Get(ical.ParamRole), "OPT-PARTICIPANT"), Comment: contentline.Line(p.Params.Get(paramComment))}
	if out.Status == "" {
		out.Status = "needs-action"
	}
	if len(p.Value) > 7 && strings.EqualFold(p.Value[:7], "mailto:") {
		out.Addr = contentline.Line(p.Value[7:])
	}
	return out
}

func (e *Event) reminder(p *ical.Prop) (Reminder, bool) {
	if p == nil {
		return Reminder{}, false
	}
	if d, ok := parseDuration(strings.TrimSpace(p.Value)); ok {
		if strings.EqualFold(p.Params.Get(ical.ParamRelated), "END") {
			d += time.Duration(e.days)*day + e.length
		}
		return Reminder{SecondsBefore: -int64(d / time.Second)}, true
	}
	if t, err := time.Parse(wallFormat+"Z", strings.TrimSpace(p.Value)); err == nil {
		return Reminder{At: t.Format(time.RFC3339)}, true
	}
	return Reminder{}, false
}

// AnswerOf returns the answer of the participant whose address is meant, or
// nothing.
func (e *Event) AnswerOf(is func(addr string) bool) string {
	for _, p := range e.props.Values(ical.PropAttendee) {
		if person := toPerson(&p); person.Addr != "" && is(person.Addr) {
			return person.Status
		}
	}
	return ""
}

// Text is what a search looks at in one event.
type Text struct {
	// Key is the original start of an occurrence that was changed on its own,
	// and empty for all others.
	Key     string
	Repeats bool // it has to be calculated when it takes place
	Text    string
}

// Texts returns the texts of all events: title, place, description and people.
func (o *Object) Texts() (out []Text) {
	text := func(e *Event) string {
		parts := []string{e.Summary(), e.Location(), contentline.Clean(e.text(ical.PropDescription))}
		people := slices.Clone(e.props.Values(ical.PropAttendee))
		if p := e.props.Get(ical.PropOrganizer); p != nil {
			people = append(people, *p)
		}
		for _, p := range people {
			person := toPerson(&p)
			parts = append(parts, person.Name, person.Addr)
		}
		return strings.Join(parts, "\n")
	}
	for _, e := range o.events {
		out = append(out, Text{"", e.repeats(), text(e)})
	}
	for _, e := range o.changed {
		out = append(out, Text{e.replaces.key(), true, text(e)})
	}
	return out
}
