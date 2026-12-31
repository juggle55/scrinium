package phrase

import (
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/locale"
)

// Notification has the texts of notifications. They are encrypted before they
// leave the server, and shown without Scrinium being open, so they cannot be
// translated in the browser. The texts are in web/locales, under "notification".
type Notification struct{ l *locale.Language }

// NotificationIn returns the texts in a language.
func NotificationIn(language string) Notification { return Notification{locale.In(language)} }

const maxSenders = 3

func (n Notification) text(key string) string { return n.l.Text("notification."+key, nil) }

// One returns title and text about a message. Without a sender, it only says
// that there is one, and without withSubject only from whom.
func (n Notification) One(sender, subject string, withSubject bool) (title, text string) {
	switch {
	case sender == "":
		return "Scrinium", n.text("one")
	case !withSubject:
		return sender, n.text("one")
	case subject == "":
		return sender, n.text("noSubject")
	}
	return sender, subject
}

// Many returns title and text about several messages, senders newest first.
func (n Notification) Many(count int, senders []string) (title, text string) {
	var names []string
	for _, s := range senders {
		if s != "" && !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	title = n.l.Text("notification.many", locale.Args{"n": count})
	if len(names) == 0 {
		return "Scrinium", title
	}
	if len(names) > maxSenders {
		return title, n.l.Text("notification.others", locale.Args{"senders": strings.Join(names[:maxSenders], ", ")})
	}
	return title, strings.Join(names, ", ")
}

// Back returns title and text about messages that were put away. Those of a single one are like
// those of a new one, with a word in front.
func (n Notification) Back(count int, sender, subject string) (title, text string) {
	if count == 1 && sender != "" {
		return n.l.Text("notification.back", locale.Args{"sender": sender}), subject
	}
	return "Scrinium", n.l.Text("notification.backMany", locale.Args{"n": count})
}

// Unanswered does the same for messages that nobody has answered. Without a subject, it does not say
// what they are about.
func (n Notification) Unanswered(count int, subject string) (title, text string) {
	return n.l.Text("notification.unanswered", locale.Args{"n": count}), subject
}

// Archive, MarkRead and Later are buttons, and have to be short.
func (n Notification) Archive() string  { return n.text("archive") }
func (n Notification) MarkRead() string { return n.text("markRead") }
func (n Notification) Later() string    { return n.text("later") }

// Failed is for when a button did not work.
func (n Notification) Failed() string { return n.text("failed") }

// NewLogin returns title and text about a login with a new browser.
func (n Notification) NewLogin(device string) (title, text string) {
	if device == "" {
		device = n.text("unknownBrowser")
	}
	return n.l.Text("notification.newLogin", locale.Args{"device": device}), n.text("newLoginText")
}

// WrongCodes returns title and text about someone who knows the password, but not the code.
func (n Notification) WrongCodes() (title, text string) {
	return n.text("wrongCodes"), n.text("wrongCodesText")
}

// Test returns title and text for trying it out.
func (n Notification) Test() (title, text string) { return "Scrinium", n.text("test") }

// When says when an event starts, for someone who reads it at now. Both are in
// the time zone of the user.
func (n Notification) When(start, now time.Time, allDay bool) string {
	day := ""
	switch start.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		day = n.text("today")
	case now.AddDate(0, 0, 1).Format(time.DateOnly):
		day = n.text("tomorrow")
	default:
		weekday := n.l.Text("notification.weekday", locale.Args{"weekday": strings.ToLower(start.Format("Mon"))})
		day = n.l.Text("notification.day", locale.Args{"weekday": weekday, "date": start.Format(n.text("date"))})
	}
	if allDay {
		return day
	}
	return n.l.Text("notification.when", locale.Args{"day": day, "time": start.Format(n.text("time"))})
}

// Title is the title of an event, or something in its place.
func (n Notification) Title(title string) string {
	if title == "" {
		return n.text("noTitle")
	}
	return title
}

// Birthday is the title for one. The age is 0 if nobody knows it.
func (n Notification) Birthday(name string, age int) string {
	if age == 0 {
		return n.l.Text("notification.birthday", locale.Args{"name": name})
	}
	return n.l.Text("notification.birthdayAge", locale.Args{"name": name, "age": age})
}

// Reminder is the title if a notification may not say what the event is.
func (n Notification) Reminder() string { return n.text("reminder") }

// TaskReminder is the same for a task.
func (n Notification) TaskReminder() string { return n.text("taskReminder") }

// Due says when a task is due.
func (n Notification) Due(when string) string {
	return n.l.Text("notification.due", locale.Args{"when": when})
}

func (n Notification) about(what, title, when string) string {
	return n.l.Text("notification."+what, locale.Args{"title": n.Title(title), "when": when})
}

// Invited, Changed and Cancelled say what an organizer has done.
func (n Notification) Invited(title, when string) string   { return n.about("invited", title, when) }
func (n Notification) Changed(title, when string) string   { return n.about("changed", title, when) }
func (n Notification) Cancelled(title, when string) string { return n.about("cancelled", title, when) }

// Answered says what a participant has answered. It is empty for anything else
// than an answer.
func (n Notification) Answered(status, title, when string) string {
	switch status {
	case "accepted", "tentative", "declined":
		return n.about(status, title, when)
	}
	return ""
}
