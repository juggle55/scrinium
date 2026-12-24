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
