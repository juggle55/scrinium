package calendar

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// ErrInvitationChanged means that the user has seen another state than the one
// there is now. Nothing was stored or sent.
var ErrInvitationChanged = errors.New("the event has changed meanwhile")

// ErrAlreadyThere means that the calendar server has an event with the same UID
// that Scrinium does not know, or remembers a deleted one.
var ErrAlreadyThere = errors.New("the calendar server has the event already")

// InvitationMail is a message with a calendar object, see mime.Message.
type InvitationMail struct {
	Data, Method string
	From         string // the address in the message, which anyone can choose
	AccountID    int64  // where it is
	SenderID     int64  // to answer from, if the invited address does not say it
}

// InvitationState says what the user can do.
type InvitationState string

const (
	InvitationNew      InvitationState = "new"      // answer
	InvitationSame     InvitationState = "same"     // answer again
	InvitationNewer    InvitationState = "newer"    // answer or store, or for a cancellation remove
	InvitationOutdated InvitationState = "outdated" // the calendar has a newer version
	InvitationOver     InvitationState = "over"
	InvitationOwn      InvitationState = "own"     // the user is the organizer
	InvitationGone     InvitationState = "gone"    // cancelled, and not in the calendar
	InvitationOthers   InvitationState = "others"  // cancelled for others only
	InvitationNothing  InvitationState = "nothing" // only to look at
	InvitationShared   InvitationState = "shared"  // the same, in the mail of someone else
)

// Doubt is a reason not to believe a message.
type Doubt string

const (
	NoDoubt Doubt = ""
	// OtherSender: someone else than the organizer has sent an invitation. This
	// is common with calendar services.
	OtherSender Doubt = "sender"
	// OtherOrganizer: a change does not come from who has organized the event.
	OtherOrganizer Doubt = "organizer"
)

// ChangedField is something that a message changes.
type ChangedField string

const (
	ChangedTime        ChangedField = "time"
	ChangedRepeat      ChangedField = "repeat"
	ChangedTitle       ChangedField = "title"
	ChangedLocation    ChangedField = "location"
	ChangedDescription ChangedField = "description"
)

// Invitation is a message about an event, compared with the calendar.
type Invitation struct {
	Kind  ics.Method      `json:"kind"`
	State InvitationState `json:"state"`
	// Event is as in the message. It is null if that cannot be read.
	Event *EventDetails `json:"event"`
	// NoTime means that neither the message nor the calendar says when it is.
	NoTime bool `json:"noTime"`
	// Count is how many occurrences of a series the message is about, or 0 for
	// all of it.
	Count int `json:"count"`
	// Stored is the event in the calendar, or null.
	Stored  *EventDetails  `json:"stored"`
	Changes []ChangedField `json:"changes"`
	// Rescheduled means that an earlier answer does not count any more.
	Rescheduled bool `json:"rescheduled"`
	// Dropped counts occurrences that were changed on their own and are lost.
	Dropped int    `json:"dropped"`
	Doubt   Doubt  `json:"doubt"`
	From    string `json:"from"` // who has sent the message
	// Mine is null if the user was not invited. They can still answer.
	Mine *MyAnswer `json:"mine"`
	// CanAnswer is false if the organizer has no usable address.
	CanAnswer bool   `json:"canAnswer"`
	SenderID  int64  `json:"senderId"` // proposed if Mine has none
	Comment   string `json:"comment"`  // in an answer
	// CalendarID is the one proposed for a new event, 0 if there is none.
	CalendarID int64 `json:"calendarId"`
	// ReadOnly means that the event is in a calendar that cannot be changed.
	ReadOnly bool `json:"readOnly"`
	// Meanwhile is what else takes place at that time.
	Meanwhile []Occurrence `json:"meanwhile"`
	// Version names the state that the user sees, for the answer.
	Version string `json:"version"`
	// Answerer is who has answered, for an answer to an invitation of the user.
	Answerer *Answerer `json:"answerer"`

	message *ics.Invitation
	object  *davstore.Object
}

