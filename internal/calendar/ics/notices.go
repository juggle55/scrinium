package ics

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

type knowledgeState int

const (
	unknown knowledgeState = iota // another program has written the event
	never
	told
)

type knowledge struct {
	state    knowledgeState
	sequence int
	fingerprint
}

func (k knowledge) String() string {
	return fmt.Sprintf("%d-%s-%s-%s", k.sequence, k.timing, k.content, k.exceptions)
}

func readKnowledge(p *ical.Prop) (k knowledge) {
	value := p.Params.Get(paramSent)
	parts := strings.Split(value, "-")
	switch {
	case strings.EqualFold(value, neverSent):
		k.state = never
	case len(parts) == 4:
		k.state, k.fingerprint = told, fingerprint{parts[1], parts[2], parts[3]}
		k.sequence, _ = strconv.Atoi(parts[0])
	}
	return k
}

// knowledgeOf returns what a component says about one participant.
func knowledgeOf(c *contentline.Component, addr string) (k knowledge, invited bool) {
	if c == nil {
		return k, false
	}
	p := attendee(c, addr)
	if p == nil {
		return k, false
	}
	return readKnowledge(p), true
}

// NoticeKind is what a participant is told.
type NoticeKind string

const (
	NoticeInvite NoticeKind = "invite"
	NoticeUpdate NoticeKind = "update"
	NoticeCancel NoticeKind = "cancel"
)

// Notice is a message that a participant should get.
type Notice struct {
	Name string     `json:"name"`
	Addr string     `json:"addr"`
	Kind NoticeKind `json:"kind"`

	only []string // the occurrences it is about, by key. Without them, everything
}

// Single reports whether a notice is only about some occurrences of a series.
func (n Notice) Single() bool { return n.only != nil }

// Notices compares two versions of an event of the user with what participants
// know. after is empty if the event is deleted. Nobody is told about events that
// are over.
func Notices(before, after string, now time.Time) ([]Notice, error) {
	var old, e *editor
	var err error
	over := true
	for _, x := range []struct {
		text string
		into **editor
	}{{before, &old}, {after, &e}} {
		if x.text == "" {
			continue
		}
		if *x.into, err = newEditor(x.text, now); err != nil {
			return nil, err
		}
		_, last := (*x.into).obj.Bounds()
		over = over && !last.IsZero() && last.Before(now)
	}
	if over {
		return nil, nil
	}
	var out []Notice
	if e != nil {
		for _, p := range e.people() {
			if n, ok := e.notice(old, mailAddress(p.Value)); ok {
				n.Name = contentline.Line(p.Params.Get(ical.ParamCommonName))
				out = append(out, n)
			}
		}
	}
	if old != nil {
		for _, p := range old.people() {
			addr := mailAddress(p.Value)
			if (e == nil || !slices.ContainsFunc(e.people(), func(q ical.Prop) bool { return isAttendee(&q, addr) })) && !old.neverTold(addr) {
				out = append(out, Notice{Name: contentline.Line(p.Params.Get(ical.ParamCommonName)), Addr: addr, Kind: NoticeCancel})
			}
		}
	}
	return out, nil
}

func (e *editor) neverTold(addr string) bool {
	for _, c := range e.components {
		if k, invited := knowledgeOf(c, addr); invited && k.state != never {
			return false
		}
	}
	return true
}

