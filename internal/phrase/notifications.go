package phrase

import (
	"fmt"
	"slices"
	"strings"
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
