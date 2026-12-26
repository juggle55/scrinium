package ics

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// Invitations are calendar objects with a method, sent by mail (iTIP, RFC 5546).
// Everything here only looks at texts. Who may change what is up to the caller.

// Method is what a message wants.
type Method string

const (
	MethodRequest Method = "request" // an invitation or a change
	MethodCancel  Method = "cancel"
	MethodReply   Method = "reply"
	MethodCounter Method = "counter" // a participant proposes another time
	MethodOther   Method = "other"   // nothing that Scrinium can do something with
)

// ErrNoInvitation means that a text is not a valid message about an event.
var ErrNoInvitation = errors.New("not an invitation that can be read")

const (
	propMethod = "METHOD"
	paramAgent = "SCHEDULE-AGENT"
	paramRange = "RANGE"
)

// Invitation is a message about an event, a series or some occurrences.
type Invitation struct {
	Method Method
	// NoTime means that the message does not say when the event takes place.
	NoTime bool

	*editor
}

// ReadInvitation reads a message. method is the one in the header of the mail,
// which has to be the same as in the text.
func ReadInvitation(data, method string) (*Invitation, error) {
	if len(data) > maxSize {
		return nil, ErrNoInvitation
	}
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil || method == "" || !strings.EqualFold(strings.TrimSpace(cal.Value(propMethod)), strings.TrimSpace(method)) {
		return nil, ErrNoInvitation
	}
	i := &Invitation{Method: Method(strings.ToLower(strings.TrimSpace(method)))}
	for _, c := range cal.Children(ical.CompEvent) {
		if c.Get(ical.PropDateTimeStart) == nil { // only a request needs it
			start := contentline.NewProp(ical.PropDateTimeStart, "19700101T000000Z")
			if id := c.Get(ical.PropRecurrenceID); id != nil {
				start.Value = id.Value
				start.Params = maps.Clone(id.Params)
				delete(start.Params, paramRange)
			}
			c.Add(start)
			i.NoTime = true
		}
		if id := c.Get(ical.PropRecurrenceID); id != nil && id.Params.Get(paramRange) != "" {
			i.Method = MethodOther // "this and all following" exists in no calendar
		}
	}
	if i.editor, err = newEditor(cal.String(), time.Time{}); err != nil || i.obj.UID == "" {
		return nil, ErrNoInvitation
	}
	switch {
	case i.Method != MethodRequest && i.Method != MethodCancel && i.Method != MethodReply && i.Method != MethodCounter,
		i.Method == MethodRequest && i.NoTime:
		i.Method = MethodOther
	}
	return i, nil
}

// UID identifies the event.
func (i *Invitation) UID() string { return i.obj.UID }

// Object is the event as the message describes it.
func (i *Invitation) Object() *Object { return i.obj }

// Count is how many events the object describes.
func (o *Object) Count() int { return len(o.events) + len(o.changed) }

// Whole reports whether the message is about the event or the whole series, and
// not only about single occurrences.
func (i *Invitation) Whole() bool { return i.series != nil }

// main is the component that stands for the message.
func (i *Invitation) main() (*contentline.Component, *Event) {
	if i.series != nil {
		return i.series, i.event
	}
	first := i.obj.changed[0]
	return i.components[first], first
}

// Comment is what someone has added to an answer.
func (i *Invitation) Comment() string {
	c, _ := i.main()
	return contentline.Clean(contentline.Unescape(c.Value(ical.PropComment)))
}

// Organizer returns the address of the organizer and of who acts for them. Both
// can be empty.
func (i *Invitation) Organizer() (addr, sentBy string) {
	c, _ := i.main()
	return organizer(c)
}

func organizer(c *contentline.Component) (addr, sentBy string) {
	p := c.Get(ical.PropOrganizer)
	if p == nil {
		return "", ""
	}
	return mailAddress(p.Value), mailAddress(p.Params.Get("SENT-BY"))
}

// OrganizerOf does the same for a stored event.
func OrganizerOf(data string) (addr, sentBy string) {
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil {
		return "", ""
	}
	for _, c := range cal.Children(ical.CompEvent) {
		if addr, sentBy = organizer(c); addr != "" {
			return addr, sentBy
		}
	}
	return "", ""
}

// Organizer returns the address of the organizer, or nothing.
func (o *Object) Organizer() string {
	for _, e := range slices.Concat(o.events, o.changed) {
		if p := e.props.Get(ical.PropOrganizer); p != nil {
			if addr := mailAddress(p.Value); addr != "" {
				return addr
			}
		}
	}
	return ""
}

