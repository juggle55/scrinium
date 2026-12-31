package pgp

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth/authtest"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/secrets"
)

// newService has alice (1) and bob (2).
func newService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	must(t, err)
	t.Cleanup(func() { database.Close() })
	authtest.AddUser(t, database, "alice")
	authtest.AddUser(t, database, "bob")
	box, err := secrets.New(make([]byte, 32))
	must(t, err)
	return New(database, box), database
}

const (
	alice, bob     = 1, 2
	aliceAt, bobAt = "alice@example.test", "bob@example.test"
)

// exchange gives both a key, and each the one of the other. Sessions have the number of their user times ten.
func exchange(t *testing.T, s *Service) {
	t.Helper()
	ctx := t.Context()
	must(t, s.Generate(ctx, alice, 10, "Alice", []string{aliceAt}, passphrase))
	must(t, s.Generate(ctx, bob, 20, "Bob", []string{bobAt}, passphrase))
	a, err := s.Own(ctx, alice, 10)
	must(t, err)
	b, err := s.Own(ctx, bob, 20)
	must(t, err)
	_, err = s.AddOthers(ctx, alice, []byte(b[0].Public), "", FromFile, false)
	must(t, err)
	_, err = s.AddOthers(ctx, bob, []byte(a[0].Public), aliceAt, FromMail, false)
	must(t, err)
}

// letter is from alice, sealed as she wants.
func letter(t *testing.T, s *Service, w Wish) *mime.Message {
	t.Helper()
	w.From = aliceAt
	seal, key, err := s.Sealer(t.Context(), alice, 10, w)
	must(t, err)
	raw, err := mime.Outgoing{MessageID: "1@x.test", Date: time.Now(), From: mime.Address{Addr: aliceAt}, To: []mime.Address{{Addr: bobAt}}, Subject: "Hi", Text: "Secret", Attachments: []mime.Attachment{key}}.Build()
	must(t, err)
	raw, err = seal.Seal(raw)
	must(t, err)
	if w.Encrypt == bytes.Contains(raw, []byte("Secret")) {
		t.Fatalf("%s", raw)
	}
	return mime.Parse(raw)
}

func TestReadingAndWriting(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	exchange(t, s)
	ctx := t.Context()
	for name, w := range map[string]Wish{
		"both":      {To: []string{"Bob@Example.test"}, Encrypt: true, Sign: true},
		"encrypted": {To: []string{bobAt}, Encrypt: true},
		"signed":    {To: []string{bobAt, "nobody@example.test"}, Sign: true},
	} {
		m := letter(t, s, w)
		for who, session := range map[int64]int64{alice: 10, bob: 20} { // alice in her Sent folder
			got, p, err := s.Reveal(ctx, who, session, m)
			want := Protection{Verified: w.Sign && who == alice}
			if w.Encrypt {
				want.State = Open
			}
			if w.Sign {
				want.Signature = Valid
			}
			if err != nil || p != want || got.Text != "Secret\n" && got.Text != "Secret" || len(got.Parts) != 1 || got.Parts[0].Type != "application/pgp-keys" || got.Secret != w.Encrypt {
				t.Errorf("%s, for %d: %+v, %+v, %v", name, who, got, p, err)
			}
			if again, p2, _ := s.Reveal(ctx, who, session, m); w.Encrypt && again != got || p2 != p {
				t.Errorf("%s: it was opened twice", name)
			}
		}
	}
	others, err := s.Others(ctx, bob)
	must(t, err)
	if len(others) != 1 || others[0].Address != aliceAt || others[0].Source != FromMail || others[0].Verified || !others[0].Usable {
		t.Errorf("%+v", others)
	}
	m := letter(t, s, Wish{To: []string{bobAt}, Encrypt: true, Sign: true})
	must(t, s.SetVerified(ctx, bob, others[0].ID, true))
	if _, p, _ := s.Reveal(ctx, bob, 20, m); !p.Verified {
		t.Errorf("after comparing: %+v", p)
	}

	// Another login of bob, one of someone else, and one that has ended.
	for _, session := range []int64{21, 10} {
		if got, p, err := s.Reveal(ctx, bob, session, m); err != nil || p != (Protection{State: Locked}) || got.Text != "" {
			t.Errorf("session %d: %+v, %+v, %v", session, got, p, err)
		}
	}
	s.Lock(20)
	if _, p, _ := s.Reveal(ctx, bob, 20, m); p.State != Locked {
		t.Errorf("locked: %+v", p)
	}
	must(t, s.Unlock(ctx, bob, 20, passphrase))
	if _, p, _ := s.Reveal(ctx, bob, 20, m); p.State != Open || p.Signature != Valid {
		t.Errorf("unlocked: %+v", p)
	}
	must(t, s.DeleteOther(ctx, bob, others[0].ID))
	if _, p, _ := s.Reveal(ctx, bob, 20, m); p.State != Open || p.Signature != Unknown {
		t.Errorf("without the key of alice: %+v", p)
	}
}

