package push

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
)

// fakeLoader has the calendar object of every message.
type fakeLoader struct {
	data, method string
	err          error
}

func (l fakeLoader) LoadInvitation(_ context.Context, _, _ int64, _ []int) (string, string, error) {
	return l.data, l.method, l.err
}

func itip(method, organizer, more string) string {
	return "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:x\nMETHOD:" + method + "\nBEGIN:VEVENT\nUID:meeting\nDTSTAMP:20260201T000000Z\nSEQUENCE:1\nSUMMARY:Planning\n" +
		"DTSTART:20990302T090000Z\nDTEND:20990302T100000Z\nORGANIZER;CN=Ada:mailto:" + organizer + "\n" + more + "END:VEVENT\nEND:VCALENDAR\n"
}

func TestInvitationTexts(t *testing.T) {
	t.Parallel()
	const me = "ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:a@x.test\n"
	stored := "ORGANIZER;CN=Ada:mailto:x@y.test\r\nATTENDEE;PARTSTAT=ACCEPTED:mailto:a@x.test\r\n"
	mine := "ORGANIZER:mailto:a@x.test\r\nATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:x@y.test\r\n"
	start := time.Date(2099, 3, 2, 8, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name   string
		loader fakeLoader
		stored string // lines of the event in the calendar
		detail auth.NotifyDetail
		want   string
	}{
		{"new", fakeLoader{data: itip("REQUEST", "x@y.test", me), method: "REQUEST"}, "", "subject", "Invites you: Planning · Mon, 2 Mar 2099, 10:00"},
		{"changed", fakeLoader{data: itip("REQUEST", "x@y.test", me), method: "REQUEST"}, stored, "subject", "Has changed: Planning · Mon, 2 Mar 2099, 10:00"},
		{"cancelled", fakeLoader{data: itip("CANCEL", "x@y.test", me+"STATUS:CANCELLED\n"), method: "CANCEL"}, stored, "subject", "Has cancelled: Planning · Mon, 2 Mar 2099, 10:00"},
		{"answer", fakeLoader{data: itip("REPLY", "a@x.test", "ATTENDEE;PARTSTAT=ACCEPTED:mailto:x@y.test\n"), method: "REPLY"}, mine, "subject", "Accepts: Planning · Mon, 2 Mar 2099, 10:00"},
		{"answer of a stranger", fakeLoader{data: itip("REPLY", "a@x.test", "ATTENDEE;PARTSTAT=ACCEPTED:mailto:eve@y.test\n"), method: "REPLY"}, mine, "subject", "The subject"},
		{"cancelled, but never known", fakeLoader{data: itip("CANCEL", "x@y.test", me+"STATUS:CANCELLED\n"), method: "CANCEL"}, "", "subject", "The subject"},
		{"forged", fakeLoader{data: itip("REQUEST", "boss@x.test", me), method: "REQUEST"}, "", "subject", "The subject"},
		{"forged change", fakeLoader{data: itip("REQUEST", "x@y.test", me), method: "REQUEST"}, strings.Replace(stored, "x@y.test", "boss@x.test", 1), "subject", "The subject"},
		{"unreadable", fakeLoader{data: "BEGIN:VCALENDAR\n", method: "REQUEST"}, "", "subject", "The subject"},
		{"not loaded", fakeLoader{err: errors.New("no connection")}, "", "subject", "The subject"},
		{"only the sender", fakeLoader{data: itip("REQUEST", "x@y.test", me), method: "REQUEST"}, "", "sender", "New message"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := remindEnv(t)
			e.exec(`UPDATE senders SET address = 'a@x.test'`)
			e.exec(`INSERT INTO senders (account_id, address, main, is_default) SELECT 5, 'a@x.test', 1, 1 WHERE NOT EXISTS (SELECT 1 FROM senders)`)
			e.exec(`UPDATE user_settings SET notify_detail = ?`, tt.detail)
			if tt.stored != "" {
				e.put("meeting", "Planning", start, tt.stored)
			}
			e.service.loader, e.part = tt.loader, []int{2}
			ids := e.deliver("Ada: The subject")
			e.eventually(fmt.Sprintf("Ada|%s|/m/%d", tt.want, ids[0]))
			if strings.Contains(e.log.String(), "Planning") {
				t.Error("the title is in the log")
			}
		})
	}
}
