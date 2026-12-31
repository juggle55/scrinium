package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/send"
)

const keyPassword = "correct horse battery"

func (s *accountServer) makeKey(who *http.Cookie, address string) keyList {
	s.t.Helper()
	return decode[keyList](s.t, s.call(who, "POST", "/api/v1/keys", inBody(newKey{[]string{address}, keyPassword}), 200))
}

func TestKeysAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.addMail(s.alice, "alice", 1)
	if l := decode[keyList](t, s.call(s.alice, "GET", "/api/v1/keys", "", 200)); len(l.Own)+len(l.Others) != 0 || l.Own == nil || l.Others == nil || l.Problem != nil {
		t.Errorf("before: %+v", l)
	}
	for _, body := range []newKey{{nil, keyPassword}, {[]string{"someone@else.test"}, keyPassword}, {[]string{"alice@example.test", "someone@else.test"}, keyPassword}} {
		hasCode(t, s.call(s.alice, "POST", "/api/v1/keys", inBody(body), 400), "keyAddresses")
	}
	hasCode(t, s.call(s.alice, "POST", "/api/v1/keys", inBody(newKey{[]string{"alice@example.test"}, "short"}), 400), "passphraseLength")
	l := s.makeKey(s.alice, "Alice@example.test")
	if len(l.Own) != 1 || !l.Own[0].Unlocked || l.Own[0].Addresses[0] != "alice@example.test" {
		t.Fatalf("%+v", l)
	}
	one := fmt.Sprint("/api/v1/keys/", l.Own[0].ID)

	// Each login has to enter the passphrase.
	other := s.login("alice")
	unlocked := func(who *http.Cookie) bool {
		return decode[keyList](t, s.call(who, "GET", "/api/v1/keys", "", 200)).Own[0].Unlocked
	}
	if unlocked(other) || !unlocked(s.alice) {
		t.Error("another login can use the key")
	}
	hasCode(t, s.call(other, "POST", "/api/v1/keys/unlock", `{"passphrase":"wrong"}`, 400), "wrongPassphrase")
	s.call(other, "POST", "/api/v1/keys/unlock", inBody(keyPassphrase{keyPassword}), 204)
	s.call(s.alice, "POST", "/api/v1/keys/lock", "", 204)
	if !unlocked(other) || unlocked(s.alice) {
		t.Error("locking has the wrong login")
	}
	s.call(s.alice, "DELETE", "/api/v1/auth/sessions", "", 204) // ends the other one, whose key must be forgotten

	// Neither a backup nor deleting it without asking who is there.
	hasCode(t, s.call(s.alice, "GET", one+"/backup", "", 403), "confirmFirst")
	hasCode(t, s.call(s.alice, "DELETE", one, "", 403), "confirmFirst")
	s.confirm(s.alice)
	backup := decode[keyBackup](t, s.call(s.alice, "GET", one+"/backup", "", 200)).Key
	if !strings.HasPrefix(backup, "-----BEGIN PGP PRIVATE KEY BLOCK-----") {
		t.Errorf("backup: %.60s", backup)
	}
	s.call(s.alice, "DELETE", one, "", 204)
	hasCode(t, s.call(s.alice, "POST", "/api/v1/keys/import", inBody(keyFile{"hello", keyPassword}), 400), "noKeyInFile")
	hasCode(t, s.call(s.alice, "POST", "/api/v1/keys/import", inBody(keyFile{backup, "wrong"}), 400), "wrongPassphrase")
	s.call(s.alice, "POST", "/api/v1/keys/import", inBody(keyFile{backup, keyPassword}), 200)
	hasCode(t, s.call(s.alice, "POST", "/api/v1/keys/import", inBody(keyFile{backup, keyPassword}), 409), "keyThere")

	// The keys of others.
	s.addMail(s.bob, "bob", 1)
	bobs := s.makeKey(s.bob, "alice@example.test").Own[0].Public // all accounts of the tests have the same address
	list := decode[keyList](t, s.call(s.alice, "POST", "/api/v1/keys/others", inBody(newOtherKeys{Key: bobs}), 200)).Others
	if len(list) != 1 || list[0].Address != "alice@example.test" || list[0].Source != pgp.FromFile {
		t.Fatalf("%+v", list)
	}
	p, err := pgp.Generate("", []string{"alice@example.test"}, keyPassword, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	another, err := p.Public()
	if err != nil {
		t.Fatal(err)
	}
	hasCode(t, s.call(s.alice, "POST", "/api/v1/keys/others", inBody(newOtherKeys{Key: string(another)}), 409), "keyChanged")
	s.call(s.alice, "POST", "/api/v1/keys/others", inBody(newOtherKeys{Key: string(another), Replace: true}), 200)
	hasCode(t, s.call(s.alice, "POST", "/api/v1/keys/others/search", `{"address":"nobody"}`, 404), "keyNotPublished")
	theirs := fmt.Sprint("/api/v1/keys/others/", list[0].ID)
	s.call(s.alice, "PATCH", theirs, `{"verified":true}`, 204)
	if l := decode[keyList](t, s.call(s.alice, "GET", "/api/v1/keys", "", 200)); !l.Others[0].Verified {
		t.Errorf("%+v", l.Others)
	}
	s.call(s.alice, "DELETE", theirs, "", 204)
}