func TestWhatCannotBeRead(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	exchange(t, s)
	ctx := t.Context()
	m := letter(t, s, Wish{To: []string{aliceAt}, Encrypt: true, Sign: true})
	if _, p, _ := s.Reveal(ctx, bob, 20, m); p != (Protection{State: NoKey}) {
		t.Errorf("not for bob: %+v", p)
	}
	broken := *m
	broken.Envelope.Data = m.Envelope.Data[:len(m.Envelope.Data)/2]
	if got, p, _ := s.Reveal(ctx, alice, 10, &broken); p != (Protection{State: Broken}) || got.Text != "" {
		t.Errorf("broken: %+v", p)
	}
	if _, p, _ := s.Reveal(ctx, alice, 10, &mime.Message{Envelope: mime.Envelope{Kind: mime.SMIME}}); p != (Protection{State: SMIME}) {
		t.Errorf("S/MIME: %+v", p)
	}
	plain := &mime.Message{Text: "Hi"}
	if got, p, err := s.Reveal(ctx, alice, 10, plain); got != plain || p != (Protection{}) || err != nil {
		t.Errorf("ordinary: %+v, %v", p, err)
	}
}

// Bob signs with his own key, and says that he is alice.
func TestSignatureOfSomeoneElse(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	exchange(t, s)
	for _, w := range []Wish{{To: []string{bobAt}, Sign: true}, {To: []string{bobAt}, Sign: true, Encrypt: true}} {
		m := *letter(t, s, w)
		m.From = []mime.Address{{Name: aliceAt, Addr: "boss@example.test"}}
		if _, p, _ := s.Reveal(t.Context(), bob, 20, &m); p.Signature != OtherSender || p.Verified {
			t.Errorf("%+v", p)
		}
		m.From = append(m.From, mime.Address{Addr: aliceAt})
		if _, p, _ := s.Reveal(t.Context(), bob, 20, &m); p.Signature != OtherSender {
			t.Errorf("two senders: %+v", p)
		}
	}
	m := *letter(t, s, Wish{To: []string{bobAt}, Sign: true})
	m.Envelope.Data = bytes.Replace(m.Envelope.Data, []byte("Secret"), []byte("secret"), 1)
	if _, p, _ := s.Reveal(t.Context(), bob, 20, &m); p.Signature != Wrong {
		t.Errorf("changed: %+v", p)
	}
}

func TestWhatCannotBeSealed(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	exchange(t, s)
	ctx := t.Context()
	var wrong *invalid.Error
	if _, _, err := s.Sealer(ctx, alice, 10, Wish{From: aliceAt, To: []string{bobAt, "x@example.test", "y@example.test"}, Encrypt: true}); !errors.As(err, &wrong) || !strings.Contains(err.Error(), "x@example.test, y@example.test") {
		t.Errorf("without keys: %v", err)
	}
	if _, _, err := s.Sealer(ctx, alice, 10, Wish{From: "other@example.test", To: []string{bobAt}, Encrypt: true}); err != ErrNoOwnKey {
		t.Errorf("from an address without a key: %v", err)
	}
	if _, _, err := s.Sealer(ctx, alice, 11, Wish{From: aliceAt, To: []string{bobAt}, Encrypt: true, Sign: true}); err != ErrLocked {
		t.Errorf("locked: %v", err)
	}
	if _, _, err := s.Sealer(ctx, alice, 11, Wish{From: aliceAt, To: []string{bobAt}, Encrypt: true}); err != nil {
		t.Errorf("encrypting needs no passphrase: %v", err)
	}
	seal, err := s.DraftSealer(ctx, alice, aliceAt)
	must(t, err)
	raw, err := seal.Seal([]byte("Subject: x\r\nContent-Type: text/plain\r\n\r\nSecret"))
	must(t, err)
	if got, p, _ := s.Reveal(ctx, alice, 10, mime.Parse(raw)); p.State != Open || got.Text != "Secret" {
		t.Errorf("a draft: %+v", p)
	}
	if _, p, _ := s.Reveal(ctx, bob, 20, mime.Parse(raw)); p.State != NoKey {
		t.Errorf("a draft is only for alice: %+v", p)
	}
}

