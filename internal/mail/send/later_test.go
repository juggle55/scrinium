package send

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

func (e *env) schedule(to string, at time.Time) (draftID, id int64) {
	e.t.Helper()
	draftID = e.draft(to)
	id, err := e.service.Queue(context.Background(), userID, 0, draftID, When{At: at})
	e.must(err)
	return draftID, id
}

// shift moves the time of a message, as if the clock had gone on.
func (e *env) shift(id int64, at time.Time) {
	e.t.Helper()
	_, err := e.db.Exec(`UPDATE outbox SET send_at = ?1, next_attempt_at = ?1 WHERE id = ?2`, db.Timestamp(at), id)
	e.must(err)
}

func TestSendLater(t *testing.T) {
	e := newEnv(t)
	e.must(e.service.Start())
	at := time.Now().Add(1500 * time.Millisecond)
	draft, _ := e.schedule("bob@x.test", at)
	time.Sleep(300 * time.Millisecond)
	list := e.outbox()
	if len(list) != 1 || list[0].State != Queued || list[0].ScheduledAt != db.Timestamp(at) || !list[0].Editable || list[0].Blocked != nil {
		t.Fatalf("outbox = %+v", list)
	}
	if _, err := e.service.Queue(context.Background(), userID, 0, draft, When{At: at}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a second window schedules it as well: %v", err)
	}
	// Until then, everything is looked up anew.
	_, err := e.store.ChangeSender(context.Background(), userID, e.account, e.sender, accounts.SenderChange{Name: ptr("New Name")})
	e.must(err)
	e.wait("sent", empty)
	if early := time.Until(at); early > 0 {
		t.Errorf("sent %v too early", early)
	}
	m := mime.Parse([]byte(e.received[0].data))
	if m.Date.Before(at.Truncate(time.Second)) || m.From[0].Name != "New Name" || e.drafts() != 0 {
		t.Errorf("date %v, want %v; from %+v", m.Date, at, m.From)
	}
}

func ptr[T any](v T) *T { return &v }

func TestProblemsShowWhenScheduling(t *testing.T) {
	e := newEnv(t)
	ctx, id := context.Background(), e.draft("nobody")
	var wrong *invalid.Error
	if _, err := e.service.Queue(ctx, userID, 0, id, When{At: time.Now().Add(time.Hour)}); !errors.As(err, &wrong) || !strings.Contains(err.Error(), "nobody") {
		t.Errorf("a wrong address: %v", err)
	}
	e.must(e.service.UpdateDraft(ctx, userID, id, Content{SenderID: e.sender, To: "bob@x.test"}))
	for _, at := range []time.Time{time.Now().Add(-time.Hour), time.Now().Add(2 * 366 * 24 * time.Hour)} {
		if _, err := e.service.Queue(ctx, userID, 0, id, When{At: at}); !errors.As(err, &wrong) {
			t.Errorf("%v: %v", at, err)
		}
	}
}

func TestRestartAroundTheTime(t *testing.T) {
	for _, c := range []struct {
		name  string
		since time.Duration // from the time until the restart
		want  State         // empty for sent
	}{
		{"before", -time.Hour, Queued},
		{"at", 0, ""},
		{"after", 23 * time.Hour, ""},
		{"a day later", 25 * time.Hour, Failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			_, id := e.schedule("bob@x.test", time.Now().Add(time.Hour))
			e.service.Close()
			e.shift(id, time.Now().Add(-c.since))
			e.newService()
			e.must(e.service.Start())
			if c.want == "" {
				e.wait("sent", empty)
				return
			}
			time.Sleep(100 * time.Millisecond)
			list := e.wait(c.name, in(c.want))
			if len(e.received) != 0 {
				t.Fatal("sent")
			}
			if c.want == Failed {
				if list[0].Error[0].Code != "tooLateToSend" {
					t.Errorf("error = %+v", list[0].Error)
				}
				e.must(e.service.Retry(context.Background(), userID, 0, id)) // the user still wants it
				e.wait("sent", empty)
			}
		})
	}
}

