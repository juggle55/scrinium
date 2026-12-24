package mailsync

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

const calendarText = "BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nSUMMARY:Büro\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

// testInvitations delivers messages of different shapes, and loads only the
// calendar object of each.
func testInvitations(t *testing.T, e *env, c *imapclient.Client, user, password string) {
	encoded := base64.StdEncoding.EncodeToString([]byte(calendarText))
	const head = "From: bob@x.test\r\nMessage-ID: <%s@x.test>\r\nSubject: %[1]s\r\nMIME-Version: 1.0\r\n"
	messages := map[string]string{
		"alternative": "Content-Type: multipart/alternative; boundary=a\r\n\r\n--a\r\nContent-Type: text/plain\r\n\r\nHi\r\n--a\r\nContent-Type: text/calendar; charset=utf-8; method=REQUEST\r\nContent-Transfer-Encoding: base64\r\n\r\n" + encoded + "\r\n--a--\r\n",
		"nested": "Content-Type: multipart/mixed; boundary=m\r\n\r\n--m\r\nContent-Type: multipart/alternative; boundary=a\r\n\r\n--a\r\nContent-Type: text/plain\r\n\r\nHi\r\n--a\r\nContent-Type: text/calendar; charset=utf-8; METHOD=request\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
			calendarText + "--a--\r\n--m\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=big\r\n\r\n" + strings.Repeat("x", 100_000) + "\r\n--m--\r\n",
		"first":    "Content-Type: multipart/mixed; boundary=m\r\n\r\n--m\r\nContent-Type: text/calendar; charset=utf-8; method=REQUEST\r\nContent-Transfer-Encoding: base64\r\n\r\n" + encoded + "\r\n--m\r\nContent-Type: text/plain\r\n\r\nHi\r\n--m--\r\n",
		"alone":    "Content-Type: text/calendar; charset=utf-8; method=REQUEST\r\nContent-Transfer-Encoding: base64\r\n\r\n" + encoded + "\r\n",
		"plain":    "Content-Type: text/plain\r\n\r\nHi\r\n",
		"nomethod": "Content-Type: text/calendar; charset=utf-8\r\n\r\n" + calendarText,
		"huge":     "Content-Type: text/calendar; charset=utf-8; method=REQUEST\r\n\r\n" + strings.Repeat("X-NOTHING:"+strings.Repeat("x", 60)+"\r\n", 16_000),
	}
	var mu sync.Mutex
	arrived := map[int64][]int{}
	e.manager.opts.Arrived = func(_, _ int64, list []Arrival) {
		mu.Lock()
		defer mu.Unlock()
		for _, m := range list {
			arrived[m.ID] = m.Invitation
		}
	}
	e.startAs(user, password)
	e.eventuallyState(Idle)
	for name, m := range messages {
		body := fmt.Sprintf(head, name) + m
		cmd := c.Append("INBOX", int64(len(body)), &imap.AppendOptions{Time: time.Now()})
		_, err := cmd.Write([]byte(body))
		e.must(err)
		e.must(cmd.Close())
		_, err = cmd.Wait()
		e.must(err)
	}
	e.eventually("arrived", func() string { mu.Lock(); defer mu.Unlock(); return fmt.Sprint(len(arrived)) }, fmt.Sprint(len(messages)))

	for name := range messages {
		id := e.ids(name)[0]
		part := arrived[id]
		if name == "plain" || name == "nomethod" || name == "huge" {
			if part != nil {
				t.Errorf("%s: an invitation in %v", name, part)
			}
			continue
		}
		if part == nil {
			t.Errorf("%s: no invitation", name)
			continue
		}
		data, method, err := e.manager.LoadInvitation(t.Context(), userID, id, part)
		if err != nil || !strings.EqualFold(method, "request") || strings.ReplaceAll(strings.TrimSpace(data), "\r", "") != strings.ReplaceAll(strings.TrimSpace(calendarText), "\r", "") {
			t.Errorf("%s at %v: %q %q %v", name, part, method, data, err)
		}
	}
	if _, _, err := e.manager.LoadInvitation(t.Context(), userID+1, e.ids("alone")[0], []int{}); err == nil {
		t.Error("another user can read it")
	}
}

func TestInvitationParts(t *testing.T) {
	e := newEnv(t)
	testInvitations(t, e, e.client("INBOX"), username, password)
}

func TestInvitationPartsOnRealServers(t *testing.T) {
	for _, s := range []struct {
		env, password string
		port          int
	}{{"SCRINIUM_TEST_GREENMAIL", "x", 3143}, {"SCRINIUM_TEST_DOVECOT", "pass", 31143}} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			e := newEnv(t)
			user := fmt.Sprint("invite", time.Now().UnixNano())
			c, err := imapclient.DialInsecure(fmt.Sprintf("localhost:%d", s.port), nil)
			e.must(err)
			defer c.Close()
			e.must(c.Login(user, s.password).Wait())
			e.addr.Port = s.port
			testInvitations(t, e, c, user, s.password)
		})
	}
}
