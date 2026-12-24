package ics

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// The user's own invitations. What every participant knows is written next to
// their name in the event itself, because that is the only place which outlives
// the copy: X-SCRINIUM-SENT is what they were told last, X-SCRINIUM-ANSWERED the
// version of their last answer. Neither is ever sent.

const (
	paramSent     = "X-SCRINIUM-SENT"
	paramAnswered = "X-SCRINIUM-ANSWERED"
	paramComment  = "X-SCRINIUM-COMMENT"

	neverSent = "NO"

	// MaxAttendees keeps a slip from sending hundreds of mails.
	MaxAttendees = 100
)

// Own tells which addresses belong to the user. Nil means none.
type Own func(addr string) bool

func (o Own) has(addr string) bool { return o != nil && addr != "" && o(addr) }

// Participant is someone to invite, as the form has them.
type Participant struct {
	Name     string `json:"name"`
	Addr     string `json:"addr"`
	Optional bool   `json:"optional"`
}

// --- versions --------------------------------------------------------------------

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

// --- participants ------------------------------------------------------------------

// setPeople makes the participants equal to list, in the series and in all
// occurrences that differ from it. by is the organizer of a new invitation.
func (e *editor) setPeople(list []Participant, by *Participant) error {
	if len(list) > MaxAttendees {
		return invalid.New(phrase.TooManyParticipants.Say(strconv.Itoa(MaxAttendees)))
	}
	known := slices.ContainsFunc(e.people(), func(p ical.Prop) bool { return readKnowledge(&p).state != never })
	for _, c := range e.cal.Children(ical.CompEvent) {
		if err := setPeople(c, list, by, known); err != nil {
			return err
		}
	}
	return nil
}

func setPeople(c *contentline.Component, list []Participant, by *Participant, known bool) error {
	organizedBy, _ := organizer(c)
	if by != nil && organizedBy != "" && !known && !strings.EqualFold(by.Addr, organizedBy) {
		// Nobody knows of it yet, so it can still be someone else.
		eachAttendee(c, func(p *ical.Prop) *ical.Prop {
			if isAttendee(p, organizedBy) {
				return nil
			}
			return p
		})
		c.Remove(ical.PropOrganizer)
		organizedBy = ""
	}
	if len(list) == 0 {
		c.Remove(ical.PropOrganizer, ical.PropAttendee) // nobody but the user is left
		return nil
	}
	if c.Get(ical.PropOrganizer) == nil {
		if by == nil {
			return invalid.New(phrase.NoSender.Say())
		}
		p := contentline.NewProp(ical.PropOrganizer, "mailto:"+by.Addr)
		p.Params.Set(paramAgent, "CLIENT")
		me := contentline.NewProp(ical.PropAttendee, "mailto:"+by.Addr)
		me.Params.Set(ical.ParamParticipationStatus, "ACCEPTED")
		me.Params.Set(ical.ParamRole, "CHAIR")
		if by.Name != "" {
			p.Params.Set(ical.ParamCommonName, quotable(by.Name))
			me.Params.Set(ical.ParamCommonName, quotable(by.Name))
		}
		c.Add(p)
		if attendee(c, by.Addr) == nil {
			c.Add(me)
		}
		organizedBy = by.Addr
	}
	role := func(x Participant) string {
		if x.Optional {
			return "OPT-PARTICIPANT"
		}
		return "REQ-PARTICIPANT"
	}
	eachAttendee(c, func(p *ical.Prop) *ical.Prop {
		if isAttendee(p, organizedBy) || mailAddress(p.Value) == "" { // a room, for example
			return p
		}
		i := slices.IndexFunc(list, func(x Participant) bool { return isAttendee(p, x.Addr) })
		if i < 0 {
			return nil
		}
		if strings.EqualFold(p.Params.Get(ical.ParamRole), "OPT-PARTICIPANT") == list[i].Optional {
			return p
		}
		return withParams(p, func(params ical.Params) { params.Set(ical.ParamRole, role(list[i])) })
	})
	for _, x := range list {
		if attendee(c, x.Addr) != nil {
			continue
		}
		p := contentline.NewProp(ical.PropAttendee, "mailto:"+x.Addr)
		if x.Name != "" {
			p.Params.Set(ical.ParamCommonName, quotable(x.Name))
		}
		p.Params.Set(ical.ParamRole, role(x))
		p.Params.Set(ical.ParamParticipationStatus, "NEEDS-ACTION")
		p.Params.Set("RSVP", "TRUE")
		p.Params.Set(paramAgent, "CLIENT")
		p.Params.Set(paramSent, neverSent)
		c.Add(p)
	}
	return nil
}

// quotable leaves out what a parameter cannot contain (RFC 5545, 3.2).
func quotable(s string) string { return strings.ReplaceAll(contentline.Line(s), `"`, "'") }

// --- who knows what ----------------------------------------------------------------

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

// --- messages ----------------------------------------------------------------------

