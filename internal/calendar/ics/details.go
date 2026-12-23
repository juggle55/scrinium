package ics

import (
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/emersion/go-ical"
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
}

// Reminder is either relative to the start or at a fixed time.
type Reminder struct {
	// SecondsBefore the start; negative after it.
	SecondsBefore int64  `json:"secondsBefore"`
	At            string `json:"at,omitempty"` // RFC 3339
}

// Summary returns the title.
func (e *Event) Summary() string { return line(e.text(ical.PropSummary)) }

// Location returns the place.
func (e *Event) Location() string { return line(e.text(ical.PropLocation)) }

// Cancelled reports whether the event does not take place.
func (e *Event) Cancelled() bool {
	return strings.EqualFold(strings.TrimSpace(e.text(ical.PropStatus)), "CANCELLED")
}

func (e *Event) text(name string) string {
	if p := e.props.Get(name); p != nil {
		return unescape(p.Value)
	}
	return ""
}

// Details returns everything that lists do not show. For a changed occurrence,
// the rule is the one of its series.
func (o *Object) Details(x Occurrence) Details {
	e := x.Event
	d := Details{Times: e.times(x.start), Description: clean(e.text(ical.PropDescription)), Attendees: []Person{}, Reminders: []Reminder{}}
	if u, err := url.Parse(e.text(ical.PropURL)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		d.URL = u.String()
	}
	if e.start.zone != nil {
		d.TimeZone = e.start.zone.name()
	}
	for _, series := range append([]*Event{e}, o.events...) {
		if p := series.props.Get(ical.PropRecurrenceRule); p != nil && series.uid == e.uid {
			d.Recurrence = line(p.Value)
			break
		}
	}
	if p := e.props.Get(ical.PropOrganizer); p != nil {
		person := toPerson(p)
		d.Organizer = &person
	}
	for _, p := range e.props.Values(ical.PropAttendee) {
		d.Attendees = append(d.Attendees, toPerson(&p))
	}
	for _, a := range e.alarms {
		if r, ok := e.reminder(a.Props.Get(ical.PropTrigger)); ok {
			d.Reminders = append(d.Reminders, r)
		}
	}
	return d
}

func toPerson(p *ical.Prop) Person {
	out := Person{Name: line(p.Params.Get(ical.ParamCommonName)), Status: strings.ToLower(line(p.Params.Get(ical.ParamParticipationStatus))),
		Optional: strings.EqualFold(p.Params.Get(ical.ParamRole), "OPT-PARTICIPANT")}
	if out.Status == "" {
		out.Status = "needs-action"
	}
	if len(p.Value) > 7 && strings.EqualFold(p.Value[:7], "mailto:") {
		out.Addr = line(p.Value[7:])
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

// unescape reads a text value. Unlike go-ical, it accepts commas that are not
// escaped, and keeps what it does not know.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		case '\\', ';', ',':
			b.WriteByte(s[i])
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// clean removes control characters except line breaks and tabs.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
}

func line(s string) string { return strings.Join(strings.Fields(clean(s)), " ") }