// notice finds out what one participant has to be told about e. old is the
// version before, or nil.
func (e *editor) notice(old *editor, addr string) (Notice, bool) {
	all := Notice{Addr: addr, Kind: NoticeUpdate}
	if e.neverTold(addr) {
		all.Kind = NoticeInvite
		return all, true
	}
	var some []string
	for _, x := range e.obj.changed {
		k, invited := knowledgeOf(e.components[x], addr)
		if !invited {
			continue
		}
		is := x.fingerprint()
		switch k.state {
		case never:
			some = append(some, x.replaces.key())
		case told:
			if k.timing != is.timing || k.content != is.content {
				some = append(some, x.replaces.key())
			}
		case unknown:
			if old != nil {
				if _, was, _ := old.counterpart(x); was == nil || was.fingerprint() != is {
					some = append(some, x.replaces.key())
				}
			}
		}
	}
	k, invited := knowledgeOf(e.series, addr)
	if !invited {
		all.only = some
		return all, len(some) > 0
	}
	is := e.event.fingerprint()
	known := k.fingerprint
	switch {
	case k.state == never:
		return all, true
	case k.state == unknown && (old == nil || old.event == nil):
		return all, false
	case k.state == unknown:
		known = old.event.fingerprint()
	}
	switch {
	case known.timing != is.timing || known.content != is.content:
		return all, true
	case known.exceptions != is.exceptions:
		// Only deleted occurrences: a cancellation says it best.
		if keys := e.deletedSince(old); len(some) == 0 && len(keys) > 0 && known.exceptions == old.event.fingerprint().exceptions {
			return Notice{Addr: addr, Kind: NoticeCancel, only: keys}, true
		}
		return all, true
	}
	all.only = some
	return all, len(some) > 0
}

// deletedSince returns the occurrences that old still had, or nothing if there
// are other differences between the exceptions.
func (e *editor) deletedSince(old *editor) (keys []string) {
	if old == nil || old.event == nil || e.event == nil {
		return nil
	}
	for key := range old.event.exceptions {
		if _, still := e.event.exceptions[key]; !still {
			return nil
		}
	}
	for _, p := range e.event.props.Values(ical.PropExceptionDates) {
		for v := range strings.SplitSeq(p.Value, ",") {
			m, err := parseMoment(v, &p, e.zones())
			if err != nil {
				return nil
			}
			if m = e.event.inSeries(m); !old.event.exceptions.has(m) {
				keys = append(keys, m.key())
			}
		}
	}
	return keys
}

// Unsent counts the participants who do not know the event as it is. Events of
// other programs do not say, so they count as known.
func Unsent(data string, now time.Time) int {
	e, err := newEditor(data, now)
	if err != nil {
		return 0
	}
	if _, last := e.obj.Bounds(); !last.IsZero() && last.Before(now) {
		return 0
	}
	n := 0
	for _, p := range e.people() {
		if _, ok := e.notice(nil, mailAddress(p.Value)); ok {
			n++
		}
	}
	return n
}

// Everyone returns an update for all participants, whatever they know.
func Everyone(data string) ([]Notice, error) {
	e, err := newEditor(data, time.Time{})
	if err != nil {
		return nil, err
	}
	var out []Notice
	for _, p := range e.people() {
		n := Notice{Name: contentline.Line(p.Params.Get(ical.ParamCommonName)), Addr: mailAddress(p.Value), Kind: NoticeUpdate}
		if e.neverTold(n.Addr) {
			n.Kind = NoticeInvite
		}
		out = append(out, n)
	}
	return out, nil
}

// Sent returns the event with the note that everyone in notices knows it now.
func Sent(data string, notices []Notice, now time.Time) (string, error) {
	e, err := newEditor(data, now)
	if err != nil {
		return "", err
	}
	for event, c := range e.components {
		k := knowledge{state: told, sequence: versionOf(c).sequence, fingerprint: event.fingerprint()}
		done := false
		eachAttendee(c, func(p *ical.Prop) *ical.Prop {
			if !slices.ContainsFunc(notices, func(n Notice) bool { return isAttendee(p, n.Addr) }) {
				return p
			}
			done = true
			return withParams(p, func(params ical.Params) { params.Set(paramSent, k.String()) })
		})
		if done {
			modified(c, c, now)
		}
	}
	return e.result()
}

// keepKnowledge says in a new exception of the series what participants know
// about it: whoever knows the series, knows this occurrence.
func keepKnowledge(c *contentline.Component, series, one *Event) {
	was, is := series.fingerprint(), one.fingerprint()
	eachAttendee(c, func(p *ical.Prop) *ical.Prop {
		k := readKnowledge(p)
		if k.state != told || k.timing != was.timing || k.content != was.content {
			return p
		}
		k.fingerprint = is
		return withParams(p, func(params ical.Params) { params.Set(paramSent, k.String()) })
	})
}