func TestOwnKeys(t *testing.T) {
	t.Parallel()
	s, database := newService(t)
	ctx := t.Context()
	var wrong *invalid.Error
	if err := s.Generate(ctx, alice, 10, "Alice", []string{aliceAt}, "short"); !errors.As(err, &wrong) {
		t.Errorf("a short passphrase: %v", err)
	}
	if err := s.Unlock(ctx, alice, 10, passphrase); err != ErrNotFound {
		t.Errorf("without a key: %v", err)
	}
	must(t, s.Generate(ctx, alice, 10, "Alice", []string{aliceAt}, passphrase))
	must(t, s.Generate(ctx, alice, 10, "Alice", []string{aliceAt, "work@example.test"}, "another passphrase"))
	list, err := s.Own(ctx, alice, 10)
	must(t, err)
	if len(list) != 2 || !list[0].Unlocked || !list[1].Unlocked || len(list[0].Addresses) != 2 || !strings.HasPrefix(list[0].Public, "-----BEGIN PGP PUBLIC KEY") {
		t.Fatalf("%+v", list)
	}
	if k, err := s.keyFor(ctx, alice, aliceAt); err != nil || k.Fingerprint != list[0].Fingerprint {
		t.Errorf("not the newest one: %v", err)
	}

	unlockedNow := func(session int64) (n int) {
		list, err := s.Own(ctx, alice, session)
		must(t, err)
		for _, k := range list {
			if k.Unlocked {
				n++
			}
		}
		return n
	}
	start := time.Now()
	if err := s.Unlock(ctx, alice, 11, "wrong"); err != ErrPassphrase || time.Since(start) < wrongPause || unlockedNow(11) != 0 {
		t.Errorf("wrong: %v after %v", err, time.Since(start))
	}
	must(t, s.Unlock(ctx, alice, 11, passphrase))
	if unlockedNow(11) != 1 {
		t.Error("a passphrase has opened another number of keys")
	}
	must(t, s.Unlock(ctx, alice, 11, "another passphrase"))
	if unlockedNow(11) != 2 || unlockedNow(12) != 0 {
		t.Error("not both, or for another login")
	}

	// A backup goes to another user, or comes back.
	backup, err := s.Backup(ctx, alice, list[1].ID)
	must(t, err)
	if err := s.Import(ctx, alice, 10, backup, passphrase); err != ErrKnown {
		t.Errorf("the same key again: %v", err)
	}
	if err := s.Import(ctx, bob, 20, backup, "wrong"); err != ErrPassphrase {
		t.Errorf("a wrong passphrase: %v", err)
	}
	must(t, s.Import(ctx, bob, 20, backup, passphrase))
	if _, err := s.Backup(ctx, bob, list[1].ID); err != ErrNotFound {
		t.Errorf("the key of someone else: %v", err)
	}
	if err := s.DeleteOwn(ctx, bob, list[1].ID); err != ErrNotFound {
		t.Errorf("deleting the key of someone else: %v", err)
	}
	must(t, s.DeleteOwn(ctx, alice, list[1].ID))
	if unlockedNow(11) != 1 || len(s.unlockedKeys(alice, 11)) != 1 {
		t.Error("a deleted key is still in memory")
	}

	// Without the passphrase, the database and the secret key are not enough.
	var sealed []byte
	must(t, database.QueryRow(`SELECT key_enc FROM pgp_keys WHERE user_id = 1`).Scan(&sealed))
	if bytes.Contains(sealed, []byte("PGP")) {
		t.Error("the key is not sealed")
	}
	armored, err := s.box.Open(sealed, keyContext(alice))
	must(t, err)
	for _, p := range []string{"", passphrase} {
		if _, err := ReadPrivate(armored, p, time.Now); err != ErrPassphrase {
			t.Errorf("opened with %q: %v", p, err)
		}
	}
	if err := New(database, nil).Generate(ctx, alice, 10, "", []string{aliceAt}, passphrase); err != secrets.ErrNoKey {
		t.Errorf("without a secret key: %v", err)
	}
}