func TestAnotherTime(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.must(e.service.Start())
	_, id := e.schedule("bob@x.test", time.Now().Add(time.Hour))
	var wrong *invalid.Error
	if err := e.service.Reschedule(ctx, userID, 0, id, time.Now().Add(-time.Hour)); !errors.As(err, &wrong) {
		t.Errorf("in the past: %v", err)
	}
	if err := e.service.Reschedule(ctx, 2, 0, id, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob: %v", err)
	}
	e.must(e.service.Reschedule(ctx, userID, 0, id, time.Now().Add(100*time.Millisecond)))
	e.wait("sent", empty)
	if err := e.service.Reschedule(ctx, userID, 0, id, time.Now().Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Errorf("after it was sent: %v", err)
	}
}

func TestWhatKeepsAScheduledMessage(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	shop := e.addSender(accounts.NewSender{Address: "shop@x.test"})
	d := e.draft("bob@x.test")
	e.must(e.service.UpdateDraft(ctx, userID, d, Content{SenderID: shop, To: "bob@x.test"}))
	id, err := e.service.Queue(ctx, userID, 0, d, When{At: time.Now().Add(time.Hour)})
	e.must(err)
	blocked := func() string {
		if b := e.outbox()[0].Blocked; b != nil {
			return b[0].Code
		}
		return ""
	}
	enable := func(on bool) {
		_, err := e.store.Update(ctx, userID, e.account, func(s *accounts.Settings) error { s.Enabled = on; return nil }, accounts.Passwords{})
		e.must(err)
		e.service.AccountChanged(userID, e.account)
	}
	e.must(e.service.Start())
	enable(false)
	if got := blocked(); got != "waitsForAccount" {
		t.Errorf("paused: %q", got)
	}
	e.shift(id, time.Now().Add(-time.Second))
	e.service.poke()
	time.Sleep(100 * time.Millisecond)
	if !in(Queued)(e.outbox()) {
		t.Error("sent from a paused account")
	}
	e.shift(id, time.Now().Add(time.Hour))
	enable(true)
	if got := blocked(); got != "" {
		t.Errorf("resumed: %q", got)
	}

	e.must(e.store.RemoveSender(ctx, userID, e.account, shop))
	if got := blocked(); got != "waitsForSender" {
		t.Errorf("without the address: %q", got)
	}
	e.shift(id, time.Now().Add(-time.Second))
	e.service.poke()
	list := e.wait("not sent", in(Failed))
	if list[0].Error[0].Code != "noSender" || len(e.received) != 0 {
		t.Errorf("outbox = %+v", list)
	}
	back, err := e.service.Edit(ctx, userID, id)
	e.must(err)
	if back != d {
		t.Error("another draft")
	}
}

func TestTakingBack(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.must(e.service.Start())
	d := e.draft("bob@x.test")
	id, err := e.service.Queue(ctx, userID, 0, d, When{Wait: 300 * time.Millisecond})
	e.must(err)
	back, err := e.service.Edit(ctx, userID, id)
	e.must(err)
	if got, err := e.service.Draft(ctx, userID, back); err != nil || back != d || got.Text != "Hello" {
		t.Errorf("draft = %+v, %v", got, err)
	}
	time.Sleep(400 * time.Millisecond)
	if len(e.received) != 0 {
		t.Error("sent although it was taken back")
	}
	_, err = e.service.Queue(ctx, userID, 0, d, When{Wait: 50 * time.Millisecond}) // nobody has to do anything
	e.must(err)
	e.wait("sent", empty)
}

// In the last moment, it either comes back or was sent.
func TestTakingBackInTheLastMoment(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.must(e.service.Start())
	const n, wait = 40, 60 * time.Millisecond
	taken := 0
	for i := range n {
		d := e.draft("bob@x.test")
		id, err := e.service.Queue(ctx, userID, 0, d, When{Wait: wait})
		e.must(err)
		before := e.receivedCount()
		time.Sleep(wait - 5*time.Millisecond + time.Duration(i%10)*time.Millisecond)
		var wg sync.WaitGroup
		var results [2]error // two windows
		for j := range results {
			wg.Go(func() { _, results[j] = e.service.Edit(ctx, userID, id) })
		}
		wg.Wait()
		back := 0
		for _, err := range results {
			if err == nil {
				back++
			} else if !errors.Is(err, ErrBusy) && !errors.Is(err, ErrNotFound) {
				t.Fatal(err)
			}
		}
		if back > 1 {
			t.Fatal("came back twice")
		}
		e.wait("settled", empty)
		sent := e.receivedCount() - before
		if sent+back != 1 {
			t.Fatalf("sent %d times and came back %d times", sent, back)
		}
		if _, err := e.service.Draft(ctx, userID, d); (err == nil) != (back == 1) {
			t.Fatalf("draft: %v, came back %d times", err, back)
		}
		taken += back
	}
	t.Logf("%d of %d came back", taken, n)
}

