package shares

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
)

const alice, bob, carol = 1, 2, 3

// newTestStore has three users. Alice has one of everything that can be shared, with the
// ids 10 to 13.
func newTestStore(t *testing.T) (*Store, func(query string, args ...any)) {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', ''), (2, 'bob', ''), (3, 'carol', '')`)
	exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (10, 1, 'alice@x.test', ''); INSERT INTO logins (id, account_id, username) VALUES (10, 10, ''); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (10, 10, 'alice@x.test', '', '')`)
	exec(`INSERT INTO mailboxes (id, account_id, name) VALUES (11, 10, 'Bills'), (14, 10, 'Travel')`)
	exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (7001, 1, 'Scrinium', ''); INSERT INTO logins (id, account_id, username) VALUES (7001, 7001, ''); INSERT INTO dav_settings (account_id, login_id, builtin) VALUES (7001, 7001, 1)`)
	exec(`INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (12, 1, 7001, 'calendar', 'c', 'Work', '', 0), (13, 1, 7001, 'addressbook', 'b', 'Friends', '', 0)`)
	return NewStore(database), exec
}

var targets = []Target{{Account, 10}, {Mailbox, 11}, {Calendar, 12}, {AddressBook, 13}}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSharing(t *testing.T) {
	s, exec := newTestStore(t)
	ctx := t.Context()
	for _, target := range targets {
		must(t, s.Put(ctx, alice, target, bob, Read))
		must(t, s.Put(ctx, alice, target, bob, Write))
		must(t, s.Put(ctx, alice, target, carol, Read))
		list, onlyRead, err := s.Of(ctx, alice, target)
		if err != nil || onlyRead || fmt.Sprint(list) != "[{{2 bob} write false} {{3 carol} read false}]" {
			t.Errorf("%v: %v, %v, %v", target, list, onlyRead, err)
		}
		for what, err := range map[string]error{
			"oneself": s.Put(ctx, alice, target, alice, Read), "nobody": s.Put(ctx, alice, target, 9, Read),
		} {
			if !errors.Is(err, ErrNoGrantee) {
				t.Errorf("%v with %s: %v", target, what, err)
			}
		}
		for what, err := range map[string]error{
			"someone else's": s.Put(ctx, bob, target, carol, Read), "another kind": s.Put(ctx, alice, Target{"draft", target.ID}, bob, Read),
		} {
			if !errors.Is(err, ErrNoTarget) {
				t.Errorf("%v, %s: %v", target, what, err)
			}
		}
	}
	got, err := s.With(ctx, bob)
	if err != nil || len(got) != 4 {
		t.Fatalf("with bob: %+v, %v", got, err)
	}
	for _, r := range got {
		want := map[Kind]string{Account: "alice@x.test", Mailbox: "Bills", Calendar: "Work", AddressBook: "Friends"}[r.Kind]
		if r.Name != want || r.Owner != "alice" || r.Permission != Write || r.Hidden || (r.Account != "") != (r.Kind == Mailbox) {
			t.Errorf("%+v", r)
		}
		must(t, s.Choose(ctx, bob, r.ID, Choice{Hidden: true, Notify: true}))
		if c, err := s.Choice(ctx, bob, r.ID); err != nil || c != (Choice{Hidden: true, Notify: true}) {
			t.Errorf("%+v, %v", c, err)
		}
		if err := s.Choose(ctx, carol, r.ID, Choice{}); !errors.Is(err, ErrNoShare) {
			t.Errorf("hiding what someone else got: %v", err)
		}
	}
	// What bob has chosen stays when alice changes the permission.
	must(t, s.Put(ctx, alice, targets[1], bob, Read))
	if got, _ := s.With(ctx, bob); !got[len(got)-1].Hidden {
		t.Errorf("%+v", got)
	}
	exec(`UPDATE users SET locked = 1 WHERE id = 2`)
	if got, err := s.With(ctx, bob); err != nil || len(got) != 0 {
		t.Errorf("locked: %+v, %v", got, err)
	}
	must(t, s.Put(ctx, alice, targets[1], bob, Write)) // what is there can still change, and end
	must(t, s.End(ctx, alice, targets[1], bob))
	if err := s.End(ctx, alice, targets[1], bob); !errors.Is(err, ErrNoShare) {
		t.Errorf("ended twice: %v", err)
	}

	// Everything ends with its target. A folder with another name on the server is a new one.
	exec(`DELETE FROM mailboxes WHERE id = 11`)
	exec(`DELETE FROM dav_collections`)
	exec(`DELETE FROM accounts`)
	if got, err := s.With(ctx, carol); err != nil || len(got) != 0 {
		t.Errorf("left: %+v, %v", got, err)
	}
}

