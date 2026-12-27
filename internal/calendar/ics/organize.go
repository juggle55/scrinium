package ics

import (
	"slices"
	"strconv"
	"strings"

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
