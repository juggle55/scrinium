package ics

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/quote"
)

// Answerer is who has sent an answer, as it names them.
func (i *Invitation) Answerer() (Person, bool) {
	c, _ := i.main()
	for _, p := range c.Parts {
		if p.Prop != nil && p.Prop.Name == ical.PropAttendee && mailAddress(p.Prop.Value) != "" {
			return toPerson(p.Prop), true
		}
	}
	return Person{}, false
}

// readAnswered returns the version of the last answer of a participant, and a
// short form of the address it came from.
func readAnswered(p *ical.Prop) (v version, from string, ok bool) {
	parts := strings.Split(p.Params.Get(paramAnswered), "/")
	if len(parts) != 3 {
		return v, "", false
	}
	v.stamp = parts[1]
	v.sequence, _ = strconv.Atoi(parts[0])
	return v, parts[2], true
}

// EnteredFor returns the participant for whom the user has entered this answer
// before, although it came from another address.
func (i *Invitation) EnteredFor(stored string) string {
	e, err := newEditor(stored, time.Time{})
	who, ok := i.Answerer()
	if err != nil || !ok {
		return ""
	}
	message, event := i.main()
	c, _, _ := e.counterpart(event)
	if c == nil {
		return ""
	}
	for _, part := range c.Parts {
		if part.Prop == nil || part.Prop.Name != ical.PropAttendee {
			continue
		}
		if v, from, ok := readAnswered(part.Prop); ok && from == short(strings.ToLower(who.Addr)) && v.stamp == versionOf(message).stamp {
			return mailAddress(part.Prop.Value)
		}
	}
	return ""
}

// CompareAnswer compares an answer with the stored event. addr is the
// participant that it counts for.
func (i *Invitation) CompareAnswer(stored, addr string) (State, error) {
	e, err := newEditor(stored, time.Time{})
	if err != nil {
		return "", err
	}
	message, event := i.main()
	c, found, _ := e.counterpart(event)
	if found == nil {
		return StateOutdated, nil // about an occurrence that is no more
	}
	at := c
	if at == nil {
		at = e.series
	}
	p := attendee(at, addr)
	if p == nil {
		return StateNew, nil // not invited
	}
	v := versionOf(message)
	hasSequence := message.Get(ical.PropSequence) != nil
	// The time has changed since the version that is answered here.
	k := readKnowledge(p)
	switch {
	case !hasSequence:
	case k.state == told && c != nil && (v.sequence < k.sequence || k.timing != found.fingerprint().timing):
		return StateOutdated, nil
	case k.state == told && c == nil && (v.sequence < k.sequence || k.timing != e.event.fingerprint().timing):
		return StateOutdated, nil
	case k.state != told && v.sequence < versionOf(at).sequence:
		return StateOutdated, nil
	}
	if c == nil {
		return StateNewer, nil
	}
	was, _, ok := readAnswered(p)
	if !ok {
		return StateNewer, nil
	}
	if !hasSequence {
		v.sequence = was.sequence
	}
	switch d := v.compare(was); {
	case d == 0:
		return StateSame, nil
	case d < 0:
		return StateOutdated, nil
	}
	return StateNewer, nil
}

// Enter writes an answer into the stored event. Someone who was not invited is
// added.
func (i *Invitation) Enter(stored, addr string, now time.Time) (string, error) {
	e, err := newEditor(stored, now)
	if err != nil {
		return "", err
	}
	who, ok := i.Answerer()
	if !ok || addr == "" {
		return "", ErrNoInvitation
	}
	about := i.obj.whole()
	enter := func(c, message *contentline.Component) {
		v := versionOf(message)
		if p := attendee(c, addr); p != nil {
			// An occurrence may have a newer one of its own.
			if was, _, ok := readAnswered(p); ok && message.Get(ical.PropSequence) != nil && v.compare(was) < 0 {
				return
			}
		} else {
			p := contentline.NewProp(ical.PropAttendee, "mailto:"+addr)
			if who.Name != "" {
				p.Params.Set(ical.ParamCommonName, quotable(who.Name))
			}
			p.Params.Set(paramAgent, "CLIENT")
			p.Params.Set(paramSent, neverSent)
			c.Add(p)
		}
		comment := contentline.Line(contentline.Unescape(message.Value(ical.PropComment)))
		eachAttendee(c, func(p *ical.Prop) *ical.Prop {
			if !isAttendee(p, addr) {
				return p
			}
			return withParams(p, func(params ical.Params) {
				params.Set(ical.ParamParticipationStatus, strings.ToUpper(who.Status))
				params.Set(paramAnswered, fmt.Sprintf("%d/%s/%s", v.sequence, v.stamp, short(strings.ToLower(who.Addr))))
				delete(params, "RSVP")
				delete(params, paramComment)
				if comment != "" {
					params.Set(paramComment, quotable(quote.Shorten(comment, 300)))
				}
			})
		})
		modified(c, c, now)
	}
	for _, event := range about {
		message := i.components[event]
		if event.replaces == nil {
			for _, c := range e.components { // the answer is for all of them
				enter(c, message)
			}
			continue
		}
		c, found, key := e.counterpart(event)
		if found == nil {
			return "", ErrNoOccurrence
		}
		if c == nil {
			if c, _, err = e.occurrence(key); err != nil {
				return "", err
			}
		}
		enter(c, message)
	}
	return e.result()
}
