package phrase

import (
	"fmt"
	"time"
)

// AnswerWords is a language for the mail that answers an invitation. Its reader
// is the organizer, so it cannot be translated in the browser.
type AnswerWords struct {
	subjects, sentences map[string]string // by status; title, and who
	date, clock         string            // layouts of package time
	noTitle             string
}

var (
	EnglishAnswer = AnswerWords{
		subjects:  map[string]string{"accepted": "Accepted: %s", "tentative": "Tentatively accepted: %s", "declined": "Declined: %s"},
		sentences: map[string]string{"accepted": "%s has accepted the invitation.", "tentative": "%s has tentatively accepted the invitation.", "declined": "%s has declined the invitation."},
		date:      "2 Jan 2006", clock: "2 Jan 2006, 15:04 (MST)", noTitle: "Event",
	}
	GermanAnswer = AnswerWords{
		subjects:  map[string]string{"accepted": "Zugesagt: %s", "tentative": "Mit Vorbehalt zugesagt: %s", "declined": "Abgesagt: %s"},
		sentences: map[string]string{"accepted": "%s hat die Einladung angenommen.", "tentative": "%s hat die Einladung mit Vorbehalt angenommen.", "declined": "%s hat die Einladung abgelehnt."},
		date:      "02.01.2006", clock: "02.01.2006, 15:04 (MST)", noTitle: "Termin",
	}
)

// Mail returns subject and text. start is in the time zone of the user.
func (w AnswerWords) Mail(status, who, title string, start time.Time, allDay bool, comment string) (subject, text string) {
	if title == "" {
		title = w.noTitle
	}
	layout := w.clock
	if allDay {
		layout = w.date
	}
	text = fmt.Sprintf(w.sentences[status], who) + "\n\n" + title + "\n" + start.Format(layout) + "\n"
	if comment != "" {
		text += "\n" + comment + "\n"
	}
	return fmt.Sprintf(w.subjects[status], title), text
}

// InviteWords is a language for mail to participants.
type InviteWords struct {
	subjects, sentences map[string]string // by kind; title, and who
	date, clock, time   string            // layouts of package time
	repeats, place      string
	noTitle             string
}

// InviteEvent is what the text says about an event.
type InviteEvent struct {
	Title, Place, Description string
	Start, End                time.Time // in the time zone of the user; for whole days, the end is the last one
	AllDay, Repeats           bool
}

var (
	EnglishInvite = InviteWords{
		subjects: map[string]string{"invite": "Invitation: %s", "update": "Changed: %s", "cancel": "Cancelled: %s", "removed": "Cancelled for you: %s"},
		sentences: map[string]string{"invite": "%s invites you to this event:", "update": "%s has changed this event:", "cancel": "%s has cancelled this event:",
			"removed": "%s has removed you from this event:"},
		date: "2 Jan 2006", clock: "2 Jan 2006, 15:04", time: "15:04", repeats: "This event repeats.", place: "Place: ", noTitle: "Event",
	}
	GermanInvite = InviteWords{
		subjects: map[string]string{"invite": "Einladung: %s", "update": "Geändert: %s", "cancel": "Abgesagt: %s", "removed": "Für dich abgesagt: %s"},
		sentences: map[string]string{"invite": "%s lädt zu diesem Termin ein:", "update": "%s hat diesen Termin geändert:", "cancel": "%s hat diesen Termin abgesagt:",
			"removed": "%s hat dich von diesem Termin ausgeladen:"},
		date: "02.01.2006", clock: "02.01.2006, 15:04", time: "15:04", repeats: "Dieser Termin wiederholt sich.", place: "Ort: ", noTitle: "Termin",
	}
)

// Mail returns subject and text.
func (w InviteWords) Mail(kind, who string, e InviteEvent) (subject, text string) {
	if e.Title == "" {
		e.Title = w.noTitle
	}
	sameDay := e.Start.Format(time.DateOnly) == e.End.Format(time.DateOnly)
	when := ""
	switch {
	case e.AllDay && sameDay:
		when = e.Start.Format(w.date)
	case e.AllDay:
		when = e.Start.Format(w.date) + " – " + e.End.Format(w.date)
	case sameDay:
		when = e.Start.Format(w.clock) + " – " + e.End.Format(w.time) + e.Start.Format(" (MST)")
	default:
		when = e.Start.Format(w.clock) + " – " + e.End.Format(w.clock) + e.Start.Format(" (MST)")
	}
	text = fmt.Sprintf(w.sentences[kind], who) + "\n\n" + e.Title + "\n" + when + "\n"
	if e.Repeats {
		text += w.repeats + "\n"
	}
	if e.Place != "" {
		text += w.place + e.Place + "\n"
	}
	if e.Description != "" {
		text += "\n" + e.Description + "\n"
	}
	return fmt.Sprintf(w.subjects[kind], e.Title), text
}
