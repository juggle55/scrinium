package calendar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Notify says what to do if participants should hear of a change.
type Notify string

const (
	AskFirst     Notify = "" // changes nothing, see NotifyRequired
	SendNotices  Notify = "send"
	StaySilent   Notify = "silent"
	enterRetries        = 5
)

// NotifyRequired means that nothing was changed, because the user has not
// decided yet whether to tell the participants.
type NotifyRequired struct {
	Notices []ics.Notice
	// OnlySilent means that they cannot be told, because the account of the
	// organizer's address is read-only.
	OnlySilent bool
}

func (*NotifyRequired) Error() string { return "participants would have to be told" }

// Letter is a message to one participant.
type Letter struct {
	SenderID int64
	To       mime.Address
	Kind     ics.NoticeKind
	// Removed means that the event takes place without them.
	Removed          bool
	Method, Calendar string
	Event            EventDetails
}

// organizes returns the address of the user if they are the organizer. Otherwise, its
// senderID is 0.
func (o ownAddresses) organizes(data string) ownAddress {
	addr, _ := ics.OrganizerOf(data)
	if addr == "" {
		return ownAddress{}
	}
	for _, matches := range []func(addr, own string) bool{strings.EqualFold, mime.BelongsTo} {
		for _, a := range o {
			if matches(addr, a.address) {
				return a
			}
		}
	}
	return ownAddress{}
}

// cannotTell is the error for telling participants from an address of a read-only
// account.
func (a ownAddress) cannotTell() error { return invalid.New(phrase.OrganizerReadOnly.Say(a.address)) }

// people checks the participants of a change, and says who invites them.
func (o ownAddresses) people(c *ics.Change, senderID int64) error {
	if c.Attendees == nil {
		return nil
	}
	if a, ok := o.from(senderID); ok {
		c.Organizer = &ics.Participant{Name: a.name, Addr: a.address}
	}
	list := []ics.Participant{}
	for _, p := range *c.Attendees {
		parsed, err := mime.ParseAddresses(p.Addr)
		var wrong *mime.AddressError
		if errors.As(err, &wrong) {
			return invalid.New(wrong.Reason)
		} else if err != nil {
			return err
		} else if len(parsed) != 1 {
			return invalid.New(phrase.BadEmail.Say())
		}
		p.Addr = parsed[0].Addr
		if len([]rune(p.Name)) > 200 {
			return invalid.New(phrase.TooLong.Say())
		}
		same := func(q ics.Participant) bool { return strings.EqualFold(p.Addr, q.Addr) }
		if !slices.ContainsFunc(list, same) && (c.Organizer == nil || !same(*c.Organizer)) {
			list = append(list, p)
		}
	}
	c.Attendees = &list
	return nil
}

// notices finds out who has to be told about a change, and does what the user
// wants. after is what to store then; both texts are empty without an event.
func (o ownAddresses) notices(before, after string, notify Notify, now time.Time, loc *time.Location) (text string, letters []Letter, err error) {
	source := after
	if source == "" {
		source = before
	}
	me := o.organizes(source)
	if me.senderID == 0 || notify == StaySilent {
		return after, nil, nil
	}
	list, err := ics.Notices(before, after, now)
	if err != nil || len(list) == 0 {
		return after, nil, err
	}
	if notify != SendNotices {
		return "", nil, &NotifyRequired{list, me.readOnly}
	}
	if me.readOnly {
		return "", nil, me.cannotTell()
	}
	return write(before, after, list, me.senderID, now, loc)
}

// write prepares the messages before anything is stored, so that a mistake
// shows in time.
func write(before, after string, list []ics.Notice, senderID int64, now time.Time, loc *time.Location) (text string, letters []Letter, err error) {
	if text = after; after != "" {
		if text, err = ics.Sent(after, list, now); err != nil {
			return "", nil, err
		}
	}
	for _, n := range list {
		l := Letter{SenderID: senderID, To: mime.Address{Name: n.Name, Addr: n.Addr}, Kind: n.Kind, Removed: n.Kind == ics.NoticeCancel && after != "" && !n.Single()}
		if l.Method, l.Calendar, err = n.Message(before, text, now); err != nil {
			return "", nil, err
		}
		obj, err := ics.Parse(l.Calendar)
		if err != nil {
			return "", nil, err
		}
		x, ok := obj.Find("", loc)
		if !ok {
			return "", nil, ics.ErrNotEditable
		}
		l.Event = EventDetails{Occurrence: toOccurrence(0, 0, x, loc), Details: obj.Details(x)}
		letters = append(letters, l)
	}
	return text, letters, nil
}