// TestTwoChangesAtOnce changes and ends the same share from several windows.
// TestIconOfAShare is that of a whole account. Whoever gets one folder sees only the owner.
func TestIconOfAShare(t *testing.T) {
	s, exec := newTestStore(t)
	for _, target := range targets {
		must(t, s.Put(t.Context(), alice, target, bob, Read))
	}
	exec(`UPDATE accounts SET icon = 'music'`)
	list, err := s.With(t.Context(), bob)
	must(t, err)
	for _, r := range list {
		if want := map[Kind]accounts.Icon{Account: accounts.IconMusic}[r.Kind]; r.Icon != want {
			t.Errorf("%s: %q", r.Kind, r.Icon)
		}
	}
	if len(list) != len(targets) {
		t.Errorf("%d shares", len(list))
	}
}

func TestTwoChangesAtOnce(t *testing.T) {
	s, _ := newTestStore(t)
	for range 20 {
		var wg sync.WaitGroup
		errs := make([]error, 6)
		for i := range errs {
			wg.Go(func() {
				switch i % 3 {
				case 0:
					errs[i] = s.Put(t.Context(), alice, targets[1], bob, Read)
				case 1:
					errs[i] = s.Put(t.Context(), alice, targets[1], bob, Write)
				default:
					if err := s.End(t.Context(), alice, targets[1], bob); !errors.Is(err, ErrNoShare) {
						errs[i] = err
					}
				}
			})
		}
		wg.Wait()
		must(t, errors.Join(errs...))
		if list, _, err := s.Of(t.Context(), alice, targets[1]); err != nil || len(list) > 1 {
			t.Fatalf("%+v, %v", list, err)
		}
	}
}

func TestLog(t *testing.T) {
	s, exec := newTestStore(t)
	ctx := t.Context()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	for _, target := range targets {
		must(t, s.Put(ctx, alice, target, bob, Write))
	}
	count := func(target Target, want int) (list []Entry) {
		t.Helper()
		list, err := s.Log(ctx, alice, target)
		if err != nil || len(list) != want {
			t.Errorf("%v: %+v, %v, want %d", target, list, err, want)
		}
		return list
	}
	for _, target := range targets {
		must(t, s.Record(ctx, alice, bob, target, Change, 2))
		must(t, s.Record(ctx, alice, alice, target, Change, 2)) // the owner
		must(t, s.Record(ctx, alice, bob, target, Change, 0))
		if e := count(target, 1)[0]; e.Who != "bob" || e.Count != 2 || e.Action != Change || e.Name == "" {
			t.Errorf("%v: %+v", target, e)
		}
	}
	// This folder is only shared with the whole account, so it is noted there.
	must(t, s.Record(ctx, alice, bob, Target{Mailbox, 14}, Trash, 1))
	if e := count(targets[0], 2)[0]; e.Name != "Travel" {
		t.Errorf("%+v", e)
	}
	if list, err := s.Log(ctx, bob, targets[0]); err != nil || len(list) != 0 {
		t.Errorf("bob sees the log of alice: %+v, %v", list, err)
	}

	must(t, s.End(ctx, alice, targets[1], bob))
	exec(`DELETE FROM users WHERE id = 2`)
	if e := count(targets[1], 1)[0]; e.Who != "bob" {
		t.Errorf("after bob is gone: %+v", e)
	}
	now = now.Add(logTime - time.Hour)
	count(targets[1], 1)
	now = now.Add(2 * time.Hour)
	count(targets[1], 0)
	var left int
	must(t, s.db.QueryRow(`SELECT COUNT(*) FROM share_log`).Scan(&left))
	if left != 0 {
		t.Errorf("%d rows are left after 90 days", left)
	}
}