func mailAddress(value string) string {
	value = strings.Trim(strings.TrimSpace(value), `"`)
	if len(value) > 7 && strings.EqualFold(value[:7], "mailto:") {
		return contentline.Line(value[7:])
	}
	return ""
}

// Concerns reports whether a cancellation is meant for the user. If only some
// participants are removed, the message names them, and the event goes on.
func (i *Invitation) Concerns(me string) bool {
	c, event := i.main()
	if event.Cancelled() {
		return true
	}
	people := 0
	for _, p := range c.Parts {
		if p.Prop != nil && p.Prop.Name == ical.PropAttendee {
			if people++; isAttendee(p.Prop, me) {
				return true
			}
		}
	}
	return people == 0
}

// --- comparing -------------------------------------------------------------------

// State is what a message is compared to the calendar.
type State string

const (
	StateNew      State = "new"      // not in the calendar
	StateSame     State = "same"     // this version is in the calendar
	StateNewer    State = "newer"    // changes what is in the calendar
	StateOutdated State = "outdated" // the calendar has a newer version
)

// Difference is what a request changes in a stored event.
type Difference struct {
	State State
	// Time and Repeat ask for another answer, the others do not.
	Time, Repeat, Title, Location, Description bool
	// Dropped counts occurrences that were changed on their own and are lost,
	// because the organizer has moved the series.
	Dropped int
	// Key names the stored occurrence. It is empty for an event or a series.
	Key string
}

// Rescheduled means that an earlier answer does not count any more.
func (d Difference) Rescheduled() bool { return d.Time || d.Repeat }

// version orders messages about the same event (RFC 5546, 2.1.5).
type version struct {
	sequence int
	stamp    string
}

func versionOf(c *contentline.Component) (v version) {
	fmt.Sscanf(strings.TrimSpace(c.Value(ical.PropSequence)), "%d", &v.sequence) //nolint:errcheck // 0 then
	stamp := strings.TrimSpace(c.Value(ical.PropDateTimeStamp))
	if _, err := time.Parse(wallFormat+"Z", stamp); err == nil {
		v.stamp = stamp
	}
	return v
}

func (v version) compare(w version) int {
	if v.sequence != w.sequence || v.stamp == "" || w.stamp == "" {
		return v.sequence - w.sequence
	}
	return strings.Compare(v.stamp, w.stamp)
}

// counterpart finds in e what a component of a message is about. For an
// occurrence that does not differ from its series yet, c is nil and event has
// its times.
func (e *editor) counterpart(event *Event) (c *contentline.Component, found *Event, key string) {
	if event.replaces == nil {
		return e.series, e.event, ""
	}
	for _, x := range e.obj.changed {
		same := matcher{}
		if e.event != nil {
			same.add(e.event.inSeries(*x.replaces), e.event.start, nil)
			if same.has(e.event.inSeries(*event.replaces)) {
				return e.components[x], x, x.replaces.key()
			}
			continue
		}
		if same.add(*x.replaces, *event.replaces, nil); same.has(*event.replaces) {
			return e.components[x], x, x.replaces.key()
		}
	}
	if e.event == nil {
		return nil, nil, ""
	}
	o, ok := e.obj.Find(e.event.inSeries(*event.replaces).key(), time.UTC)
	if !ok {
		return nil, nil, ""
	}
	one := *o.Event
	one.start, one.replaces, one.rule, one.extra = o.start, &o.start, nil, nil
	return nil, &one, o.Key
}

// Compare compares a message with the stored event, or with nothing.
func (i *Invitation) Compare(stored string) (Difference, error) {
	if stored == "" {
		return Difference{State: StateNew}, nil
	}
	e, err := newEditor(stored, time.Time{})
	if err != nil {
		return Difference{}, err
	}
	message, event := i.main()
	c, old, key := e.counterpart(event)
	d := Difference{State: StateNew, Key: key}
	if old == nil {
		return d, nil
	}
	if c != nil {
		switch n := versionOf(message).compare(versionOf(c)); {
		case n < 0:
			d.State = StateOutdated
		case n == 0:
			d.State = StateSame
		default:
			d.State = StateNewer
		}
	} else if d.State = StateNewer; versionOf(message).compare(versionOf(e.series)) < 0 {
		d.State = StateOutdated
	}
	d.Time = !event.sameTimes(old)
	d.Repeat = i.series != nil && ruleOf(i.series) != ruleOf(e.series)
	d.Title, d.Location = event.Summary() != old.Summary(), event.Location() != old.Location()
	description := func(e *Event) string { return strings.TrimSpace(contentline.Clean(e.text(ical.PropDescription))) }
	d.Description = description(event) != description(old)
	if i.series != nil && d.Rescheduled() {
		for _, x := range e.obj.changed {
			if c, _, _ := i.counterpart(x); c == nil {
				d.Dropped++
			}
		}
	}
	return d, nil
}

