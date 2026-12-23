package mailsync

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

const sentMessage = "Message-ID: <sent@test>\r\nFrom: alice@example.test\r\nTo: Zoe <zoe@x.test>\r\nSubject: sent\r\n\r\nHello\r\n"

func TestSaveSent(t *testing.T) {
	e := newEnv(t)
	e.manager.opts.Poll = time.Hour // so that only SaveSent makes it look
	e.start(password)
	e.eventuallyState(Idle)
	save := func() {
		t.Helper()
		e.must(e.manager.SaveSent(context.Background(), e.account.ID, []byte(sentMessage), "sent@test"))
	}
	save() // creates the folder
	e.eventuallyList("Sent", "sent")
	save() // is there already
	st, err := e.client("INBOX").Select("Sent", nil).Wait()
	e.must(err)
	if st.NumMessages != 1 {
		t.Errorf("%d copies", st.NumMessages)
	}
}

func TestSaveSentUsesTheExistingFolder(t *testing.T) {
	e := newEnv(t)
	e.must(e.user.Create("Gesendet", nil))
	e.start(password)
	e.must(e.manager.SaveSent(context.Background(), e.account.ID, []byte(sentMessage), "sent@test"))
	e.eventuallyList("Gesendet", "sent")
}

func TestSaveSentOnRealServers(t *testing.T) {
	for _, s := range []struct {
		env, user, password string
		port                int
	}{
		{"SCRINIUM_TEST_GREENMAIL", "", "x", 3143}, {"SCRINIUM_TEST_DOVECOT", "", "pass", 31143},
	} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			e := newEnv(t)
			e.addr.Port = s.port
			e.start(s.password)
			_, err := e.db.Exec(`UPDATE accounts SET username = ?`, "sent-"+strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
			e.must(err)
			for range 2 {
				e.must(e.manager.SaveSent(context.Background(), e.account.ID, []byte(sentMessage), "sent@test"))
			}
			e.manager.Refresh(e.account.ID)
			e.eventuallyList("Sent", "sent")
		})
	}
}
