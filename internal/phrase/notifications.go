package phrase

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// NotificationWords is a language for notifications. They are encrypted before
// they leave the server, and shown without Scrinium being open, so they cannot
// be translated in the browser.
type NotificationWords struct {
	one, many, noSubject, others, test string
}

var (
	EnglishNotification = NotificationWords{one: "New message", many: "%d new messages", noSubject: "(no subject)",
		others: "%s and others", test: "Notifications work on this device."}
	GermanNotification = NotificationWords{one: "Neue Nachricht", many: "%d neue Nachrichten", noSubject: "(kein Betreff)",
		others: "%s und andere", test: "Benachrichtigungen funktionieren auf diesem Gerät."}
)

const maxSenders = 3

// One returns title and text about a message. Without a sender, it only says
// that there is one, and without withSubject only from whom.
func (w NotificationWords) One(sender, subject string, withSubject bool) (title, text string) {
	switch {
	case sender == "":
		return "Scrinium", w.one
	case !withSubject:
		return sender, w.one
	case subject == "":
		return sender, w.noSubject
	}
	return sender, subject
}

// Many returns title and text about several messages, senders newest first.
func (w NotificationWords) Many(n int, senders []string) (title, text string) {
	var names []string
	for _, s := range senders {
		if s != "" && !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	title = fmt.Sprintf(w.many, n)
	if len(names) == 0 {
		return "Scrinium", title
	}
	if len(names) > maxSenders {
		return title, fmt.Sprintf(w.others, strings.Join(names[:maxSenders], ", "))
	}
	return title, strings.Join(names, ", ")
}

// Test returns title and text for trying it out.
func (w NotificationWords) Test() (title, text string) { return "Scrinium", w.test }

// EventWords is a language for notifications about events.
type EventWords struct {
	reminder, today, tomorrow, noTitle string
	weekdays                           [7]string // from Sunday
	date                               string    // a layout of package time, without the weekday
	invited, changed, cancelled        string    // title and time
	answers                            map[string]string
}

var (
	EnglishEvent = EventWords{reminder: "Reminder", today: "Today", tomorrow: "Tomorrow", noTitle: "Event",
		weekdays: [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}, date: "2 Jan 2006",
		invited: "Invites you: %s · %s", changed: "Has changed: %s · %s", cancelled: "Has cancelled: %s · %s",
		answers: map[string]string{"accepted": "Accepts: %s · %s", "tentative": "Accepts tentatively: %s · %s", "declined": "Declines: %s · %s"}}
	GermanEvent = EventWords{reminder: "Erinnerung", today: "Heute", tomorrow: "Morgen", noTitle: "Termin",
		weekdays: [7]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"}, date: "02.01.2006",
		invited: "Lädt dich ein: %s · %s", changed: "Hat geändert: %s · %s", cancelled: "Hat abgesagt: %s · %s",
		answers: map[string]string{"accepted": "Sagt zu: %s · %s", "tentative": "Sagt mit Vorbehalt zu: %s · %s", "declined": "Sagt ab: %s · %s"}}
)

// When says when something starts, for someone who reads it at now. Both are in
// the time zone of the user.
func (w EventWords) When(start, now time.Time, allDay bool) string {
	text := ""
	switch start.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		text = w.today
	case now.AddDate(0, 0, 1).Format(time.DateOnly):
		text = w.tomorrow
	default:
		text = w.weekdays[start.Weekday()] + ", " + start.Format(w.date)
	}
	if !allDay {
		text += ", " + start.Format("15:04")
	}
	return text
}

// Title is the title of an event, or something in its place.
func (w EventWords) Title(title string) string {
	if title == "" {
		return w.noTitle
	}
	return title
}

// Reminder is the title if a notification may not say what the event is.
func (w EventWords) Reminder() string { return w.reminder }

// Invited, Changed and Cancelled say what an organizer has done.
func (w EventWords) Invited(title, when string) string {
	return fmt.Sprintf(w.invited, w.Title(title), when)
}
func (w EventWords) Changed(title, when string) string {
	return fmt.Sprintf(w.changed, w.Title(title), when)
}
func (w EventWords) Cancelled(title, when string) string {
	return fmt.Sprintf(w.cancelled, w.Title(title), when)
}

// Answered says what a participant has answered. It is empty for anything else
// than an answer.
func (w EventWords) Answered(status, title, when string) string {
	if w.answers[status] == "" {
		return ""
	}
	return fmt.Sprintf(w.answers[status], w.Title(title), when)
}