// readInvitation reads what a message says. The object is nil if there is nothing to go on with.
func readInvitation(mail InvitationMail, loc *time.Location) (*Invitation, *ics.Object) {
	v := &Invitation{Kind: ics.MethodOther, State: InvitationNothing, Changes: []ChangedField{}, Meanwhile: []Occurrence{}, From: mail.From, SenderID: mail.SenderID}
	message, err := ics.ReadInvitation(mail.Data, mail.Method)
	if err != nil {
		return v, nil
	}
	v.message, v.Kind, v.Comment = message, message.Method, message.Comment()
	obj := message.Object()
	first, ok := obj.Find("", loc)
	if !ok {
		return v, nil
	}
	v.Event, v.NoTime = &EventDetails{Occurrence: toOccurrence(0, 0, first, loc), Details: obj.Details(first)}, message.NoTime
	if !message.Whole() {
		v.Count = obj.Count()
	}
	return v, obj
}

// InvitationForOthers is an invitation in mail that someone else shares. It is not compared with
// any calendar, and only the owner can answer it.
func InvitationForOthers(mail InvitationMail, loc *time.Location) Invitation {
	v, _ := readInvitation(mail, loc)
	v.State, v.SenderID = InvitationShared, 0
	return *v
}

// Invitation reads a message and compares it with the calendar. It changes
// nothing.
func (s *Store) Invitation(ctx context.Context, userID int64, mail InvitationMail, now time.Time, loc *time.Location) (*Invitation, error) {
	v, obj := readInvitation(mail, loc)
	if obj == nil {
		return v, nil
	}
	message := v.message
	own, err := s.own(ctx, userID, mail.AccountID)
	if err != nil {
		return nil, err
	}
	organizer, sentBy := message.Organizer()
	v.CanAnswer = canBeAnswered(organizer)
	if p, id, ok := own.among(v.Event.Attendees); ok {
		v.Mine = &MyAnswer{p.Addr, id, p.Status}
	}

	objects, err := s.dav.ObjectsByUID(ctx, userID, Kind, message.UID())
	if err != nil {
		return nil, err
	}
	stored := ""
	if len(objects) > 0 {
		v.object = &objects[0]
		stored, v.ReadOnly, v.CalendarID, v.Version = v.object.Data, !v.object.Writable, v.object.CollectionID, v.object.ETag
	} else if v.CalendarID, err = s.q.InvitationCalendar(ctx, userID); err != nil {
		return nil, err
	}
	d, err := message.Compare(stored)
	if err != nil {
		return v, nil // the event in the calendar is too odd to change
	}
	if v.object != nil && (d.State != ics.StateNew || message.Whole()) {
		if old, err := s.Event(ctx, userID, v.object.ID, d.Key, loc); err == nil {
			v.Stored = &old
		}
	}
	if v.NoTime && v.Stored != nil {
		shown := *v.Stored
		shown.Attendees = v.Event.Attendees
		v.Event, v.NoTime = &shown, false
	}
	if v.Mine != nil && v.Stored != nil && v.Stored.Mine != nil {
		v.Mine.Status = v.Stored.Mine.Status
	}

	from := func(addr string) bool { return addr != "" && strings.EqualFold(addr, mail.From) }
	_, last := obj.Bounds()
	switch {
	case message.Method == ics.MethodReply:
		return v, v.answer(own)
	case message.Method == ics.MethodOther || message.Method == ics.MethodCounter:
		return v, nil
	case own.has(organizer):
		v.State = InvitationOwn
		return v, nil
	case message.Method == ics.MethodCancel:
		switch {
		case !message.Concerns(v.address()):
			v.State = InvitationOthers
		case v.Stored == nil:
			v.State = InvitationGone
		case d.State == ics.StateOutdated:
			v.State = InvitationOutdated
		default:
			v.State = InvitationNewer
		}
	default:
		v.State = InvitationState(d.State)
		if d.State != ics.StateOutdated && !last.IsZero() && last.Before(now) {
			v.State = InvitationOver
		}
		if d.State == ics.StateNewer && v.Stored != nil {
			v.Rescheduled, v.Dropped = d.Rescheduled(), d.Dropped
			for _, c := range []struct {
				name    ChangedField
				changed bool
			}{{ChangedTime, d.Time}, {ChangedRepeat, d.Repeat}, {ChangedTitle, d.Title}, {ChangedLocation, d.Location}, {ChangedDescription, d.Description}} {
				if c.changed {
					v.Changes = append(v.Changes, c.name)
				}
			}
		}
	}

	// Anyone can write any organizer into a message. What is stored was
	// believed before, so changes are measured by that.
	if v.object != nil {
		before, deputy := ics.OrganizerOf(stored)
		if v.State != InvitationSame && (!strings.EqualFold(before, organizer) || !(from(before) || from(deputy))) {
			v.Doubt = OtherOrganizer
		}
	} else if organizer != "" && !from(organizer) && !from(sentBy) {
		v.Doubt = OtherSender
	}
	if message.Method == ics.MethodRequest && v.State != InvitationOver && v.State != InvitationOutdated {
		if v.Meanwhile, err = s.meanwhile(ctx, userID, v, now, loc); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// address is the one the user was invited with.
func (v *Invitation) address() string {
	if v.Mine != nil {
		return v.Mine.Address
	}
	return ""
}

const maxMeanwhile = 10

// meanwhile returns what else takes place during the event, or during the next
// one of a series.
func (s *Store) meanwhile(ctx context.Context, userID int64, v *Invitation, now time.Time, loc *time.Location) ([]Occurrence, error) {
	out := []Occurrence{}
	next := v.message.Object().Expand(now, now.AddDate(1, 0, 0), loc, ics.NewBudget())
	if len(next) == 0 {
		return out, nil
	}
	first := slices.MinFunc(next, func(a, b ics.Occurrence) int { return a.Start.Compare(b.Start) })
	period, err := s.Events(ctx, userID, first.Start, first.End, loc)
	if err != nil {
		return nil, err
	}
	calendars, err := s.Calendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	hidden := map[int64]bool{}
	for _, c := range calendars {
		hidden[c.ID] = c.Hidden || c.Owner != nil // the user need not be there
	}
	for _, o := range period.Events {
		if !hidden[o.CalendarID] && !o.Cancelled && !o.Declined && (v.object == nil || o.EventID != v.object.ID) && len(out) < maxMeanwhile {
			out = append(out, o)
		}
	}
	return out, nil
}

// --- answering -------------------------------------------------------------------

// Decision is what the user does with an invitation.
type Decision string

const (
	Accept      Decision = "accepted"
	Maybe       Decision = "tentative"
	Decline     Decision = "declined"
	StoreChange Decision = "update" // without an answer
	RemoveEvent Decision = "remove"
	EnterAnswer Decision = "enter" // that of a participant
)

func (d Decision) isAnswer() bool { return d == Accept || d == Maybe || d == Decline }

// InvitationAnswer is what to do with an invitation.
type InvitationAnswer struct {
	Decision Decision `json:"decision"`
	Version  string   `json:"version"` // see Invitation
	// CalendarID is for an event that is not in a calendar yet.
	CalendarID int64 `json:"calendarId"`
	// Keep stores the event also if the user declines.
	Keep    bool   `json:"keep"`
	Comment string `json:"comment"` // for the organizer
	// SenderID is only used if the user was not invited, or if nothing can be sent
	// from the address that was, see MyAnswer.
	SenderID int64 `json:"senderId"`
	// Despite confirms that the user has seen a doubt about the organizer.
	Despite bool `json:"despite"`
	// Participant is who an answer counts for, see Answerer. Without one, who
	// has answered is added to the event.
	Participant string `json:"participant"`
}

// EventAnswer changes an earlier answer from the event in the calendar.
type EventAnswer struct {
	Decision Decision `json:"decision"`
	ETag     string   `json:"etag"`
	Key      string   `json:"key"`
	Only     bool     `json:"only"` // this one of a series
	Keep     bool     `json:"keep"`
	Comment  string   `json:"comment"`
	// SenderID is only used if nothing can be sent from the address that was
	// invited, see MyAnswer.
	SenderID int64 `json:"senderId"`
}

// ReplyMail is an answer to be sent. It is nil if there is none.
type ReplyMail struct {
	SenderID int64
	To       string
	Calendar string // with METHOD:REPLY
	Decision Decision
	Comment  string
	Event    EventDetails
}

// sendFrom returns the address that the user has chosen to send from.
func (s *Store) sendFrom(ctx context.Context, userID, senderID int64) (ownAddress, error) {
	own, err := s.own(ctx, userID, 0)
	if err != nil {
		return ownAddress{}, err
	}
	from, ok := own.from(senderID)
	if !ok {
		return from, invalid.New(phrase.NoSender.Say())
	}
	return from, nil
}

const maxComment = 2000

func cleanComment(comment string) (string, error) {
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) > maxComment {
		return "", invalid.New(phrase.TooLong.Say())
	}
	return comment, nil
}

// AnswerInvitation stores what the user has decided. Only if that has worked,
// the result is what to send. undo brings a removed event back.
func (d *Editor) AnswerInvitation(ctx context.Context, userID int64, mail InvitationMail, a InvitationAnswer, now time.Time, loc *time.Location) (reply *ReplyMail, undo string, err error) {
	if a.Decision == EnterAnswer {
		return nil, "", d.enter(ctx, userID, mail, a.Participant, now, loc)
	}
	v, err := d.store.Invitation(ctx, userID, mail, now, loc)
	if err != nil {
		return nil, "", err
	}
	if v.Version != a.Version {
		return nil, "", ErrInvitationChanged
	}
	possible := false
	switch {
	case a.Decision.isAnswer():
		possible = v.Kind == ics.MethodRequest && v.CanAnswer && (v.State == InvitationNew || v.State == InvitationSame || v.State == InvitationNewer)
	case a.Decision == StoreChange:
		possible = v.Kind == ics.MethodRequest && v.State == InvitationNewer && v.Stored != nil && !v.Rescheduled
	case a.Decision == RemoveEvent:
		possible = v.Kind == ics.MethodCancel && v.State == InvitationNewer
	}
	if !possible || (v.Doubt == OtherOrganizer && !a.Despite) {
		return nil, "", ErrInvitationChanged
	}
	comment, err := cleanComment(a.Comment)
	if err != nil {
		return nil, "", err
	}

	me, senderID := v.address(), a.SenderID
	if v.Mine != nil && v.Mine.SenderID != 0 {
		senderID = v.Mine.SenderID
	} else if a.Decision.isAnswer() {
		from, err := d.store.sendFrom(ctx, userID, a.SenderID)
		if err != nil {
			return nil, "", err
		}
		if v.Mine == nil { // otherwise the answer is for the address that was invited
			me = from.address
		}
	}
	if a.Decision.isAnswer() {
		text, err := v.message.Reply(me, string(a.Decision), comment, now)
		if err != nil {
			return nil, "", err
		}
		organizer, _ := v.message.Organizer()
		reply = &ReplyMail{senderID, organizer, text, a.Decision, comment, *v.Event}
	}

	stored := ""
	if v.object != nil {
		stored = v.object.Data
	}
	text := ""
	switch {
	case a.Decision == RemoveEvent, a.Decision == Decline && !a.Keep:
		if v.object == nil {
			return reply, "", nil
		}
		text, err = v.message.Drop(stored, now, nil)
	case a.Decision == StoreChange:
		text, err = v.message.Merge(stored, me, "", now)
	default:
		text, err = v.message.Merge(stored, me, string(a.Decision), now)
	}
	if err != nil {
		return nil, "", err
	}
	if v.object != nil {
		undo, err = d.replace(ctx, userID, v.object.ID, v.object.ETag, text)
	} else {
		err = d.createInvited(ctx, userID, a.CalendarID, v.message.UID(), text)
	}
	if errors.Is(err, davstore.ErrStale) {
		err = ErrInvitationChanged
	}
	if err != nil {
		return nil, "", err
	}
	return reply, undo, nil
}

// createInvited stores an event with the UID of the organizer.
func (d *Editor) createInvited(ctx context.Context, userID, calendarID int64, uid, text string) error {
	to, err := d.dav.Target(ctx, userID, calendarID)
	if err != nil {
		return err
	}
	s, err := d.dav.Session(ctx, to.AccountID)
	if err != nil {
		return err
	}
	if _, err := s.CreateAgain(to, uid, text); dav.HasStatus(err, http.StatusConflict) || dav.HasStatus(err, http.StatusPreconditionFailed) {
		d.dav.Refresh(userID) // the event may be there, but not in the copy yet
		return ErrAlreadyThere
	} else if err != nil {
		return err
	}
	return d.store.q.SetInvitationCalendar(s.Ctx, queries.SetInvitationCalendarParams{InvitationCalendar: sql.NullInt64{Int64: to.ID, Valid: true}, UserID: userID})
}

// replace stores another version of an event, or deletes it without a text.
func (d *Editor) replace(ctx context.Context, userID, id int64, etag, text string) (undo string, err error) {
	s, o, err := d.dav.Open(ctx, userID, id, etag)
	if err != nil {
		return "", err
	}
	if text != "" {
		return "", s.Replace(o, text)
	}
	if err := s.Remove(o); err != nil {
		return "", err
	}
	return d.dav.Keep(userID, o, ""), nil
}

// Answer changes the answer to an event that is in the calendar.
func (d *Editor) Answer(ctx context.Context, userID, id int64, a EventAnswer, now time.Time, loc *time.Location) (*ReplyMail, error) {
	if !a.Decision.isAnswer() {
		return nil, invalid.New(phrase.BadRequest.Say())
	}
	comment, err := cleanComment(a.Comment)
	if err != nil {
		return nil, err
	}
	key := ""
	if a.Only {
		key = a.Key
	}
	event, err := d.store.Event(ctx, userID, id, key, loc)
	if err != nil {
		return nil, d.explain(ctx, davstore.ErrStale, userID, id, a.Key, a.Only, loc)
	}
	_, o, err := d.dav.Open(ctx, userID, id, a.ETag)
	if err != nil {
		return nil, d.explain(ctx, err, userID, id, a.Key, a.Only, loc)
	}
	if event.Mine == nil {
		return nil, invalid.New(phrase.NotInvited.Say())
	}
	senderID := event.Mine.SenderID
	if senderID == 0 {
		from, err := d.store.sendFrom(ctx, userID, a.SenderID)
		if err != nil {
			return nil, err
		}
		senderID = from.senderID
	}
	text, about, err := ics.Answer(o.Data, a.Key, a.Only, event.Mine.Address, string(a.Decision), now)
	if err != nil {
		return nil, missing(err)
	}
	reply, err := about.Reply(event.Mine.Address, string(a.Decision), comment, now)
	if err != nil {
		return nil, err
	}
	if a.Decision == Decline && !a.Keep {
		text = ""
		if a.Only {
			if text, err = ics.Remove(o.Data, a.Key, now, nil); err != nil {
				return nil, missing(err)
			}
		}
	}
	if _, err := d.replace(ctx, userID, id, a.ETag, text); err != nil {
		return nil, d.explain(ctx, err, userID, id, a.Key, a.Only, loc)
	}
	return &ReplyMail{senderID, event.Organizer.Addr, reply, a.Decision, comment, event}, nil
}