func TestKeysOfEndedLogins(t *testing.T) {
	t.Parallel()
	s, database := newService(t)
	exchange(t, s)
	_, err := database.Exec(`INSERT INTO sessions (id, token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (10, x'01', 1, '', '', '2999-01-01T00:00:00.000Z'), (20, x'02', 2, '', '', '2001-01-01T00:00:00.000Z')`)
	must(t, err)
	s.sweep(t.Context())
	if len(s.unlockedKeys(alice, 10)) != 1 || len(s.unlockedKeys(bob, 20)) != 0 {
		t.Errorf("%d are open", len(s.open))
	}
	s.Forget(alice)
	if len(s.open) != 0 {
		t.Error("the keys of a deleted user are still there")
	}
}

func TestKeyOfAnotherPerson(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	ctx := t.Context()
	add := func(p Private, only string, replace bool) ([]string, error) {
		public, err := p.Public()
		must(t, err)
		return s.AddOthers(ctx, alice, public, only, FromFile, replace)
	}
	first, _ := generate(t, bobAt, "work@example.test")
	second, _ := generate(t, bobAt)
	if got, err := add(first, "", false); err != nil || !slices.Equal(got, []string{bobAt, "work@example.test"}) {
		t.Errorf("%v, %v", got, err)
	}
	list, err := s.Others(ctx, alice)
	must(t, err)
	must(t, s.SetVerified(ctx, alice, list[0].ID, true))
	if err := s.SetVerified(ctx, bob, list[0].ID, false); err != ErrNotFound {
		t.Errorf("by someone else: %v", err)
	}
	if _, err := add(first, "", false); err != nil { // the same key again
		t.Error(err)
	}
	var changed *Changed
	if _, err := add(second, "", false); !errors.As(err, &changed) || changed.Address != bobAt || changed.Before != first.Fingerprint || changed.Now != second.Fingerprint {
		t.Errorf("another key: %v", err)
	}
	if list, _ := s.Others(ctx, alice); !list[0].Verified || list[0].Fingerprint != first.Fingerprint {
		t.Errorf("it was replaced without asking: %+v", list)
	}
	_, err = add(second, bobAt, true)
	must(t, err)
	if list, _ := s.Others(ctx, alice); len(list) != 2 || list[0].Verified || list[0].Fingerprint != second.Fingerprint || list[1].Fingerprint != first.Fingerprint {
		t.Errorf("after replacing it: %+v", list)
	}
	if _, err := add(second, "someone@example.test", false); err != ErrUnusable {
		t.Errorf("for another address: %v", err)
	}
	if err := s.DeleteOther(ctx, bob, list[0].ID); err != ErrNotFound {
		t.Errorf("deleted by someone else: %v", err)
	}
}

