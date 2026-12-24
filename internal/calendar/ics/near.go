package ics

import "time"

// Near returns when an event takes place next, or if it is over, when it did
// last. It looks at occurrences between from and to; zero times are no limit.
// What ends before today is over. keys are those of the occurrences with a
// text of their own that count, and an empty one stands for all others.
func (o *Object) Near(from, to, today time.Time, loc *time.Location, keys map[string]bool, b *Budget) (best Occurrence, found bool) {
	defer func() {
		if catchPanics && recover() != nil {
			best, found = Occurrence{}, false
		}
	}()
	upcoming, inPeriod := false, false
	// consider returns whether this one is still to come.
	consider := func(e *Event, m moment, key string, repeats bool) bool {
		start, end := m.at(loc), e.end(m, loc)
		if (!to.IsZero() && !start.Before(to)) || (!from.IsZero() && start.Before(from) && !end.After(from)) {
			return false
		}
		inPeriod = true
		next := !start.Before(today) || end.After(today)
		if found && (upcoming && !next || upcoming == next && start.Before(best.Start) != next) {
			return next // the other one is nearer
		}
		found, upcoming = true, next
		best = Occurrence{Event: e, Key: key, Start: start, End: end, AllDay: m.date, Repeats: repeats,
			Incomplete: e.rule != nil && e.rule.ignored, start: m}
		return next
	}
	for _, e := range o.changed {
		if key := e.replaces.key(); keys[key] {
			consider(e, e.start, key, true)
		}
	}
	if !keys[""] {
		return best, found
	}
	for _, e := range o.events {
		changed := o.changedOf(e)
		exists := func(m moment) bool { return !e.exceptions.has(m) && !changed.has(m) }
		// Single dates come in any order, those of the rule one after another.
		single, rule := *e, *e
		single.rule, rule.extra = nil, nil
		single.starts(earliest, latest, b, func(m moment) bool {
			if exists(m) {
				consider(e, m, m.key(), e.repeats())
			}
			return true
		})
		if e.rule == nil {
			continue
		}
		// look goes through a part of the rule until something is still to come.
		look := func(from, to time.Time) (next bool) {
			rule.starts(from, to, b, func(m moment) bool {
				next = !m.wall.Equal(e.start.wall) && exists(m) && consider(e, m, m.key(), true)
				return !next
			})
			return next
		}
		end := latest
		if !to.IsZero() {
			end = to
		}
		begin := today
		if from.After(today) {
			begin = from
		}
		if look(begin.Add(-e.maxLength()), end) {
			continue
		}
		// It is over. The last one is most likely close to the end, so look there
		// first.
		over := today
		if end.Before(over) {
			over = end
		}
		if e.rule.hasUntil && e.rule.opt.Until.Before(over) {
			over = e.rule.opt.Until.Add(day)
		}
		inPeriod = false
		for _, days := range []time.Duration{10, 40, 400} {
			if look(over.Add(-days*day), over); inPeriod {
				break
			}
		}
		if !inPeriod {
			look(earliest, over)
		}
	}
	return best, found
}

var (
	earliest = time.Date(1, 1, 3, 0, 0, 0, 0, time.UTC)
	latest   = time.Date(9999, 12, 1, 0, 0, 0, 0, time.UTC)
)
