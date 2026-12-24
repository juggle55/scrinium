package phrase

import (
	"time"

	"github.com/juggle55/scrinium/internal/locale"
)

// Mail to other people is written on the server, because it cannot be translated
// in the browser. The texts are in web/locales, under "answer" and "invite".

// AnswerMail returns subject and text of the mail that answers an invitation. Its
// reader is the organizer. start is in the time zone of the user.
func AnswerMail(l *locale.Language, status, who, title string, start time.Time, allDay bool, comment string) (subject, text string) {
	if title == "" {
		title = l.Text("answer.noTitle", nil)
	}
	layout := l.Text("answer.clock", nil)
	if allDay {
		layout = l.Text("answer.date", nil)
	}
	text = l.Text("answer."+status+".text", locale.Args{"who": who}) + "\n\n" + title + "\n" + start.Format(layout) + "\n"
	if comment != "" {
		text += "\n" + comment + "\n"
	}
	return l.Text("answer."+status+".subject", locale.Args{"title": title}), text
}

// InviteEvent is what the text says about an event.
type InviteEvent struct {
	Title, Place, Description string
	Start, End                time.Time // in the time zone of the user; for whole days, the end is the last one
	AllDay, Repeats           bool
}

// InviteMail returns subject and text of a mail to participants.
func InviteMail(l *locale.Language, kind, who string, e InviteEvent) (subject, text string) {
	if e.Title == "" {
		e.Title = l.Text("invite.noTitle", nil)
	}
	date, clock := l.Text("invite.date", nil), l.Text("invite.clock", nil)
	sameDay := e.Start.Format(time.DateOnly) == e.End.Format(time.DateOnly)
	when := ""
	switch {
	case e.AllDay && sameDay:
		when = e.Start.Format(date)
	case e.AllDay:
		when = e.Start.Format(date) + " – " + e.End.Format(date)
	case sameDay:
		when = e.Start.Format(clock) + " – " + e.End.Format(l.Text("invite.time", nil)) + e.Start.Format(" (MST)")
	default:
		when = e.Start.Format(clock) + " – " + e.End.Format(clock) + e.Start.Format(" (MST)")
	}
	text = l.Text("invite."+kind+".text", locale.Args{"who": who}) + "\n\n" + e.Title + "\n" + when + "\n"
	if e.Repeats {
		text += l.Text("invite.repeats", nil) + "\n"
	}
	if e.Place != "" {
		text += l.Text("invite.place", locale.Args{"place": e.Place}) + "\n"
	}
	if e.Description != "" {
		text += "\n" + e.Description + "\n"
	}
	return l.Text("invite."+kind+".subject", locale.Args{"title": e.Title}), text
}
