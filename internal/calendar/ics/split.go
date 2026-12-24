package ics

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// ErrNotSplittable means that a series cannot be divided at an occurrence
// without changing when it takes place.
var ErrNotSplittable = errors.New("the series cannot be divided here")

// Split divides a series at the occurrence with this key: before ends ahead of
// it, and after is a new series with this UID that begins with it. Together they
// take place exactly when the old one did, which is checked. before is empty if
// nothing would be left of it.
//
// There is no other way to change "this and all following": many programs ignore
// RANGE=THISANDFUTURE.
func Split(data, key, uid string, now time.Time, own Own) (before, after string, err error) {
	first, err := newEditor(data, now)
	if err != nil {
		return "", "", err
	}
	_, start, err := first.find(key)
	if err != nil {
		return "", "", err
	}
	if first.event == nil || !first.obj.canSplit(start) || first.series.Get("EXRULE") != nil {
		return "", "", ErrNotSplittable
	}
	second, err := newEditor(data, now)
	if err != nil {
		return "", "", err
	}
	if err := first.endBefore(start); err != nil {
		return "", "", err
	}
	if err := second.beginAt(start, uid); err != nil {
		return "", "", err
	}
	if before, err = first.result(); err != nil {
		return "", "", err
	}
	second.obj.UID = uid
	if after, err = second.result(); err != nil {
		return "", "", err
	}
	if !sameOccurrences(data, before, after, start) {
		return "", "", ErrNotSplittable
	}
	if left, err := Parse(before); err == nil && left.isEmpty() {
		return "", after, nil
	}
	// Whoever has accepted comes to the events before as well.
	before, err = restamp(data, before, now, own, true)
	return before, after, err
}

// CanSplit reports whether "this and all following" means something else at an
// occurrence than "this one" and "all of them".
func (o *Object) CanSplit(key string) bool {
	if len(o.events) != 1 {
		return false
	}
	x, ok := o.Find(key, time.UTC)
	if !ok {
		return false
	}
	start := x.start
	if x.Event.replaces != nil {
		start = o.events[0].inSeries(*x.Event.replaces)
	}
	return o.canSplit(start) && o.hasLater(start)
}

// Series returns the first occurrence as the series states it, also if it was
// changed on its own.
func (o *Object) Series(loc *time.Location) (Occurrence, bool) {
	if len(o.events) != 1 {
		return Occurrence{}, false
	}
	e := o.events[0]
	return Occurrence{Event: e, Key: e.start.key(), Start: e.start.at(loc), End: e.end(e.start, loc), AllDay: e.start.date, Repeats: e.repeats(), start: e.start}, true
}

func (o *Object) canSplit(start moment) bool {
	if len(o.events) != 1 {
		return false
	}
	e := o.events[0]
	return e.repeats() && (e.rule == nil || !e.rule.ignored) && !start.same(e.start)
}

// hasLater reports whether something comes after an occurrence. It gives up
// looking after some time and says yes then.
func (o *Object) hasLater(start moment) bool {
	e := o.events[0]
	for _, x := range o.changed {
		if e.inSeries(*x.replaces).wall.After(start.wall) {
			return true
		}
	}
	found := false
	b := &Budget{Steps: 10_000}
	e.starts(start.wall, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), b, func(m moment) bool {
		found = m.wall.After(start.wall) && !e.exceptions.has(m)
		return !found
	})
	return found || b.Exceeded
}

// ruleBefore returns the last date of the rule ahead of a start, and how many
// there are.
func (e *Event) ruleBefore(start moment) (last moment, n int, err error) {
	if e.rule == nil {
		return moment{}, 0, nil
	}
	next := e.rule.iterator()
	for range maxSteps {
		wall, ok := next()
		if !ok || !wall.Before(start.wall) {
			return last, n, nil
		}
		last, n = moment{wall, e.start.date, e.start.zone}, n+1
	}
	return last, n, ErrNotSplittable
}

// withLimit returns a rule with another end, or without one if limit is empty.
func withLimit(rule, limit string) string {
	parts := slices.DeleteFunc(strings.Split(strings.TrimSpace(rule), ";"), func(p string) bool {
		name, _, _ := strings.Cut(strings.ToUpper(strings.TrimSpace(p)), "=")
		return name == "COUNT" || name == "UNTIL" || name == ""
	})
	if limit != "" {
		parts = append(parts, limit)
	}
	return strings.Join(parts, ";")
}

func (e *editor) endBefore(start moment) error {
	last, n, err := e.event.ruleBefore(start)
	if err != nil {
		return err
	}
	if n == 0 {
		e.series.Remove(ical.PropRecurrenceRule)
	} else {
		e.series.Set(contentline.NewProp(ical.PropRecurrenceRule, withLimit(e.series.Value(ical.PropRecurrenceRule), "UNTIL="+last.key())))
	}
	return e.keepDates(func(m moment) bool { return m.wall.Before(start.wall) })
}