func TestNoKeysWithoutSecretKey(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.addMail(s.alice, "alice", 1)
	s.opts.PGP = pgp.New(s.db, nil)
	s.h = newServer(s.opts).handler()
	if l := decode[keyList](t, s.call(s.alice, "GET", "/api/v1/keys", "", 200)); len(l.Problem) == 0 || l.Problem[0].Code != "noKey" {
		t.Errorf("%+v", l)
	}
	hasCode(t, s.call(s.alice, "POST", "/api/v1/keys", inBody(newKey{[]string{"alice@example.test"}, keyPassword}), 409), "noKey")
}

// sealed makes a message of bob to alice, whose key is given. Bob is somewhere else.
func sealed(t *testing.T, alices pgp.Private, w pgp.Wish) string {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	public, err := alices.Public()
	must(err)
	elsewhere := newAccountServer(t, testBox(t))
	keys, ctx := elsewhere.opts.PGP, t.Context()
	must(keys.Generate(ctx, 2, 1000, "Bob", []string{"bob@x.test"}, keyPassword))
	_, err = keys.AddOthers(ctx, 2, public, "", pgp.FromFile, false)
	must(err)
	w.From, w.To = "bob@x.test", []string{"alice@example.test"}
	seal, key, err := keys.Sealer(ctx, 2, 1000, w)
	must(err)
	raw, err := mime.Outgoing{MessageID: "sealed@x.test", Date: time.Now(), From: mime.Address{Addr: w.From}, To: []mime.Address{{Addr: w.To[0]}}, Subject: "Hi", Text: "Very secret",
		Attachments: []mime.Attachment{key, {Name: "plan.txt", Type: "text/plain", Data: []byte("the plan")}}}.Build()
	must(err)
	raw, err = seal.Seal(raw)
	must(err)
	return strings.ReplaceAll(string(raw), "\r\n", "\n") // see openServer
}

func TestReadingEncryptedMail(t *testing.T) {
	t.Parallel()
	alices, err := pgp.Generate("Alice", []string{"alice@example.test"}, keyPassword, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	s, ids := openServer(t, sealed(t, alices, pgp.Wish{Encrypt: true, Sign: true}))
	id := ids[0]
	path := fmt.Sprint("/api/v1/messages/", id)
	open := func(who *http.Cookie) messageResponse {
		t.Helper()
		return decode[messageResponse](t, s.call(who, "GET", path, "", 200))
	}
	if m := open(s.alice); m.Text != "" || m.Protection == nil || m.Protection.State != pgp.NoKey {
		t.Errorf("without a key: %+v, %+v", m, m.Protection)
	}
	s.call(s.alice, "POST", "/api/v1/keys/import", inBody(keyFile{string(alices.Armored), keyPassword}), 200)
	m := open(s.alice)
	if !strings.HasPrefix(m.Text, "Very secret") || len(m.Attachments) != 2 || m.Protection == nil || *m.Protection != (pgp.Protection{State: pgp.Open, Signature: pgp.Unknown}) || m.SenderKey == nil || m.SenderKey.Another {
		t.Fatalf("%+v, %+v, %+v", m, m.Protection, m.SenderKey)
	}
	s.call(s.alice, "POST", "/api/v1/keys/others", inBody(newOtherKeys{MessageID: id, Part: m.SenderKey.Part}), 200)
	if m = open(s.alice); m.Protection.Signature != pgp.Valid || m.Protection.Verified || m.SenderKey != nil {
		t.Errorf("with the key: %+v, %+v", m.Protection, m.SenderKey)
	}
	if rec := s.call(s.alice, "GET", path+"/parts/"+m.Attachments[1].ID, "", 200); rec.Body.String() != "the plan" {
		t.Errorf("attachment: %s", rec.Body)
	}

	// Another login of alice.
	other := s.login("alice")
	if m := open(other); m.Text != "" || len(m.Attachments) != 0 || m.Protection.State != pgp.Locked || m.SenderKey != nil {
		t.Errorf("locked: %+v", m)
	}
	s.call(other, "GET", path+"/parts/2", "", 404)
	hasCode(t, s.call(other, "POST", "/api/v1/drafts", fmt.Sprintf(`{"mode":"reply","messageId":%d}`, id), 403), "unlockFirst")

	d := decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"mode":"reply","messageId":%d}`, id), 201))
	if !d.Encrypt || !d.Sign || !d.QuotesSecret || !strings.Contains(d.Text, "> Very secret") {
		t.Errorf("answer: %+v", d)
	}
	hasCode(t, s.call(other, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, d.ID), 403), "unlockFirst")
	s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, d.ID), 202)
	var raw string
	if err := s.db.QueryRow(`SELECT message FROM outbox`).Scan(&raw); err != nil || strings.Contains(raw, "secret") {
		t.Errorf("%v\n%s", err, raw)
	}
	// Nothing that was encrypted is stored: not for the list, nor for the search.
	var stored int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE snippet <> ''`).Scan(&stored); err != nil || stored != 0 {
		t.Errorf("%d previews, %v", stored, err)
	}
}
