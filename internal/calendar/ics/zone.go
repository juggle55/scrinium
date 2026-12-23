package ics

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the system may have no time zone data

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// A zone converts between the time on a clock on the wall and the moment it
// stands for. Wall times are time.Time values in UTC that only carry the
// digits, so calculating with them never meets a change of summer time.
type zone interface {
	// toUTC follows RFC 5545: a time that occurs twice means the first one, a
	// time that is skipped is read with the offset from before the change.
	toUTC(wall time.Time) time.Time
	toWall(utc time.Time) time.Time
	name() string // IANA name, or empty
}

type ianaZone struct{ loc *time.Location }

func (z ianaZone) name() string { return z.loc.String() }

func (z ianaZone) toWall(utc time.Time) time.Time {
	_, offset := utc.In(z.loc).Zone()
	return utc.Add(time.Duration(offset) * time.Second)
}

func (z ianaZone) toUTC(wall time.Time) time.Time {
	// time.Date picks one of two possible times, but not always the same one.
	at := func(near time.Time) time.Time {
		_, offset := near.In(z.loc).Zone()
		return wall.Add(-time.Duration(offset) * time.Second)
	}
	before, after := at(wall.Add(-24*time.Hour)), at(wall.Add(24*time.Hour))
	if !z.toWall(before).Equal(wall) && z.toWall(after).Equal(wall) {
		return after
	}
	return before
}

var locations sync.Map // by name; only existing ones, so it cannot grow without end

func location(name string) *time.Location {
	if loc, ok := locations.Load(name); ok {
		return loc.(*time.Location)
	}
	if name == "" || name == "Local" { // both mean something else in Go
		return nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	locations.Store(name, loc)
	return loc
}

// zones finds the time zones of one calendar object.
type zones struct {
	defined map[string]*ical.Component // VTIMEZONE by TZID
	known   map[string]zone
}

func newZones(cal *ical.Calendar) *zones {
	z := &zones{map[string]*ical.Component{}, map[string]zone{}}
	for _, c := range cal.Children {
		if c.Name == ical.CompTimezone {
			if id := c.Props.Get(ical.PropTimezoneID); id != nil {
				z.defined[id.Value] = c
			}
		}
	}
	return z
}

// find returns nil if nothing is known about the name. The time then counts as
// local.
func (z *zones) find(id string) zone {
	if found, ok := z.known[id]; ok {
		return found
	}
	var found zone
	if loc := named(id); loc != nil {
		found = ianaZone{loc}
	} else if c := z.defined[id]; c != nil {
		if p := c.Props.Get("X-LIC-LOCATION"); p != nil && named(p.Value) != nil {
			found = ianaZone{named(p.Value)}
		} else if own := newOwnZone(c); own != nil {
			found = own
		}
	}
	z.known[id] = found
	return found
}

func named(id string) *time.Location {
	id = strings.TrimSpace(id)
	if loc := location(id); loc != nil {
		return loc
	}
	if name, ok := windowsZones[id]; ok {
		return location(name)
	}
	// Some programs put a prefix before it, like /mozilla.org/20050126_1/Europe/Berlin.
	parts := strings.Split(id, "/")
	for n := min(3, len(parts)-1); n >= 2; n-- {
		if loc := location(strings.Join(parts[len(parts)-n:], "/")); loc != nil {
			return loc
		}
	}
	return nil
}

// ownZone is a time zone that only the object itself describes.
type ownZone struct {
	first   time.Duration // offset before all changes
	changes []change      // in order
}

type change struct {
	wall     time.Time // on the clock before the change
	from, to time.Duration
}

const lastZoneYear = 2100

func newOwnZone(c *ical.Component) *ownZone {
	z := &ownZone{}
	for _, part := range c.Children {
		from, ok1 := parseOffset(part.Props.Get(ical.PropTimezoneOffsetFrom))
		to, ok2 := parseOffset(part.Props.Get(ical.PropTimezoneOffsetTo))
		start := part.Props.Get(ical.PropDateTimeStart)
		if !ok1 || !ok2 || start == nil {
			continue
		}
		at, err := time.Parse(wallFormat, start.Value)
		if err != nil {
			continue
		}
		z.changes = append(z.changes, change{at, from, to})
		for _, p := range part.Props.Values(ical.PropRecurrenceDates) {
			for v := range strings.SplitSeq(p.Value, ",") {
				if at, err := time.Parse(wallFormat, v); err == nil {
					z.changes = append(z.changes, change{at, from, to})
				}
			}
		}
		if p := part.Props.Get(ical.PropRecurrenceRule); p != nil {
			// Only yearly rules make sense here, and they are few.
			r := parseRule(p.Value, moment{wall: at})
			if r.ignored || r.opt.Freq != rrule.YEARLY {
				continue
			}
			next := r.iterator()
			for range 2000 {
				t, ok := next()
				if !ok || t.Year() > lastZoneYear {
					break
				}
				z.changes = append(z.changes, change{t, from, to})
			}
		}
	}
	if len(z.changes) == 0 {
		return nil
	}
	slices.SortStableFunc(z.changes, func(a, b change) int { return cmp.Compare(a.wall.Unix(), b.wall.Unix()) })
	z.first = z.changes[0].from
	return z
}

func (z *ownZone) name() string { return "" }

func (z *ownZone) toUTC(wall time.Time) time.Time {
	return wall.Add(-z.offset(func(c change) bool {
		// Skipped times still count with the offset from before.
		return wall.Before(c.wall.Add(max(0, c.to-c.from)))
	}))
}

func (z *ownZone) toWall(utc time.Time) time.Time {
	return utc.Add(z.offset(func(c change) bool { return utc.Before(c.wall.Add(-c.from)) }))
}

// offset returns the one of the last change that is not later.
func (z *ownZone) offset(later func(change) bool) time.Duration {
	i, _ := slices.BinarySearchFunc(z.changes, true, func(c change, _ bool) int {
		if later(c) {
			return 1
		}
		return -1
	})
	if i == 0 {
		return z.first
	}
	return z.changes[i-1].to
}

// parseOffset reads a value like +0100 or -023000.
func parseOffset(p *ical.Prop) (time.Duration, bool) {
	if p == nil || (len(p.Value) != 5 && len(p.Value) != 7) {
		return 0, false
	}
	var n [3]int
	for i := range (len(p.Value) - 1) / 2 {
		a, b := p.Value[1+2*i], p.Value[2+2*i]
		if a < '0' || a > '9' || b < '0' || b > '9' {
			return 0, false
		}
		n[i] = int(a-'0')*10 + int(b-'0')
	}
	d := time.Duration(n[0])*time.Hour + time.Duration(n[1])*time.Minute + time.Duration(n[2])*time.Second
	switch p.Value[0] {
	case '+':
		return d, true
	case '-':
		return -d, true
	}
	return 0, false
}
