package ics

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// fingerprint is what participants can see of an event, in short. It does not
// depend on how a server has rewritten the text.
type fingerprint struct{ timing, content, exceptions string }

func short(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:4])
}

func (e *Event) fingerprint() fingerprint {
	times := e.times(e.start)
	zone := ""
	if e.start.zone == nil {
		zone = "local"
	} else if e.repeats() {
		zone = times.TimeZone // decides about later occurrences
	}
	var rules, exceptions []string
	if e.replaces == nil { // a single occurrence can still have the lines of its series
		for _, name := range []string{ical.PropRecurrenceRule, ical.PropRecurrenceDates} {
			for _, p := range e.props.Values(name) {
				rules = append(rules, plainRule(name, p.Value))
			}
		}
		for key := range e.exceptions {
			exceptions = append(exceptions, key)
		}
	}
	slices.Sort(rules)
	slices.Sort(exceptions)
	return fingerprint{
		timing: short(append([]string{fmt.Sprint(e.start.date, e.start.at(time.UTC).Unix(), e.end(e.start, time.UTC).Unix()), zone}, rules...)...),
		content: short(e.Summary(), e.Location(), strings.TrimSpace(contentline.Clean(e.text(ical.PropDescription))), strings.TrimSpace(e.text(ical.PropURL)),
			strconv.FormatBool(e.Cancelled())),
		exceptions: short(exceptions...),
	}
}

func plainRule(name, value string) string {
	parts := strings.FieldsFunc(strings.ToUpper(value), func(r rune) bool { return r == ';' || r == ',' || r == ' ' })
	parts = slices.DeleteFunc(parts, func(s string) bool { return s == "INTERVAL=1" || strings.HasPrefix(s, "WKST=") })
	slices.Sort(parts)
	return name + strings.Join(parts, ";")
}

// restamp gives the changed parts of an event new versions, after comparing
// text with what the event was before. SEQUENCE rises with the time, the
// repetition, deleted occurrences, and if someone is removed (RFC 5546, 2.1.4).
// DTSTAMP also changes with the texts, and neither with what only concerns the
// user. For events of someone else they never change: they number the versions
// of the organizer, whose next one would look outdated. With sameAnswers, a new
// repetition does not make the answers outdated.
func restamp(before, text string, now time.Time, own Own, sameAnswers bool) (string, error) {
	old, err := newEditor(before, now)
	if err != nil {
		return "", err
	}
	e, err := newEditor(text, now)
	if err != nil {
		return "", err
	}
	foreign := false
	next, removed := max(old.lastSequence(), e.lastSequence())+1, false
	for _, c := range e.components {
		if c.Get(ical.PropOrganizer) != nil {
			addr, _ := organizer(c)
			foreign = foreign || !own.has(addr)
		}
	}
	for _, p := range old.people() {
		removed = removed || !slices.ContainsFunc(e.people(), func(q ical.Prop) bool { return isAttendee(&q, mailAddress(p.Value)) })
	}
	set := func(c *contentline.Component, sequence bool) {
		c.Set(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
		if sequence {
			c.Set(contentline.NewProp(ical.PropSequence, strconv.Itoa(next)))
		}
	}
	moved := false // the whole series
	if e.event != nil && old.event != nil {
		was, is := old.event.fingerprint(), e.event.fingerprint()
		moved = was.timing != is.timing
		if moved && !foreign && !sameAnswers {
			askAgain(e.series)
		}
		if was != is && !foreign {
			set(e.series, moved || was.exceptions != is.exceptions)
		}
		if e.series.String() != old.series.String() {
			modified(e.series, old.series, now)
		}
	}
	for _, x := range e.obj.changed {
		c := e.components[x]
		was, event, _ := old.counterpart(x)
		changed := event == nil || event.fingerprint() != x.fingerprint()
		if (changed || moved) && !foreign {
			again := event == nil || event.fingerprint().timing != x.fingerprint().timing
			if again {
				askAgain(c)
			}
			set(c, moved || again)
		}
		if was == nil || was.String() != c.String() {
			modified(c, c, now)
		}
	}
	if removed && !foreign {
		for _, c := range e.components {
			set(c, true)
		}
	}
	return e.result()
}

func (e *editor) lastSequence() (n int) {
	for _, c := range e.components {
		n = max(n, versionOf(c).sequence)
	}
	return min(n, 1<<30)
}

// askAgain drops the answers, but for the one of the organizer.
func askAgain(c *contentline.Component) {
	by, _ := organizer(c)
	eachAttendee(c, func(p *ical.Prop) *ical.Prop {
		if by == "" || isAttendee(p, by) {
			return p
		}
		return withParams(p, func(params ical.Params) {
			params.Set(ical.ParamParticipationStatus, "NEEDS-ACTION")
			params.Set("RSVP", "TRUE")
			delete(params, paramComment)
		})
	})
}

// eachAttendee replaces every participant with what change returns, or removes
// them if that is nil.
func eachAttendee(c *contentline.Component, change func(p *ical.Prop) *ical.Prop) {
	var parts []contentline.Part
	for _, part := range c.Parts {
		if part.Prop != nil && part.Prop.Name == ical.PropAttendee {
			p := change(part.Prop)
			if p == nil {
				continue
			}
			if p != part.Prop {
				part = contentline.NewPart(p)
			}
		}
		parts = append(parts, part)
	}
	c.Parts = parts
}

// people returns everyone who is invited to anything, once, without the
// organizer.
func (e *editor) people() (out []ical.Prop) {
	list := slices.Clone(e.obj.changed)
	if e.event != nil {
		list = append([]*Event{e.event}, list...)
	}
	seen := map[string]bool{}
	for _, x := range list {
		by := ""
		if p := x.props.Get(ical.PropOrganizer); p != nil {
			by = strings.ToLower(mailAddress(p.Value))
		}
		for _, p := range x.props.Values(ical.PropAttendee) {
			addr := strings.ToLower(mailAddress(p.Value))
			if addr != "" && addr != by && !seen[addr] {
				seen[addr] = true
				out = append(out, p)
			}
		}
	}
	return out
}