// Invite tells the participants who do not know the event as it is, or all of
// them once more.
func (d *Editor) Invite(ctx context.Context, userID, id int64, etag string, all bool, now time.Time, loc *time.Location) (letters []Letter, err error) {
	_, o, err := d.dav.Open(ctx, userID, id, etag)
	if err != nil {
		return nil, d.explain(ctx, err, userID, id, "", false, loc)
	}
	own, err := d.store.own(ctx, userID, 0)
	if err != nil {
		return nil, err
	}
	me := own.organizes(o.Data)
	if me.senderID == 0 {
		return nil, invalid.New(phrase.NotYourEvent.Say())
	}
	if me.readOnly {
		return nil, me.cannotTell()
	}
	list, err := ics.Everyone(o.Data)
	if !all && err == nil {
		list, err = ics.Notices(o.Data, o.Data, now)
	}
	if err != nil || len(list) == 0 {
		return nil, err
	}
	text, letters, err := write(o.Data, o.Data, list, me.senderID, now, loc)
	if err != nil {
		return nil, err
	}
	if _, err := d.replace(ctx, userID, id, etag, text); err != nil {
		return nil, d.explain(ctx, err, userID, id, "", false, loc)
	}
	return letters, nil
}

// --- answers from participants -------------------------------------------------------

// Answerer is who has answered an invitation of the user.
type Answerer struct {
	ics.Person
	// Participant is the address of the participant that the answer counts for.
	// It is empty if nobody with this address was invited.
	Participant string `json:"participant"`
}

// answer compares an answer with the event of the user.
func (v *Invitation) answer(own ownAddresses) error {
	who, ok := v.message.Answerer()
	if !ok {
		return nil
	}
	v.Answerer = &Answerer{Person: who}
	if v.object == nil {
		v.State = InvitationGone
		return nil
	}
	if own.organizes(v.object.Data).senderID == 0 {
		return nil // an answer to someone else, such as a copy
	}
	people := []ics.Person{}
	if v.Stored != nil {
		people = v.Stored.Attendees
	}
	for _, addr := range []string{who.Addr, v.From} { // many answer from another address
		for _, p := range people {
			if v.Answerer.Participant == "" && addr != "" && strings.EqualFold(p.Addr, addr) && !own.has(addr) {
				v.Answerer.Participant = p.Addr
			}
		}
	}
	if v.Answerer.Participant == "" { // the user may have said already who it is
		v.Answerer.Participant = v.message.EnteredFor(v.object.Data)
	}
	addr := v.Answerer.Participant
	if addr == "" {
		addr = who.Addr
	}
	state, err := v.message.CompareAnswer(v.object.Data, addr)
	if err != nil {
		return nil // too odd to change
	}
	v.State = InvitationState(state)
	if !strings.EqualFold(who.Addr, v.From) {
		v.Doubt = OtherSender
	}
	return nil
}

// enter writes an answer into the event. It only touches the line of one
// participant, so it tries again if something else has changed meanwhile: an open
// tab must not lose answers.
func (d *Editor) enter(ctx context.Context, userID int64, mail InvitationMail, participant string, now time.Time, loc *time.Location) error {
	for try := 0; ; try++ {
		v, err := d.store.Invitation(ctx, userID, mail, now, loc)
		if err != nil {
			return err
		}
		if v.Kind != ics.MethodReply || v.Answerer == nil || v.object == nil || v.State == InvitationNothing {
			return ErrInvitationChanged
		}
		addr := participant
		if addr == "" {
			addr = v.Answerer.Addr // someone new
		} else if v.Stored == nil || !slices.ContainsFunc(v.Stored.Attendees, func(p ics.Person) bool { return strings.EqualFold(p.Addr, addr) }) {
			return ErrInvitationChanged
		}
		if state, err := v.message.CompareAnswer(v.object.Data, addr); err != nil || (state != ics.StateNew && state != ics.StateNewer) {
			return ErrInvitationChanged
		}
		text, err := v.message.Enter(v.object.Data, addr, now)
		if err != nil {
			return missing(err)
		}
		_, err = d.replace(ctx, userID, v.object.ID, v.object.ETag, text)
		if !errors.Is(err, davstore.ErrStale) || try == enterRetries {
			if errors.Is(err, davstore.ErrStale) {
				err = ErrInvitationChanged
			}
			return err
		}
	}
}
