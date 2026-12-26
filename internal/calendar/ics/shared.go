package ics

import (
	"strings"

	"github.com/emersion/go-ical"
)

// ForOthers says what someone may do with an event that is shared with them. open is false
// if they must not see what it is about: a class other than PUBLIC, of any occurrence, also
// one that nobody knows (RFC 5545, section 3.8.1.3). alone is false if somebody takes part or
// has organized it, because a change would send messages in the owner's name. For
// what cannot be read, both are false.
func ForOthers(data string) (open, alone bool) { return forOthers(data, ical.CompEvent) }

// TaskForOthers is the same for a task.
func TaskForOthers(data string) (open, alone bool) { return forOthers(data, ical.CompToDo) }

func forOthers(data, component string) (open, alone bool) {
	defer func() {
		if catchPanics && recover() != nil {
			open, alone = false, false
		}
	}()
	cal, err := ical.NewDecoder(strings.NewReader(data)).Decode()
	if err != nil {
		return false, false
	}
	found := 0
	open, alone = true, true
	// Apple's programs write this for all of an object, if the server is one of theirs.
	for _, p := range cal.Props.Values("X-CALENDARSERVER-ACCESS") {
		open = open && strings.EqualFold(strings.TrimSpace(p.Value), "PUBLIC")
	}
	for _, c := range cal.Children {
		if c.Name != component {
			continue
		}
		found++
		for _, p := range c.Props.Values(ical.PropClass) {
			open = open && strings.EqualFold(strings.TrimSpace(p.Value), "PUBLIC")
		}
		if len(c.Props.Values(ical.PropAttendee))+len(c.Props.Values(ical.PropOrganizer)) > 0 {
			alone = false
		}
	}
	return open && found > 0, alone && found > 0
}
