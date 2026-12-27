package server

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/send"
)

// Messages after the pattern of the programs, written by hand. All of them
// invite alice on 2 March 2099, from 10 to 11 in Berlin.
const berlin = "BEGIN:VTIMEZONE\nTZID:Europe/Berlin\nBEGIN:STANDARD\nTZOFFSETFROM:+0200\nTZOFFSETTO:+0100\nDTSTART:19701025T030000\nRRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU\nEND:STANDARD\n" +
	"BEGIN:DAYLIGHT\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0200\nDTSTART:19700329T020000\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU\nEND:DAYLIGHT\nEND:VTIMEZONE\n"

const googleEvent = "BEGIN:VCALENDAR\nPRODID:-//Google Inc//Google Calendar 70.9054//EN\nVERSION:2.0\nCALSCALE:GREGORIAN\nMETHOD:REQUEST\nBEGIN:VEVENT\nDTSTART:20990302T090000Z\nDTEND:20990302T100000Z\n" +
	"DTSTAMP:20990101T000000Z\nORGANIZER;CN=Bob:mailto:bob@x.test\nUID:abc123@google.com\nATTENDEE;CUTYPE=INDIVIDUAL;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=\n TRUE;CN=alice@example.test;X-NUM-GUESTS=0:mailto:alice@example.test\n" +
	"SEQUENCE:0\nSTATUS:CONFIRMED\nSUMMARY:Büro\nTRANSP:OPAQUE\nEND:VEVENT\nEND:VCALENDAR\n"

func invitationMails() map[string]string {
	head := func(from string) string {
		return "From: Bob <" + from + ">\nTo: alice@example.test\nSubject: Invitation\nMIME-Version: 1.0\nContent-Type: "
	}
	outlook := "BEGIN:VCALENDAR\nMETHOD:REQUEST\nPRODID:Microsoft Exchange Server 2010\nVERSION:2.0\nBEGIN:VTIMEZONE\nTZID:W. Europe Standard Time\nBEGIN:STANDARD\nDTSTART:16010101T030000\n" +
		"TZOFFSETFROM:+0200\nTZOFFSETTO:+0100\nRRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=10\nEND:STANDARD\nBEGIN:DAYLIGHT\nDTSTART:16010101T020000\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0200\n" +
		"RRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=3\nEND:DAYLIGHT\nEND:VTIMEZONE\nBEGIN:VEVENT\nORGANIZER;CN=Bob:mailto:bob@x.test\nATTENDEE;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=TRUE;CN=Alice:mailto:alice@example.test\n" +
		"DESCRIPTION;LANGUAGE=de-DE:\\n\nUID:040000008200E00074C5B7101A82E008\nSUMMARY;LANGUAGE=de-DE:Büro\nDTSTART;TZID=W. Europe Standard Time:20990302T100000\nDTEND;TZID=W. Europe Standard Time:20990302T110000\n" +
		"CLASS:PUBLIC\nPRIORITY:5\nDTSTAMP:20990101T000000Z\nTRANSP:OPAQUE\nSTATUS:CONFIRMED\nSEQUENCE:0\nX-MICROSOFT-CDO-BUSYSTATUS:TENTATIVE\nBEGIN:VALARM\nDESCRIPTION:REMINDER\nTRIGGER;RELATED=START:-PT15M\nACTION:DISPLAY\nEND:VALARM\nEND:VEVENT\nEND:VCALENDAR\n"
	event := func(product, uid string) string {
		return "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:" + product + "\nMETHOD:REQUEST\n" + berlin + "BEGIN:VEVENT\nUID:" + uid + "\nDTSTAMP:20990101T000000Z\nSUMMARY:Büro\nDTSTART;TZID=Europe/Berlin:20990302T100000\n" +
			"DTEND;TZID=Europe/Berlin:20990302T110000\nORGANIZER;CN=Bob:mailto:bob@x.test\nATTENDEE;CN=Alice;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:alice@example.test\nSEQUENCE:0\nEND:VEVENT\nEND:VCALENDAR\n"
	}
	return map[string]string{
		"Google": head("bob@x.test") + "multipart/mixed; boundary=m\n\n--m\nContent-Type: multipart/alternative; boundary=a\n\n--a\nContent-Type: text/plain; charset=UTF-8\n\nYou are invited\n--a\nContent-Type: text/html; charset=UTF-8\n\n<p>You are invited</p>\n" +
			"--a\nContent-Type: text/calendar; charset=\"UTF-8\"; method=REQUEST\nContent-Transfer-Encoding: 8bit\n\n" + googleEvent + "--a--\n--m\nContent-Type: application/ics; name=\"invite.ics\"\nContent-Disposition: attachment; filename=\"invite.ics\"\nContent-Transfer-Encoding: base64\n\n" +
			base64.StdEncoding.EncodeToString([]byte(googleEvent)) + "\n--m--\n",
		"Outlook": head("bob@x.test") + "multipart/alternative; boundary=a\n\n--a\nContent-Type: text/plain; charset=\"iso-8859-1\"\n\nHi\n--a\nContent-Type: text/calendar; charset=\"utf-8\"; method=REQUEST\nContent-Transfer-Encoding: base64\n\n" +
			base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(outlook, "\n", "\r\n"))) + "\n--a--\n",
		"Apple": head("bob@x.test") + "multipart/alternative; boundary=a\n\n--a\nContent-Type: text/plain\n\nHi\n--a\nContent-Type: multipart/mixed; boundary=m\n\n--m\nContent-Type: text/html\n\n<p>Hi</p>\n--m\nContent-Type: text/calendar; method=REQUEST; name=iCal-1.ics; charset=utf-8\n" +
			"Content-Disposition: attachment; filename=iCal-1.ics\n\n" + event("-//Apple Inc.//macOS 15.0//EN", "8A1F") + "--m--\n--a--\n",
		"Thunderbird": head("bob@x.test") + "multipart/mixed; boundary=m\n\n--m\nContent-Type: multipart/alternative; boundary=a\n\n--a\nContent-Type: text/plain; charset=UTF-8\n\nHi\n--a\nContent-Type: text/calendar; method=REQUEST; charset=UTF-8\nContent-Transfer-Encoding: 8bit\n\n" +
			event("-//Mozilla.org/NONSGML Mozilla Calendar V1.1//EN", "tb-1") + "--a--\n--m\nContent-Type: application/ics; name=\"invite.ics\"\n\nx\n--m--\n",
		"Nextcloud": strings.Replace(head("noreply@cloud.x.test"), "Subject", "Reply-To: bob@x.test\nSubject", 1) + "multipart/mixed; boundary=m\n\n--m\nContent-Type: text/plain; charset=utf-8\n\nHi\n--m\nContent-Type: text/calendar; charset=UTF-8; method=REQUEST; name=event.ics\nContent-Disposition: attachment; filename=event.ics\n\n" +
			event("-//Nextcloud calendar v5.0//EN", "nc-1") + "--m--\n",
	}
}