func TestSearching(t *testing.T) {
	t.Parallel()
	// The example of the draft.
	if got := places("Joe.Doe@Example.ORG"); len(got) != 2 || got[0] != "https://openpgpkey.example.org/.well-known/openpgpkey/example.org/hu/iy9q119eutrkn8s1mk4r39qejnbu3n5q?l=Joe.Doe" ||
		got[1] != "https://example.org/.well-known/openpgpkey/hu/iy9q119eutrkn8s1mk4r39qejnbu3n5q?l=Joe.Doe" {
		t.Errorf("%v", got)
	}
	for _, bad := range []string{"", "x", "@x.test", "a@", "a@x.test/y", "a@x.test:80"} {
		if got := places(bad); got != nil {
			t.Errorf("%q: %v", bad, got)
		}
	}
	s, _ := newService(t)
	key, _ := generate(t, bobAt, "secret@example.test")
	public, err := key.Public()
	must(t, err)
	var asked []string
	files := map[string][]byte{"/" + strings.TrimPrefix(places(bobAt)[1], "https://"): unarmor(t, public)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		if data, ok := files[r.URL.RequestURI()]; ok {
			w.Write(data) //nolint:errcheck
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	s.finder = newFinder(func(netip.Addr) bool { return true }, nil)
	s.finder.base = server.URL
	must(t, s.Search(t.Context(), alice, bobAt, false))
	if list, _ := s.Others(t.Context(), alice); len(list) != 1 || list[0].Address != bobAt || list[0].Source != FromDomain || len(asked) != 2 {
		t.Errorf("%+v, asked for %v", list, asked)
	}
	// The domain has a key, but it is for someone else.
	files["/"+strings.TrimPrefix(places("eve@example.test")[0], "https://")] = public
	for _, address := range []string{"nobody@example.test", "eve@example.test"} {
		if err := s.Search(t.Context(), alice, address, false); err != ErrNotPublished {
			t.Errorf("%s: %v", address, err)
		}
	}
	// Nothing in the network of the server is asked.
	s.finder = newFinder(nil, nil)
	s.finder.base = server.URL
	if err := s.Search(context.Background(), alice, bobAt, false); err != ErrNotPublished {
		t.Errorf("a private address: %v", err)
	}
}

// GnuPG takes a message apart by the rules of RFC 3156, and not by ours.
func TestWholeMessagesWithGnuPG(t *testing.T) {
	t.Parallel()
	parts := func(raw []byte) [][]byte {
		_, after, _ := bytes.Cut(raw, []byte(`boundary="`))
		boundary, _, _ := bytes.Cut(after, []byte(`"`))
		_, body, _ := bytes.Cut(raw, []byte("\r\n\r\n"))
		all := bytes.Split(append([]byte("\r\n"), body...), append([]byte("\r\n--"), boundary...))
		var out [][]byte
		for _, p := range all[1 : len(all)-1] {
			out = append(out, bytes.TrimPrefix(p, []byte("\r\n")))
		}
		if len(out) != 2 {
			t.Fatalf("%d parts:\n%s", len(out), raw)
		}
		return out
	}
	content := func(part []byte) []byte { _, body, _ := bytes.Cut(part, []byte("\r\n\r\n")); return body }
	newGnuPG(t) // skips the test without it
	withNewKeys(t, func() error {
		g := newGnuPG(t)
		s, _ := newService(t)
		exchange(t, s)
		message := func(w Wish) [][]byte {
			t.Helper()
			w.From, w.To = aliceAt, []string{bobAt}
			seal, key, err := s.Sealer(t.Context(), alice, 10, w)
			must(t, err)
			raw, err := mime.Outgoing{MessageID: "1@x.test", Date: time.Now(), From: mime.Address{Addr: aliceAt}, To: []mime.Address{{Addr: bobAt}}, Subject: "Hi", Text: "Grüße \n-- \nAlice", Attachments: []mime.Attachment{key}}.Build()
			must(t, err)
			raw, err = seal.Seal(raw)
			must(t, err)
			return parts(raw)
		}
		for _, user := range []int64{alice, bob} {
			list, err := s.Own(t.Context(), user, 0)
			must(t, err)
			backup, err := s.Backup(t.Context(), user, list[0].ID)
			must(t, err)
			g.run(backup, "--import")
		}
		signed := message(Wish{Sign: true})
		file := filepath.Join(g.home, "part")
		must(t, os.WriteFile(file, signed[0], 0o600))
		must(t, os.WriteFile(file+".asc", content(signed[1]), 0o600))
		if _, status := g.run(nil, "--verify", file+".asc", file); !strings.Contains(status, "GOODSIG") {
			t.Errorf("signed:\n%s", status)
		}
		encrypted := message(Wish{Sign: true, Encrypt: true})
		if string(content(encrypted[0])) != "Version: 1\r\n" {
			t.Errorf("%q", encrypted[0])
		}
		out, status, err := g.try(content(encrypted[1]), "--decrypt")
		if err != nil {
			return err
		}
		if m := mime.Parse(out); !strings.Contains(status, "GOODSIG") || !strings.HasPrefix(m.Text, "Grüße") || len(m.Parts) != 1 {
			t.Errorf("encrypted: %+v\n%s", m, status)
		}
		return nil
	})
}