// Message writes what a participant gets. before and after are the versions that
// Notices has compared, after the note of Sent.
func (n Notice) Message(before, after string, now time.Time) (method, text string, err error) {
	source := after
	if n.Kind == NoticeCancel && n.only == nil {
		source = before // it says who and what is cancelled
	}
	e, err := newEditor(source, now)
	if err != nil {
		return "", "", err
	}
	method = "REQUEST"
	if n.Kind == NoticeCancel {
		method = "CANCEL"
	}
	cal := &contentline.Component{Name: ical.CompCalendar}
	cal.Add(contentline.NewProp(ical.PropVersion, "2.0"))
	cal.Add(contentline.NewProp(ical.PropProductID, "-//Scrinium//Scrinium//EN"))
	cal.Add(contentline.NewProp(propMethod, method))

	var about []*Event
	sequence := 0
	switch {
	case n.Kind != NoticeCancel && n.only != nil:
		for _, x := range e.obj.changed {
			if slices.Contains(n.only, x.replaces.key()) {
				about = append(about, x)
			}
		}
	case n.Kind != NoticeCancel:
		about = append(slices.Clone(e.obj.events), e.obj.changed...)
	case n.only != nil:
		sequence = e.lastSequence()
	default:
		if about = e.obj.events; len(about) == 0 {
			about = e.obj.changed
		}
		sequence = e.lastSequence() + 1
		if after != "" {
			now, err := newEditor(after, now)
			if err != nil {
				return "", "", err
			}
			sequence = max(sequence, now.lastSequence())
		}
	}
	add := func(c *contentline.Component) { cal.Parts = append(cal.Parts, contentline.Part{Child: c}) }
	for _, event := range about {
		c := public(e.components[event], now)
		if n.Kind == NoticeCancel {
			c.Remove(ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropStatus, ical.PropDescription, ical.PropURL)
			c.Set(contentline.NewProp(ical.PropSequence, strconv.Itoa(sequence)))
			if after == "" {
				c.Set(contentline.NewProp(ical.PropStatus, "CANCELLED"))
			} else {
				// It goes on without this one, and only they may leave it.
				eachAttendee(c, func(p *ical.Prop) *ical.Prop {
					if isAttendee(p, n.Addr) {
						return p
					}
					return nil
				})
			}
		}
		add(c)
	}
	if n.Kind == NoticeCancel {
		for _, key := range n.only {
			m, err := momentOf(key, e.event)
			if err != nil {
				return "", "", err
			}
			c := public(e.series, now)
			c.Remove(ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropDescription, ical.PropURL, ical.PropDuration, ical.PropDateTimeEnd)
			c.Set(e.sameKind(ical.PropDateTimeStart, m))
			c.Add(e.sameKind(ical.PropRecurrenceID, m))
			c.Set(contentline.NewProp(ical.PropSequence, strconv.Itoa(sequence)))
			c.Set(contentline.NewProp(ical.PropStatus, "CANCELLED"))
			add(c)
		}
	}
	used := map[string]bool{}
	for _, c := range cal.Children(ical.CompEvent) {
		for _, p := range c.Parts {
			if p.Prop != nil {
				used[p.Prop.Params.Get(ical.ParamTimezoneID)] = true
			}
		}
	}
	for _, z := range e.cal.Children(ical.CompTimezone) {
		if used[z.Value(ical.PropTimezoneID)] {
			cal.Parts = slices.Insert(cal.Parts, firstChild(cal), contentline.Part{Child: z.Clone()})
		}
	}
	if err := (&editor{cal: cal, now: now}).addZones(); err != nil {
		return "", "", err
	}
	text = cal.String()
	if _, err := ReadInvitation(text, method); err != nil {
		return "", "", err
	}
	return method, text, nil
}

// momentOf returns the start of an occurrence by its key.
func momentOf(key string, series *Event) (moment, error) {
	m, err := parseMoment(key, ical.NewProp(ical.PropDateTimeStart), newZones(&ical.Calendar{Component: &ical.Component{}}))
	if err != nil {
		return m, err
	}
	return series.inSeries(m), nil
}

// publicProps is everything that others get to see. A list of what is allowed
// cannot forget something private.
var publicProps = []string{ical.PropUID, ical.PropRecurrenceID, ical.PropSequence, ical.PropDateTimeStart, ical.PropDateTimeEnd, ical.PropDuration,
	ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropSummary, ical.PropLocation, ical.PropDescription, ical.PropURL,
	ical.PropStatus, ical.PropOrganizer, ical.PropAttendee}

var publicPeople = []string{ical.ParamCommonName, "CUTYPE", ical.ParamRole, ical.ParamParticipationStatus, "RSVP", "MEMBER", "DELEGATED-FROM", "DELEGATED-TO"}

func public(c *contentline.Component, now time.Time) *contentline.Component {
	out := &contentline.Component{Name: ical.CompEvent}
	for _, part := range c.Parts {
		if part.Prop == nil || !slices.Contains(publicProps, part.Prop.Name) {
			continue
		}
		p := part.Prop
		if p.Name == ical.PropOrganizer || p.Name == ical.PropAttendee {
			p = withParams(p, func(params ical.Params) {
				maps.DeleteFunc(params, func(name string, _ []string) bool { return !slices.Contains(publicPeople, name) })
			})
		}
		out.Add(p)
	}
	out.Add(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
	if out.Get(ical.PropSequence) == nil {
		out.Add(contentline.NewProp(ical.PropSequence, "0"))
	}
	return out
}

// --- answers -----------------------------------------------------------------------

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
	about := i.obj.events
	if len(about) == 0 {
		about = i.obj.changed
	}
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
					params.Set(paramComment, quotable(shorten(comment, 300)))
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

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
