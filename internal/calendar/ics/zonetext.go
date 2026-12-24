package ics

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// zoneYears is how far a written time zone is checked, and how far irregular
// changes are listed. Regular ones have a rule without an end.
const zoneYears = 20

// transition is a change of the clock.
type transition struct {
	wall     time.Time // on the clock before the change
	from, to int       // seconds east of UTC
	name     string
}

// writeZone describes a zone from a time on, as a VTIMEZONE. Go only knows the
// single changes, so the rules behind them are found again here.
func writeZone(loc *time.Location, from, now time.Time) (*contentline.Component, error) {
	last := from
	if now.After(last) {
		last = now
	}
	last = time.Date(last.Year()+zoneYears, 12, 31, 0, 0, 0, 0, time.UTC)
	changes := transitions(loc, from.AddDate(-1, 0, 0), last)
	for _, rules := range []bool{true, false} {
		if c := describeZone(loc, changes, last, rules); zoneIsRight(c, loc, from, last) {
			return c, nil
		}
	}
	return nil, errors.New("cannot describe the time zone " + loc.String())
}

// transitions returns the change that counts at the start, and all after it.
func transitions(loc *time.Location, from, to time.Time) (out []transition) {
	at := from
	if start, _ := from.In(loc).ZoneBounds(); !start.IsZero() {
		at = start
	} else {
		name, offset := from.In(loc).Zone()
		out = append(out, transition{time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), offset, offset, name})
		if at = periodEnd(from, loc); at.IsZero() {
			return out
		}
	}
	for !at.After(to) {
		old, before := at.Add(-time.Second).In(loc).Zone()
		name, after := at.In(loc).Zone()
		// Far in the future, Go also ends a period with each year.
		if len(out) == 0 || old != name || before != after {
			out = append(out, transition{at.UTC().Add(time.Duration(before) * time.Second), before, after, name})
		}
		end := periodEnd(at, loc)
		if end.IsZero() {
			break
		}
		at = end
	}
	return out
}

// periodEnd returns when the clock changes next after t, or zero for never. It
// is always later than t, so that loops come to an end: before 1.27, Go takes
// every year after the end of its tables for 365 days long, and on the last day
// of a leap year it says that the period ends right then.
func periodEnd(t time.Time, loc *time.Location) time.Time {
	_, end := t.In(loc).ZoneBounds()
	if !end.IsZero() && !end.After(t) {
		return t.Add(day)
	}
	return end
}

func describeZone(loc *time.Location, changes []transition, last time.Time, rules bool) *contentline.Component {
	c := &contentline.Component{Name: ical.CompTimezone}
	c.Add(contentline.NewProp(ical.PropTimezoneID, loc.String()))
	for len(changes) > 0 {
		// Changes of the same kind belong together.
		first := changes[0]
		same := func(t transition) bool {
			return t.from == first.from && t.to == first.to && t.name == first.name &&
				(!rules || (t.wall.Month() == first.wall.Month() && clock(t.wall) == clock(first.wall)))
		}
		var group []transition
		for _, t := range changes {
			if same(t) {
				group = append(group, t)
			}
		}
		changes = slices.DeleteFunc(slices.Clone(changes), same)
		if rules {
			if n, rule := yearly(group, last); rule != "" {
				if n > 0 {
					c.Parts = append(c.Parts, contentline.Part{Child: observance(group[:n], "")})
				}
				group = group[n:]
				c.Parts = append(c.Parts, contentline.Part{Child: observance(group[:1], rule)})
				continue
			}
		}
		c.Parts = append(c.Parts, contentline.Part{Child: observance(group, "")})
	}
	return c
}

func clock(t time.Time) time.Duration { return t.Sub(t.Truncate(day)) }

// yearly finds a rule that all changes from number n on follow, until the end.
func yearly(group []transition, last time.Time) (n int, rule string) {
	end := group[len(group)-1].wall
	if end.Year() < last.Year()-1 {
		return 0, "" // no longer in use
	}
	best := len(group)
	try := func(position int) {
		i := len(group) - 1
		for ; i >= 0; i-- {
			t := group[i].wall
			if t.Weekday() != end.Weekday() || !atPosition(t, position) || end.Year()-t.Year() != len(group)-1-i {
				break
			}
		}
		if i+1 < best && len(group)-i-1 >= 3 {
			best = i + 1
			rule = fmt.Sprintf("FREQ=YEARLY;BYMONTH=%d;BYDAY=%d%s", end.Month(), position, weekdayCodes[(end.Weekday()+6)%7])
		}
	}
	try(-1)
	try((end.Day()-1)/7 + 1)
	return best, rule
}

// atPosition reports whether t is the n-th of its weekday in the month, or the
// last one for -1.
func atPosition(t time.Time, n int) bool {
	if n < 0 {
		return t.AddDate(0, 0, 7).Month() != t.Month()
	}
	return (t.Day()-1)/7+1 == n
}

var weekdayCodes = [7]string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

func observance(group []transition, rule string) *contentline.Component {
	first := group[0]
	c := &contentline.Component{Name: ical.CompTimezoneStandard}
	if first.to > first.from {
		c.Name = ical.CompTimezoneDaylight
	}
	c.Add(contentline.NewProp(ical.PropDateTimeStart, first.wall.Format(wallFormat)))
	c.Add(contentline.NewProp(ical.PropTimezoneOffsetFrom, formatOffset(first.from)))
	c.Add(contentline.NewProp(ical.PropTimezoneOffsetTo, formatOffset(first.to)))
	c.Add(contentline.NewProp(ical.PropTimezoneName, first.name))
	if rule != "" {
		c.Add(contentline.NewProp(ical.PropRecurrenceRule, rule))
	}
	for _, t := range group[1:] {
		c.Add(contentline.NewProp(ical.PropRecurrenceDates, t.wall.Format(wallFormat)))
	}
	return c
}

func formatOffset(seconds int) string {
	sign := '+'
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	s := fmt.Sprintf("%c%02d%02d", sign, seconds/3600, seconds/60%60)
	if seconds%60 != 0 {
		s += fmt.Sprintf("%02d", seconds%60)
	}
	return s
}

// zoneIsRight reads the description again and compares it around each change.
func zoneIsRight(c *contentline.Component, loc *time.Location, from, to time.Time) bool {
	cal, err := ical.NewDecoder(strings.NewReader((&contentline.Component{Name: ical.CompCalendar, Parts: []contentline.Part{{Child: c}}}).String())).Decode()
	if err != nil {
		return false
	}
	own := newOwnZone(cal.Children[0])
	if own == nil {
		return false
	}
	right := func(t time.Time) bool { return own.toWall(t).Equal(ianaZone{loc}.toWall(t)) }
	for at := from; at.Before(to); {
		end := periodEnd(at, loc)
		if !right(at) || (!end.IsZero() && !right(end.Add(-time.Second))) {
			return false
		}
		if end.IsZero() {
			break
		}
		at = end
	}
	// Without a change in Go's data, there must be none in the description.
	for at := from; at.Before(to); at = at.AddDate(0, 1, 0) {
		if !right(at) {
			return false
		}
	}
	return true
}