func (e *env) receivedCount() int { e.mu.Lock(); defer e.mu.Unlock(); return len(e.received) }

func TestLettersDoNotWait(t *testing.T) {
	e := newEnv(t)
	e.must(e.service.QueueLetters(context.Background(), userID, e.sender, Letter{Outgoing: mime.Outgoing{To: []mime.Address{{Addr: "bob@x.test"}}, Subject: "Accepted"}}))
	if at, err := time.Parse(time.RFC3339, e.outbox()[0].NextAttemptAt); err != nil || time.Until(at) > 0 {
		t.Errorf("waits until %v, %v", at, err)
	}
}

// TestWaitsForAnAnswer looks at what sending leaves behind for package later.
func TestWaitsForAnAnswer(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.must(e.service.Start())
	awaited := func() (due []time.Time) {
		rows, err := e.db.Query(`SELECT due_at FROM awaited WHERE account_id = ? AND message_id <> '' ORDER BY id`, e.account)
		e.must(err)
		defer rows.Close()
		for rows.Next() {
			var s string
			e.must(rows.Scan(&s))
			at, err := time.Parse(time.RFC3339, s)
			e.must(err)
			due = append(due, at)
		}
		return due
	}
	remind := func(r *Remind) int64 {
		id := e.draft("bob@x.test")
		e.must(e.service.UpdateDraft(ctx, userID, id, Content{SenderID: e.sender, To: "bob@x.test", Subject: "?", Remind: r}))
		d, err := e.service.Draft(ctx, userID, id)
		e.must(err)
		if (d.Remind == nil) != (r == nil) {
			t.Fatalf("stored %+v, not %+v", d.Remind, r)
		}
		return id
	}
	const threeDays = 3 * 24 * 3600
	for _, r := range []*Remind{nil, {AfterSeconds: threeDays}} {
		_, err := e.service.Queue(ctx, userID, 0, remind(r), When{})
		e.must(err)
		e.wait("sent", empty)
	}
	if due := awaited(); len(due) != 1 || time.Until(due[0].Add(-threeDays*time.Second)).Abs() > 5*time.Second {
		t.Errorf("%v", due)
	}
	// It counts from when it is really sent.
	later := time.Now().Add(1200 * time.Millisecond)
	_, err := e.service.Queue(ctx, userID, 0, remind(&Remind{AfterSeconds: threeDays}), When{At: later})
	e.must(err)
	if len(awaited()) != 1 {
		t.Error("it waits before it was sent")
	}
	e.wait("sent", empty)
	if due := awaited(); len(due) != 2 || due[1].Before(later.Add(threeDays*time.Second).Truncate(time.Millisecond)) {
		t.Errorf("%v, sent at %v", due, later)
	}
	// Never before that.
	at := time.Now().Add(time.Hour)
	id := remind(&Remind{At: at.Format(time.RFC3339)})
	var wrong *invalid.Error
	if _, err := e.service.Queue(ctx, userID, 0, id, When{At: at.Add(time.Hour)}); !errors.As(err, &wrong) {
		t.Error(err)
	}
	for _, r := range []Remind{{AfterSeconds: -1}, {AfterSeconds: 1 << 40}, {At: "tomorrow"}} {
		if err := e.service.UpdateDraft(ctx, userID, id, Content{SenderID: e.sender, Remind: &r}); !errors.As(err, &wrong) {
			t.Errorf("%+v: %v", r, err)
		}
	}
	_, err = e.service.Queue(ctx, userID, 0, id, When{})
	e.must(err)
	e.wait("sent", empty)
	if due := awaited(); len(due) != 3 || !due[2].Equal(at.Truncate(time.Second)) {
		t.Errorf("%v", due)
	}
}