func (e *Event) sameTimes(other *Event) bool {
	if e.start.date != other.start.date || e.days != other.days || e.length != other.length {
		return e.start.date == other.start.date && e.start.at(time.UTC).Equal(other.start.at(time.UTC)) &&
			e.end(e.start, time.UTC).Equal(other.end(other.start, time.UTC))
	}
	return e.start.at(time.UTC).Equal(other.start.at(time.UTC)) && (e.start.zone == nil) == (other.start.zone == nil)
}

// ruleOf is everything that decides when a series repeats, but for exceptions.
func ruleOf(c *contentline.Component) string {
	var out []string
	for _, p := range c.Parts {
		if p.Prop != nil && (p.Prop.Name == ical.PropRecurrenceRule || p.Prop.Name == ical.PropRecurrenceDates) {
			out = append(out, plainRule(p.Prop.Name, p.Prop.Value))
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

// --- storing ---------------------------------------------------------------------

// Merge returns the event to store after a request. status is the answer of the
// user, whose address is me. Without a status, the earlier answer stays.
func (i *Invitation) Merge(stored, me, status string, now time.Time) (string, error) {
	var old *editor
	if stored != "" {
		var err error
		if old, err = newEditor(stored, now); err != nil {
			return "", err
		}
	}
	d, err := i.Compare(stored)
	if err != nil {
		return "", err
	}
	events := append(slices.Clone(i.obj.events), i.obj.changed...)
	fresh := map[*Event]*contentline.Component{}
	for _, event := range events {
		c := i.components[event].Clone()
		var before *contentline.Component
		if old != nil {
			if before, _, _ = old.counterpart(event); before == nil && event.replaces != nil {
				before = old.series
			}
		}
		keepOwn(c, before)
		if answer := status; answer != "" || before != nil {
			if answer == "" {
				answer = answerIn(before, me)
			}
			setAnswer(c, me, answer)
		}
		prepare(c, before, now)
		fresh[event] = c
	}

	out := &editor{obj: &Object{UID: i.obj.UID}, now: now}
	switch {
	case i.series != nil || old == nil:
		// The message has everything, but for occurrences it does not mention.
		out.cal = i.cal.Clone()
		out.cal.Remove(propMethod)
		out.cal.Keep(func(p contentline.Part) bool { return p.Child == nil || p.Child.Name != ical.CompEvent })
		for _, event := range events {
			out.cal.Parts = append(out.cal.Parts, contentline.Part{Child: fresh[event]})
		}
		if old == nil || (i.series != nil && d.Rescheduled() && old.series != nil) {
			break
		}
		if old.series != nil {
			keepExceptions(fresh[i.event], i.event, old.event, old.series)
		}
		for _, x := range old.obj.changed {
			if c, _, _ := i.counterpart(x); c == nil {
				out.cal.Parts = append(out.cal.Parts, contentline.Part{Child: old.components[x]})
			}
		}
		addZonesOf(out.cal, old.cal)
	default:
		out.cal = old.cal
		out.cal.Remove(propMethod)
		for _, event := range events {
			before, _, _ := old.counterpart(event)
			replaced := false
			for at, p := range out.cal.Parts {
				if before != nil && p.Child == before {
					out.cal.Parts[at].Child, replaced = fresh[event], true
				}
			}
			if !replaced {
				out.cal.Parts = append(out.cal.Parts, contentline.Part{Child: fresh[event]})
			}
		}
		addZonesOf(out.cal, i.cal)
	}
	return out.result()
}

// keepOwn takes over what the user has added to the version before.
func keepOwn(c, before *contentline.Component) {
	c.Keep(func(p contentline.Part) bool {
		if p.Child == nil || p.Child.Name != ical.CompAlarm {
			return true
		}
		// Others can choose a reminder, but not that a program sends a mail or
		// loads a sound.
		return before == nil && strings.EqualFold(strings.TrimSpace(p.Child.Value(ical.PropAction)), "DISPLAY")
	})
	if before == nil {
		return
	}
	private := []string{ical.PropCategories, "COLOR"}
	c.Remove(private...)
	for _, p := range before.Parts {
		if p.Prop != nil && slices.Contains(private, p.Prop.Name) {
			c.Add(p.Prop)
		}
		if p.Child != nil && p.Child.Name == ical.CompAlarm {
			c.Parts = append(c.Parts, contentline.Part{Child: p.Child.Clone()})
		}
	}
}

// keepExceptions takes over which occurrences the user has deleted.
func keepExceptions(c *contentline.Component, event, before *Event, old *contentline.Component) {
	for _, p := range old.Parts {
		if p.Prop == nil || p.Prop.Name != ical.PropExceptionDates {
			continue
		}
		for value := range strings.SplitSeq(p.Prop.Value, ",") {
			one := &ical.Prop{Name: p.Prop.Name, Params: maps.Clone(p.Prop.Params), Value: value}
			m, err := parseMoment(value, one, newZones(&ical.Calendar{Component: &ical.Component{}}))
			if err != nil {
				continue
			}
			if one.Params.Get(ical.ParamTimezoneID) != "" { // that of the series, or it would not match either
				m.zone = before.start.zone
			}
			if !event.exceptions.has(event.inSeries(m)) {
				c.Add(one)
			}
		}
	}
}

func addZonesOf(cal, from *contentline.Component) {
	defined := map[string]bool{}
	for _, z := range cal.Children(ical.CompTimezone) {
		defined[z.Value(ical.PropTimezoneID)] = true
	}
	for _, z := range from.Children(ical.CompTimezone) {
		if id := z.Value(ical.PropTimezoneID); !defined[id] {
			defined[id] = true
			cal.Parts = slices.Insert(cal.Parts, firstChild(cal), contentline.Part{Child: z.Clone()})
		}
	}
}

func firstChild(cal *contentline.Component) int {
	if at := slices.IndexFunc(cal.Parts, func(p contentline.Part) bool { return p.Child != nil }); at >= 0 {
		return at
	}
	return len(cal.Parts)
}

// prepare marks a component as handled by Scrinium, and as changed after the
// version before. DTSTAMP and SEQUENCE belong to the organizer.
func prepare(c, before *contentline.Component, now time.Time) {
	if p := c.Get(ical.PropOrganizer); p != nil {
		p = withParams(p, func(params ical.Params) { params.Set(paramAgent, "CLIENT") })
		c.Set(p)
	}
	if before == nil {
		before = c
	}
	modified(c, before, now)
}

// modified sets a later LAST-MODIFIED than before, also within a second.
func modified(c, before *contentline.Component, now time.Time) {
	now = now.UTC().Truncate(time.Second)
	if t, err := time.Parse(wallFormat+"Z", strings.TrimSpace(before.Value(ical.PropLastModified))); err == nil && !now.After(t) {
		now = t.Add(time.Second)
	}
	c.Set(contentline.NewProp(ical.PropLastModified, stamp(now)))
}

func withParams(p *ical.Prop, change func(ical.Params)) *ical.Prop {
	out := &ical.Prop{Name: p.Name, Params: maps.Clone(p.Params), Value: p.Value}
	if out.Params == nil {
		out.Params = ical.Params{}
	}
	change(out.Params)
	return out
}

func isAttendee(p *ical.Prop, addr string) bool {
	return addr != "" && strings.EqualFold(mailAddress(p.Value), addr)
}

func attendee(c *contentline.Component, addr string) *ical.Prop {
	for _, p := range c.Parts {
		if p.Prop != nil && p.Prop.Name == ical.PropAttendee && isAttendee(p.Prop, addr) {
			return p.Prop
		}
	}
	return nil
}

func answerIn(c *contentline.Component, addr string) string {
	if p := attendee(c, addr); p != nil {
		return p.Params.Get(ical.ParamParticipationStatus)
	}
	return ""
}

// setAnswer writes the answer of one participant, and adds them if they were
// not invited.
func setAnswer(c *contentline.Component, addr, status string) {
	if addr == "" || status == "" {
		return
	}
	answer := func(params ical.Params) {
		params.Set(ical.ParamParticipationStatus, strings.ToUpper(status))
		delete(params, "RSVP")
	}
	for at, p := range c.Parts {
		if p.Prop != nil && p.Prop.Name == ical.PropAttendee && isAttendee(p.Prop, addr) {
			c.Parts[at] = contentline.NewPart(withParams(p.Prop, answer))
			return
		}
	}
	c.Add(withParams(contentline.NewProp(ical.PropAttendee, "mailto:"+addr), answer))
}

// Drop returns the stored event without what the message is about. It is empty
// if nothing is left.
func (i *Invitation) Drop(stored string, now time.Time, own Own) (string, error) {
	if i.series != nil {
		return "", nil
	}
	for _, event := range i.obj.changed {
		e, err := newEditor(stored, now)
		if err != nil {
			return "", err
		}
		_, found, key := e.counterpart(event)
		if found == nil {
			continue
		}
		if stored, err = Remove(stored, key, now, own); err != nil || stored == "" {
			return "", err
		}
	}
	return stored, nil
}

// Answer changes the answer of the user in a stored event: for the occurrence
// with this key, or for everything. The invitation is what the answer is for.
func Answer(stored, key string, only bool, me, status string, now time.Time) (string, *Invitation, error) {
	e, err := newEditor(stored, now)
	if err != nil {
		return "", nil, err
	}
	about := &editor{cal: e.cal, obj: &Object{UID: e.obj.UID}, components: map[*Event]*contentline.Component{}, now: now}
	answer := func(c *contentline.Component) {
		setAnswer(c, me, status)
		prepare(c, c, now)
	}
	if only {
		c, event, err := e.occurrence(key)
		if err != nil {
			return "", nil, err
		}
		answer(c)
		about.obj.changed, about.components[event] = []*Event{event}, c
	} else {
		for _, c := range e.components {
			answer(c)
		}
		about.obj, about.components, about.series, about.event = e.obj, e.components, e.series, e.event
	}
	text, err := e.result()
	return text, &Invitation{Method: MethodRequest, editor: about}, err
}

// --- answering -------------------------------------------------------------------

// Reply writes the message to the organizer (RFC 5546, 3.2.3). It has no other
// participants, and nothing of what the user has added.
func (i *Invitation) Reply(me, status, comment string, now time.Time) (string, error) {
	cal := &contentline.Component{Name: ical.CompCalendar}
	cal.Add(contentline.NewProp(ical.PropVersion, "2.0"))
	cal.Add(contentline.NewProp(ical.PropProductID, "-//Scrinium//Scrinium//EN"))
	cal.Add(contentline.NewProp(propMethod, "REPLY"))
	about := i.obj.events
	if len(about) == 0 {
		about = i.obj.changed
	}
	used := map[string]bool{}
	for _, event := range about {
		c := i.components[event]
		out := &contentline.Component{Name: ical.CompEvent}
		for _, name := range []string{ical.PropUID, ical.PropRecurrenceID, ical.PropSequence, ical.PropDateTimeStart, ical.PropDateTimeEnd,
			ical.PropDuration, ical.PropSummary} {
			if p := c.Get(name); p != nil {
				out.Add(p)
				used[p.Params.Get(ical.ParamTimezoneID)] = true
			}
		}
		out.Add(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
		keep := func(p *ical.Prop, names ...string) *ical.Prop {
			return withParams(p, func(params ical.Params) {
				maps.DeleteFunc(params, func(name string, _ []string) bool { return !slices.Contains(names, name) })
			})
		}
		if p := c.Get(ical.PropOrganizer); p != nil {
			out.Add(keep(p, ical.ParamCommonName, "SENT-BY"))
		}
		person := attendee(c, me)
		if person == nil {
			person = contentline.NewProp(ical.PropAttendee, "mailto:"+me)
		}
		person = keep(person, ical.ParamCommonName, "CUTYPE", ical.ParamRole)
		person.Params.Set(ical.ParamParticipationStatus, strings.ToUpper(status))
		out.Add(person)
		if comment != "" {
			out.Add(contentline.TextProp(ical.PropComment, comment))
		}
		cal.Parts = append(cal.Parts, contentline.Part{Child: out})
	}
	for _, z := range i.cal.Children(ical.CompTimezone) {
		if used[z.Value(ical.PropTimezoneID)] {
			cal.Parts = slices.Insert(cal.Parts, firstChild(cal), contentline.Part{Child: z.Clone()})
		}
	}
	if err := (&editor{cal: cal, now: now}).addZones(); err != nil { // some programs leave out those that everyone knows
		return "", err
	}
	text := cal.String()
	if _, err := ReadInvitation(text, "reply"); err != nil {
		return "", err
	}
	return text, nil
}