func TestInvitationsAPI(t *testing.T) {
	t.Parallel()
	mails := invitationMails()
	var names, raw []string
	for name, m := range mails {
		names, raw = append(names, name), append(raw, m)
	}
	names, raw = append(names, "none"), append(raw, "From: bob@x.test\nSubject: x\n\nHi")
	s, ids := openServer(t, raw...)
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	const timeZone = "?timeZone=Europe/Berlin"
	path := func(i int) string { return fmt.Sprintf("/api/v1/messages/%d/invitation", ids[i]) }
	get := func(i int) *calendar.Invitation {
		t.Helper()
		v := decode[calendar.Invitation](t, s.call(s.alice, "GET", path(i)+timeZone, "", 200))
		return &v
	}

	// Without a calendar, the event can be seen.
	s.withCalendar(testBox(t), "")
	if v := get(0); v.State != calendar.InvitationNew || v.Event.Title != "Büro" || v.CalendarID != 0 {
		t.Errorf("without a calendar: %+v", v)
	}
	s.withCalendar(testBox(t), sim.URL)
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davPassword), 200)
	work := s.waitCalendars(s.alice, davstore.Idle, "Work").Calendars[0].ID

	for i, name := range names {
		opened := decode[messageResponse](t, s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages/", ids[i]), "", 200))
		if name == "none" {
			if opened.Invitation {
				t.Error("an invitation in a message without one")
			}
			s.call(s.alice, "GET", path(i)+timeZone, "", 404)
			continue
		}
		v := get(i)
		if !opened.Invitation || len(opened.Attachments) == 0 || v.Kind != ics.MethodRequest || v.State != calendar.InvitationNew || v.Event.Start != "2099-03-02T09:00:00Z" || v.Event.End != "2099-03-02T10:00:00Z" ||
			v.Event.Title != "Büro" || v.Mine == nil || v.CalendarID != work || !v.CanAnswer {
			t.Errorf("%s: %+v %+v", name, v, v.Event)
			continue
		}
		if want := map[bool]calendar.Doubt{true: calendar.OtherSender}[name == "Nextcloud"]; v.Doubt != want {
			t.Errorf("%s: doubt %q", name, v.Doubt)
		}
		s.call(s.bob, "GET", path(i)+timeZone, "", 404)
		s.call(s.bob, "POST", path(i)+timeZone, `{"decision":"accepted"}`, 404)
		s.call(nil, "POST", path(i)+timeZone, `{"decision":"accepted"}`, 401)
		answer := fmt.Sprintf(`{"decision":"accepted","calendarId":%d,"comment":"Käse","language":"de"}`, work)
		if a := decode[answeredInvitation](t, s.call(s.alice, "POST", path(i)+timeZone, answer, 200)); a.Warning != nil {
			t.Errorf("%s: %s", name, a.Warning)
		}
		s.call(s.alice, "POST", path(i)+timeZone, answer, 409) // a second click

		// The mail, as the organizer gets it.
		var sent []byte
		if err := s.db.QueryRow(`SELECT message FROM outbox ORDER BY id DESC LIMIT 1`).Scan(&sent); err != nil {
			t.Fatal(err)
		}
		m := mime.Parse(sent)
		data, method, ok := m.Invitation()
		reply, err := ics.ReadInvitation(data, method)
		if !ok || err != nil || method != "REPLY" || !strings.Contains(string(sent), "multipart/alternative") {
			t.Fatalf("%s: %v\n%s", name, err, sent)
		}
		if m.Subject != "Zugesagt: Büro" || m.To[0].Addr != "bob@x.test" || m.From[0].Addr != "alice@example.test" ||
			m.Text != "alice@example.test hat die Einladung angenommen.\n\nBüro\n02.03.2099, 10:00 (CET)\n\nKäse\n" || reply.Comment() != "Käse" {
			t.Errorf("%s: %q to %+v: %q", name, m.Subject, m.To, m.Text)
		}
	}
	outbox := decode[[]send.Item](t, s.call(s.alice, "GET", "/api/v1/outbox", "", 200))
	if len(outbox) != len(mails) || outbox[0].Editable || outbox[0].To != "bob@x.test" {
		t.Fatalf("outbox = %+v", outbox)
	}
	item := fmt.Sprint("/api/v1/outbox/", outbox[0].ID)
	s.call(s.alice, "POST", item+"/edit", "", 404)
	s.call(s.alice, "POST", item+"/retry", "", 204)
	s.call(s.alice, "DELETE", item, "", 204)

	// Another answer from the calendar.
	e := get(0).Stored
	event := fmt.Sprintf("/api/v1/calendar/events/%d/answer%s", e.EventID, timeZone)
	s.call(s.bob, "POST", event, fmt.Sprintf(`{"decision":"declined","etag":%q}`, e.ETag), 409)
	s.call(s.alice, "POST", event, `{"decision":"declined","etag":"old"}`, 409)
	s.call(s.alice, "POST", event, fmt.Sprintf(`{"decision":"update","etag":%q}`, e.ETag), 400)
	s.call(s.alice, "POST", event, fmt.Sprintf(`{"decision":"declined","keep":true,"etag":%q}`, e.ETag), 200)
	if got := get(0); got.Mine.Status != "declined" || !got.Stored.Declined {
		t.Errorf("declined: %+v", got.Mine)
	}

	// The calendar has it, but the outbox does not take the answer.
	if _, err := s.db.Exec(`CREATE TRIGGER full BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT, 'x'); END`); err != nil {
		t.Fatal(err)
	}
	e = get(0).Stored
	if a := decode[answeredInvitation](t, s.call(s.alice, "POST", event, fmt.Sprintf(`{"decision":"accepted","etag":%q}`, e.ETag), 200)); a.Warning == nil {
		t.Error("no warning that the answer was not sent")
	}
}