func (e *editor) beginAt(start moment, uid string) error {
	event := e.event
	_, n, err := event.ruleBefore(start)
	if err != nil {
		return err
	}
	if event.rule != nil && event.rule.opt.Count > 0 {
		if left := event.rule.opt.Count - n; left > 0 {
			e.series.Set(contentline.NewProp(ical.PropRecurrenceRule, withLimit(e.series.Value(ical.PropRecurrenceRule), "COUNT="+strconv.Itoa(left))))
		} else {
			e.series.Remove(ical.PropRecurrenceRule)
		}
	}
	if err := e.keepDates(func(m moment) bool { return !m.wall.Before(start.wall) }); err != nil {
		return err
	}
	one := *event
	one.start = start
	if e.series.Get(ical.PropDateTimeEnd) != nil {
		e.writeEnd(e.series, &one, one.endMoment())
	}
	e.series.Set(e.sameKind(ical.PropDateTimeStart, start))

	for _, c := range e.cal.Children(ical.CompEvent) {
		c.Set(contentline.NewProp(ical.PropUID, uid))
		c.Set(contentline.NewProp(ical.PropDateTimeStamp, stamp(e.now)))
		c.Set(contentline.NewProp(ical.PropCreated, stamp(e.now)))
		c.Set(contentline.NewProp(ical.PropLastModified, stamp(e.now)))
		c.Set(contentline.NewProp(ical.PropSequence, "0"))
		by, _ := organizer(c)
		eachAttendee(c, func(p *ical.Prop) *ical.Prop {
			return withParams(p, func(params ical.Params) {
				if by == "" || isAttendee(p, by) {
					delete(params, paramSent)
				} else {
					params.Set(paramSent, neverSent)
				}
				delete(params, paramAnswered) // to the old series
			})
		})
	}
	return nil
}

// keepDates leaves out added dates, exceptions and changed occurrences whose
// original start is not wanted.
func (e *editor) keepDates(wanted func(m moment) bool) error {
	zones := e.zones()
	var bad error
	var parts []contentline.Part
	for _, part := range e.series.Parts {
		p := part.Prop
		if p == nil || p.Name != ical.PropExceptionDates && p.Name != ical.PropRecurrenceDates {
			parts = append(parts, part)
			continue
		}
		var values []string
		all := strings.Split(p.Value, ",")
		for _, v := range all {
			m, err := parseMoment(v, p, zones)
			if err != nil {
				bad = ErrNotSplittable // a period, for example
				continue
			}
			if wanted(e.event.inSeries(m)) {
				values = append(values, v)
			}
		}
		if len(values) == len(all) {
			parts = append(parts, part)
		} else if len(values) > 0 {
			kept := *p
			kept.Value = strings.Join(values, ",")
			parts = append(parts, contentline.NewPart(&kept))
		}
	}
	e.series.Parts = parts
	gone := map[*contentline.Component]bool{}
	for _, x := range e.obj.changed {
		if !wanted(e.event.inSeries(*x.replaces)) {
			gone[e.components[x]] = true
		}
	}
	e.cal.Keep(func(p contentline.Part) bool { return p.Child == nil || !gone[p.Child] })
	return bad
}

// sameOccurrences compares the series with its two parts: some years around the
// place where it was divided, and the end.
func sameOccurrences(data, before, after string, start moment) bool {
	type one struct {
		key        string
		start, end int64
		allDay     bool
	}
	near := start.at(time.UTC)
	from, to := near.AddDate(-3, 0, 0), near.AddDate(6, 0, 0)
	read := func(texts ...string) (all []one, last time.Time, ok bool) {
		endless := false
		for _, text := range texts {
			obj, err := Parse(text)
			if err != nil {
				return nil, last, false
			}
			b := &Budget{Steps: 200_000, Occurrences: 20_000}
			for _, o := range obj.Expand(from, to, time.UTC, b) {
				all = append(all, one{o.Key, o.Start.Unix(), o.End.Unix(), o.AllDay})
			}
			if b.Exceeded {
				return nil, last, false
			}
			_, end := obj.Bounds()
			endless = endless || end.IsZero()
			if end.After(last) {
				last = end
			}
		}
		if endless {
			last = time.Time{}
		}
		slices.SortFunc(all, func(a, b one) int { return cmp.Or(strings.Compare(a.key, b.key), cmp.Compare(a.start, b.start)) })
		return all, last, true
	}
	old, oldEnd, ok1 := read(data)
	parts, newEnd, ok2 := read(before, after)
	// The end is that of the rule. It can lie a bit later than the last event.
	return ok1 && ok2 && slices.Equal(old, parts) && oldEnd.IsZero() == newEnd.IsZero() && oldEnd.Sub(newEnd).Abs() < 370*day
}
