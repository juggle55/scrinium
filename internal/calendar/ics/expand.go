package ics

import "time"

// Occurrence is one time an event takes place.
type Occurrence struct {
	Event *Event
	// Key is the original start. It names the occurrence even if it was moved.
	Key        string
	Start, End time.Time // for whole days, midnight in the user's time zone
	AllDay     bool
	Repeats    bool
	// Incomplete means that more occurrences exist, but are not calculated.
	Incomplete bool

	start moment // as the event states it
}

// Budget limits the work for one answer, however many events there are.
type Budget struct {
	Steps       int
	Occurrences int
	Exceeded    bool // something is missing in the answer
}

// NewBudget allows about half a second of calculating.
func NewBudget() *Budget { return &Budget{Steps: 1_000_000, Occurrences: 10_000} }

// maxSteps is for one series. A daily one reaches it after 540 years, an
// hourly one after 22.
const maxSteps = 200_000

// day is more than any time zone differs from UTC.
const day = 24 * time.Hour

// Expand returns what takes place between from and to, for someone in loc. It
// is not sorted.
func (o *Object) Expand(from, to time.Time, loc *time.Location, b *Budget) (out []Occurrence) {
	defer func() {
		if catchPanics && recover() != nil {
			b.Exceeded = true
		}
	}()
	add := func(e *Event, start moment, key string, repeats bool) bool {
		s, end := start.at(loc), e.end(start, loc)
		if !s.Before(to) || end.Before(from) || (end.Equal(from) && !s.Equal(end)) {
			return true
		}
		if b.Occurrences <= 0 {
			b.Exceeded = true
			return false
		}
		b.Occurrences--
		out = append(out, Occurrence{Event: e, Key: key, Start: s, End: end, AllDay: start.date, Repeats: repeats,
			Incomplete: e.rule != nil && e.rule.ignored, start: start})
		return true
	}
	for _, e := range o.events {
		changed := o.changedOf(e)
		e.starts(from.Add(-e.maxLength()), to, b, func(m moment) bool {
			if e.exceptions.has(m) || changed.has(m) {
				return true
			}
			return add(e, m, m.key(), e.repeats())
		})
	}
	for _, e := range o.changed {
		if !add(e, e.start, e.replaces.key(), true) {
			break
		}
	}
	return out
}

func (o *Object) changedOf(series *Event) matcher {
	x := matcher{}
	for _, e := range o.changed {
		if e.uid == series.uid {
			x.add(*e.replaces, series.start, e)
		}
	}
	return x
}

func (e *Event) repeats() bool { return e.rule != nil || len(e.extra) > 0 }

func (e *Event) maxLength() time.Duration { return time.Duration(e.days+1)*day + e.length }

// starts calls yield for the start of each occurrence near the range, until it
// returns false.
func (e *Event) starts(from, to time.Time, b *Budget, yield func(moment) bool) {
	from, to = from.Add(-day), to.Add(day) // wall times differ from UTC
	seen := map[int64]bool{}
	visit := func(m moment) bool {
		if m.wall.Before(from) || m.wall.After(to) || seen[m.wall.Unix()] {
			return true
		}
		seen[m.wall.Unix()] = true
		return yield(m)
	}
	// The start always belongs to it, even if the rule does not fit.
	if !visit(e.start) {
		return
	}
	for _, m := range e.extra {
		if m.date != e.start.date {
			m.date, m.zone = e.start.date, e.start.zone
			if m.date {
				m.wall = m.wall.Truncate(day)
			}
		}
		if !visit(m) {
			return
		}
	}
	if e.rule == nil || e.rule.ignored {
		return
	}
	next := e.rule.iteratorFrom(from)
	for range maxSteps {
		wall, ok := next()
		if !ok || wall.After(to) {
			return
		}
		if b.Steps--; b.Steps < 0 {
			break
		}
		if !visit(moment{wall, e.start.date, e.start.zone}) {
			return
		}
	}
	b.Exceeded = true
}

// key writes the start the way it is used to name an occurrence.
func (m moment) key() string {
	switch {
	case m.date:
		return m.wall.Format(dateFormat)
	case m.zone == nil:
		return m.wall.Format(wallFormat)
	default:
		return m.zone.toUTC(m.wall).Format(wallFormat) + "Z"
	}
}

// Find returns the occurrence with this key. Without a key, it returns the
// event itself, or for a series the first occurrence.
func (o *Object) Find(key string, loc *time.Location) (Occurrence, bool) {
	occurrence := func(e *Event, start moment, key string, repeats bool) (Occurrence, bool) {
		return Occurrence{Event: e, Key: key, Start: start.at(loc), End: e.end(start, loc), AllDay: start.date, Repeats: repeats,
			Incomplete: e.rule != nil && e.rule.ignored, start: start}, true
	}
	for _, e := range o.changed {
		if key == e.replaces.key() || (key == "" && len(o.events) == 0) {
			return occurrence(e, e.start, e.replaces.key(), true)
		}
	}
	for _, e := range o.events {
		if key == "" {
			return occurrence(e, e.start, e.start.key(), e.repeats())
		}
		var near time.Time
		for _, format := range []string{dateFormat, wallFormat, wallFormat + "Z"} {
			if t, err := time.Parse(format, key); err == nil {
				near = t
			}
		}
		if near.IsZero() {
			return Occurrence{}, false
		}
		var found *moment
		changed := o.changedOf(e)
		e.starts(near, near, NewBudget(), func(m moment) bool {
			if m.key() == key && !e.exceptions.has(m) && !changed.has(m) {
				found = &m
			}
			return found == nil
		})
		if found != nil {
			return occurrence(e, *found, key, e.repeats())
		}
	}
	return Occurrence{}, false
}

// Bounds returns the time from the first to the last occurrence, wherever the
// user is. last is zero if there is no end.
func (o *Object) Bounds() (first, last time.Time) {
	endless := false
	include := func(e *Event, m moment) {
		start, end := m.at(time.UTC), e.end(m, time.UTC)
		if m.zone == nil {
			start, end = start.Add(-day), end.Add(day)
		}
		if first.IsZero() || start.Before(first) {
			first = start
		}
		if end.After(last) {
			last = end
		}
	}
	for _, e := range append(o.events, o.changed...) {
		include(e, e.start)
		for _, m := range e.extra {
			include(e, m)
		}
		r := e.rule
		switch {
		case r == nil || r.ignored:
		case r.hasUntil:
			include(e, moment{r.opt.Until, e.start.date, e.start.zone})
		case r.opt.Count > 0 && r.opt.Count <= maxSteps:
			end, next := e.start, r.iterator()
			for t, ok := next(); ok; t, ok = next() {
				end.wall = t
			}
			include(e, end)
		default:
			endless = true
		}
	}
	if endless {
		last = time.Time{}
	}
	return first, last
}
