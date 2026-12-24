package ics

import (
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// Due is a reminder of one occurrence.
type Due struct {
	Occurrence
	At time.Time
	// Name is the same as long as occurrence and reminder take place at the
	// same times, wherever the user is.
	Name string
}

// RemindBudget is for one object. More than this are no reminders for people.
func RemindBudget() *Budget { return &Budget{Steps: 100_000, Occurrences: 1000} }

// alarm is a reminder that shows something.
type alarm struct {
	at      time.Time // fixed, or zero and
	days    int       // relative: full days, which can have 23 or 25 hours,
	rest    time.Duration
	fromEnd bool
	text    string
	// seen is when the user has dismissed it in another program (RFC 9074).
	seen time.Time
}

const (
	propAcknowledged = "ACKNOWLEDGED"
	maxLead          = 366 // days before an event
	maxLag           = 31  // days after it
)

func (e *Event) shownAlarms() (out []alarm) {
	for _, c := range e.alarms {
		// Others send mail, or stand for "none".
		if p := c.Props.Get(ical.PropAction); p != nil {
			if action := strings.ToUpper(strings.TrimSpace(p.Value)); action != "DISPLAY" && action != "AUDIO" {
				continue
			}
		}
		p := c.Props.Get(ical.PropTrigger)
		if p == nil {
			continue
		}
		a := alarm{text: strings.ToUpper(strings.TrimSpace(p.Value)), fromEnd: strings.EqualFold(p.Params.Get(ical.ParamRelated), "END")}
		if a.fromEnd {
			a.text += " END"
		}
		value := strings.ToUpper(strings.TrimSpace(p.Value))
		if t, err := time.Parse(wallFormat+"Z", value); err == nil {
			a.at = t
		} else if !a.readRelative(value) {
			continue
		}
		if p := c.Props.Get(propAcknowledged); p != nil {
			a.seen, _ = time.Parse(wallFormat+"Z", strings.TrimSpace(p.Value))
		}
		out = append(out, a)
	}
	return out
}

func (a *alarm) readRelative(value string) bool {
	whole, rest, timed := strings.Cut(value, "T")
	sign := time.Duration(1)
	if strings.HasPrefix(whole, "-") {
		sign = -1
	}
	if strings.TrimLeft(whole, "+-") != "P" {
		d, ok := parseDuration(whole)
		if !ok {
			return false
		}
		a.days = int(d / day)
	}
	if timed {
		d, ok := parseDuration("PT" + rest)
		if !ok {
			return false
		}
		a.rest = sign * d
	}
	total := time.Duration(a.days)*day + a.rest
	return total >= -maxLead*day && total <= maxLag*day
}

func (a alarm) due(o Occurrence, loc *time.Location) time.Time {
	if !a.at.IsZero() {
		return a.at
	}
	from := o.Start
	if a.fromEnd {
		from = o.End
	}
	return from.In(loc).AddDate(0, 0, a.days).Add(a.rest)
}

// Reminders returns what is due after from and not after to, for someone in
// loc. Events that do not take place have none.
func (o *Object) Reminders(from, to time.Time, loc *time.Location, b *Budget) (out []Due) {
	// How far reminders are away from the events, to look at no more than
	// necessary.
	lead, lag := day, day // a day can have 25 hours, and limits are not included
	fixed, found := false, false
	for _, e := range append(append([]*Event{}, o.events...), o.changed...) {
		for _, a := range e.shownAlarms() {
			found, fixed = true, fixed || !a.at.IsZero()
			if d := time.Duration(a.days)*day + a.rest; d < 0 {
				lead = max(lead, -d+day)
			} else {
				lag = max(lag, d+day)
			}
		}
	}
	if !found {
		return nil
	}
	if fixed {
		lead, lag = maxLead*day, maxLag*day
	}
	fixedOnes := map[string]bool{}
	alarms := map[*Event][]alarm{}
	for _, x := range o.Expand(from.Add(-lag), to.Add(lead), loc, b) {
		if x.Event.Cancelled() {
			continue
		}
		list, known := alarms[x.Event]
		if !known {
			list = x.Event.shownAlarms()
			alarms[x.Event] = list
		}
		for _, a := range list {
			at := a.due(x, loc)
			if !at.After(from) || at.After(to) || !a.seen.IsZero() && !a.seen.Before(at) {
				continue
			}
			name := x.Key + " " + x.start.key() + " " + a.text
			if !a.at.IsZero() { // only once, not for each occurrence
				if name = a.text; x.End.Before(at) && x.Repeats || fixedOnes[name] {
					continue
				}
				fixedOnes[name] = true
			}
			out = append(out, Due{Occurrence: x, At: at, Name: name})
		}
	}
	return out
}
