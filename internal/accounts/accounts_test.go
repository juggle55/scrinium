package accounts

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/secrets"
)

func newStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	if _, err := database.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'ann', 'x'), (2, 'bob', 'x')`); err != nil {
		t.Fatal(err)
	}
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(database, box)
	builtin, _ := url.Parse("http://radicale.test:5232/")
	s.SetBuiltin(builtin)
	return s, database
}

func mailSettings() *MailSettings {
	return &MailSettings{Email: "ann@x.test", Username: "ann", IMAPHost: "imap.x.test", IMAPPort: 993, IMAPSecurity: connect.TLS, SMTPHost: "smtp.x.test", SMTPPort: 465, SMTPSecurity: connect.TLS, SaveSent: true}
}

func ptr[T any](v T) *T { return &v }

// logins returns what the servers of an account would get to see.
func logins(t *testing.T, s *Store, id int64) string {
	t.Helper()
	var out []string
	if m, err := s.ForSync(t.Context(), id); err == nil {
		out = append(out, "mail "+m.IMAP.Username+" "+m.IMAP.Password)
	} else if !errors.Is(err, ErrNotFound) {
		out = append(out, "mail "+err.Error())
	}
	if d, err := s.ForDAV(t.Context(), id); err == nil {
		out = append(out, "dav "+d.Server.Username+" "+d.Server.password+" "+d.Server.Address.String()+" "+d.Server.Contacts.String())
	} else if !errors.Is(err, ErrNotFound) {
		out = append(out, "dav "+err.Error())
	}
	return strings.Join(out, ", ")
}

func count(t *testing.T, database *sql.DB, query string) (n int) {
	t.Helper()
	if err := database.QueryRow(query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestWhatAnAccountCanHave(t *testing.T) {
	t.Parallel()
	s, database := newStore(t)
	const address = "https://dav.x.test/"
	for name, test := range map[string]struct {
		in     Settings
		p      Passwords
		want   string
		rows   int // logins
		called string
	}{
		"only mail":     {Settings{Mail: mailSettings()}, MailPassword("m"), "mail ann m", 1, "ann@x.test"},
		"only calendar": {Settings{DAV: &DAVSettings{Address: "DAV.x.test", Username: " ann "}}, Passwords{DAVPassword: ptr("d")}, "dav ann d " + address + " " + address, 1, "dav.x.test"},
		"one login": {Settings{Name: "Club", Mail: mailSettings(), DAV: &DAVSettings{Address: address, MailLogin: true, Username: "ignored"}}, MailPassword("m"),
			"mail ann m, dav ann m " + address + " " + address, 1, "Club"},
		"two logins": {Settings{Mail: mailSettings(), DAV: &DAVSettings{Address: address, ContactsAddress: "https://cards.x.test/a/", Username: "ann2"}}, Passwords{Password: ptr("m"), DAVPassword: ptr("d")},
			"mail ann m, dav ann2 d " + address + " https://cards.x.test/a/", 2, "ann@x.test"},
		"the built-in server": {Settings{DAV: &DAVSettings{Builtin: true, Address: "https://evil.test/", Username: "ann"}}, Passwords{DAVPassword: ptr("d")},
			"dav ann d http://radicale.test:5232/ http://radicale.test:5232/", 1, "Scrinium"},
	} {
		a, err := s.Create(t.Context(), 1, test.in, test.p)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := logins(t, s, a.ID); got != test.want || a.Name != test.called {
			t.Errorf("%s: %q, %s, want %s", name, a.Name, got, test.want)
		}
		if n := count(t, database, fmt.Sprintf(`SELECT COUNT(*) FROM logins WHERE account_id = %d`, a.ID)); n != test.rows {
			t.Errorf("%s: %d logins", name, n)
		}
	}

	before := count(t, database, `SELECT COUNT(*) FROM accounts`)
	gmail := mailSettings()
	gmail.IMAPHost = "imap.gmail.com"
	for name, test := range map[string]struct {
		in   Settings
		p    Passwords
		want error
	}{
		"nothing":                        {Settings{Name: "x"}, Passwords{}, &invalid.Error{}},
		"no password":                    {Settings{Mail: mailSettings()}, Passwords{}, ErrPasswordNeeded},
		"no password for one":            {Settings{Mail: mailSettings(), DAV: &DAVSettings{Address: address, Username: "ann"}}, MailPassword("m"), ErrPasswordNeeded},
		"no mail, but its login":         {Settings{DAV: &DAVSettings{Address: address, MailLogin: true, Username: "ann"}}, MailPassword("m"), ErrPasswordNeeded},
		"Gmail has only mail":            {Settings{Mail: gmail, DAV: &DAVSettings{Address: address, MailLogin: true}}, MailPassword("m"), &invalid.Error{}},
		"a password in the address":      {Settings{DAV: &DAVSettings{Address: "https://ann:secret@dav.x.test/", Username: "ann"}}, Passwords{DAVPassword: ptr("d")}, &invalid.Error{}},
		"no address":                     {Settings{DAV: &DAVSettings{Username: "ann"}}, Passwords{DAVPassword: ptr("d")}, &invalid.Error{}},
		"a file":                         {Settings{DAV: &DAVSettings{Address: "file:///etc/passwd", Username: "ann"}}, Passwords{DAVPassword: ptr("d")}, &invalid.Error{}},
		"another one without encryption": {Settings{DAV: &DAVSettings{Address: address, AlsoTo: []string{"http://x.test"}, Username: "ann"}}, Passwords{DAVPassword: ptr("d")}, &invalid.Error{}},
		"the built-in one twice":         {Settings{DAV: &DAVSettings{Builtin: true, Username: "ann"}}, Passwords{DAVPassword: ptr("d")}, &invalid.Error{}},
		"the built-in one with mail":     {Settings{Mail: mailSettings(), DAV: &DAVSettings{Builtin: true, Username: "ann"}}, Passwords{Password: ptr("m"), DAVPassword: ptr("d")}, &invalid.Error{}},
	} {
		_, err := s.Create(t.Context(), 1, test.in, test.p)
		var wrong *invalid.Error
		if _, any := test.want.(*invalid.Error); any && !errors.As(err, &wrong) || !any && !errors.Is(err, test.want) {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: the error has the password: %v", name, err)
		}
	}
	if n := count(t, database, `SELECT COUNT(*) FROM accounts`); n != before {
		t.Errorf("%d accounts were stored by mistake", n-before)
	}
	s.SetBuiltin(nil)
	if _, err := s.Create(t.Context(), 2, Settings{DAV: &DAVSettings{Builtin: true, Username: "bob"}}, Passwords{DAVPassword: ptr("d")}); !errors.Is(err, ErrNoBuiltin) {
		t.Errorf("without a server: %v", err)
	}
}

// A login goes only where it was entered for, whatever else changes.
func TestLoginsStayWithTheirServers(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	shared, err := s.Create(t.Context(), 1, Settings{Mail: mailSettings(), DAV: &DAVSettings{Address: "https://dav.x.test/", MailLogin: true}}, MailPassword("m"))
	if err != nil {
		t.Fatal(err)
	}
	own, err := s.Create(t.Context(), 1, Settings{Mail: mailSettings(), DAV: &DAVSettings{Address: "https://dav.x.test/", Username: "ann2"}}, Passwords{Password: ptr("m"), DAVPassword: ptr("d")})
	if err != nil {
		t.Fatal(err)
	}
	mail, err := s.Create(t.Context(), 1, Settings{Mail: mailSettings()}, MailPassword("m"))
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Settings){
		"address":          func(in *Settings) { in.DAV.Address = "https://evil.test/" },
		"port":             func(in *Settings) { in.DAV.Address = "https://dav.x.test:8443/" },
		"encryption":       func(in *Settings) { in.DAV.Address = "http://dav.x.test:443/" },
		"contacts":         func(in *Settings) { in.DAV.ContactsAddress = "https://evil.test/" },
		"one more":         func(in *Settings) { in.DAV.AlsoTo = []string{"https://evil.test"} },
		"mail":             func(in *Settings) { in.Mail.IMAPHost = "evil.test" },
		"encryption, mail": func(in *Settings) { in.Mail.SMTPSecurity = connect.None },
		"rules":            func(in *Settings) { in.Mail.SieveHost = "evil.test" },
		"user name":        func(in *Settings) { in.Mail.Username, in.DAV.Username = "eve", "eve" },
	} {
		for _, a := range []Account{shared, own} {
			edit := func(in *Settings) error { change(in); return nil }
			before := logins(t, s, a.ID)
			if _, err := s.Update(t.Context(), 1, a.ID, edit, Passwords{}); !errors.Is(err, ErrPasswordNeeded) {
				t.Errorf("%s of account %d: %v", name, a.ID, err)
			}
			in := a.Settings()
			change(&in)
			if _, err := s.Servers(t.Context(), 1, a.ID, in, Passwords{}); !errors.Is(err, ErrPasswordNeeded) {
				t.Errorf("trying %s of account %d: %v", name, a.ID, err)
			}
			if got := logins(t, s, a.ID); got != before {
				t.Errorf("%s: now %s", name, got)
			}
		}
	}
	// Switching calendars on with the login of the mail is a new place for it, and so is switching to it.
	on := func(in *Settings) error {
		in.DAV = &DAVSettings{Address: "https://dav.x.test/", MailLogin: true}
		return nil
	}
	for _, a := range []Account{mail, own} {
		if _, err := s.Update(t.Context(), 1, a.ID, on, Passwords{DAVPassword: ptr("d")}); !errors.Is(err, ErrPasswordNeeded) {
			t.Errorf("account %d: %v", a.ID, err)
		}
		if _, err := s.Update(t.Context(), 1, a.ID, on, MailPassword("m")); err != nil {
			t.Errorf("account %d: %v", a.ID, err)
		}
	}

	// A new password for the mail is one for the calendars, too, and what needs none goes on without.
	if _, err := s.Update(t.Context(), 1, shared.ID, func(in *Settings) error { in.Name = "New"; return nil }, MailPassword("m2")); err != nil {
		t.Fatal(err)
	}
	if got := logins(t, s, shared.ID); got != "mail ann m2, dav ann m2 https://dav.x.test/ https://dav.x.test/" {
		t.Errorf("after a new password: %s", got)
	}
	for _, change := range []func(*Settings){
		func(in *Settings) { in.DAV.Address = "https://dav.x.test/calendars/" },
		func(in *Settings) { in.Mail.SaveSent = false },
		func(in *Settings) { in.DAV = nil },
		func(in *Settings) { in.DAV = &DAVSettings{Address: "https://dav.x.test/", MailLogin: true} }, // it was entered for that
	} {
		if _, err := s.Update(t.Context(), 1, shared.ID, func(in *Settings) error { change(in); return nil }, Passwords{}); err != nil {
			t.Error(err)
		}
	}
	// A login of its own, and back. Nobody else gets there.
	if _, err := s.Update(t.Context(), 1, shared.ID, func(in *Settings) error { in.DAV.MailLogin, in.DAV.Username = false, "ann3"; return nil }, Passwords{DAVPassword: ptr("d3")}); err != nil {
		t.Fatal(err)
	}
	if got := logins(t, s, shared.ID); got != "mail ann m2, dav ann3 d3 https://dav.x.test/ https://dav.x.test/" {
		t.Errorf("with a login of its own: %s", got)
	}
	if _, err := s.Update(t.Context(), 2, shared.ID, func(*Settings) error { return nil }, MailPassword("x")); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob: %v", err)
	}
}

// Whoever gives up the mail of an account keeps its calendars, and the other way round. Nothing of what
// is gone stays.
func TestTakingAPartAway(t *testing.T) {
	t.Parallel()
	s, database := newStore(t)
	fill := func() int64 {
		t.Helper()
		a, err := s.Create(t.Context(), 1, Settings{Enabled: true, Mail: mailSettings(), DAV: &DAVSettings{Address: "https://dav.x.test/", MailLogin: true}}, MailPassword("m"))
		if err != nil {
			t.Fatal(err)
		}
		for _, query := range []string{
			`INSERT INTO mailboxes (id, account_id, name, role) VALUES (?1, ?1, 'INBOX', 'inbox')`,
			`INSERT INTO messages (mailbox_id, uid, message_id, received_at) VALUES (?1, 1, 'x', 1767225600000)`,
			`INSERT INTO conversation_ids (account_id, message_id, conversation) VALUES (?1, 'x', 1)`,
			`INSERT INTO addresses (account_id, addr, name, written, last_at) VALUES (?1, 'x@x.test', '', 0, 1767225600000)`,
			`INSERT INTO account_pictures (account_id, version, png) VALUES (?1, 'v', x'')`,
			`INSERT INTO later (account_id, cached_id, message_id, since, due_at) VALUES (?1, 1, 'x', 1767225600000, 1767225600000)`,
			`INSERT INTO awaited (account_id, message_id, due_at) VALUES (?1, 'x', 1767225600000)`,
			`INSERT INTO drafts (id, user_id, account_id, sender_id, body, created_at, updated_at) VALUES (?1, 1, ?1, (SELECT id FROM senders WHERE account_id = ?1), 'only here', 1767225600000, 1767225600000)`,
			`INSERT INTO draft_copies (account_id, draft_id, message_id, digest) VALUES (?1, ?1, '', '')`,
			`INSERT INTO shares (owner_id, grantee_id, kind, account_id, permission, created_at) VALUES (1, 2, 'account', ?1, 'read', 1767225600000)`,
			`INSERT INTO ended_shares (owner_id, account_id, grantee_id, folder, since, at) VALUES (1, ?1, 2, 'Family', 1767225600000, 1767225600000)`,
			`INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (?1, 1, ?1, 'calendar', '/', '', '', 0)`,
		} {
			if _, err := database.Exec(query, a.ID); err != nil {
				t.Fatalf("%s: %v", query, err)
			}
		}
		return a.ID
	}
	// Every table that belongs to accounts, as the database knows them.
	var tables []string
	all, _ := dbtest.Tables(t, database)
	for _, table := range all {
		if count(t, database, fmt.Sprintf(`SELECT COUNT(*) FROM pragma_foreign_key_list('%s') WHERE "table" = 'accounts'`, table)) > 0 {
			tables = append(tables, table)
		}
	}
	if len(tables) < 12 {
		t.Fatalf("only %q", tables)
	}
	left := func(id int64) (out []string) {
		for _, table := range tables {
			if count(t, database, fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE account_id = %d`, table, id)) > 0 {
				out = append(out, table)
			}
		}
		slices.Sort(out)
		return out
	}

	id := fill()
	if got := left(id); len(got) != len(tables)-1 { // the outbox
		t.Fatalf("filled %q of %q", got, tables)
	}
	noMail := func(in *Settings) error {
		in.Mail, in.DAV.MailLogin = nil, false
		return nil
	}
	if _, err := database.Exec(`INSERT INTO outbox (user_id, account_id, message_id, sender, recipients, subject, message, next_attempt_at, created_at) VALUES (1, ?, '', '', '[]', '', x'', 1767225600000, 1767225600000)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(t.Context(), 1, id, noMail, Passwords{}); !errors.Is(err, ErrUnsent) {
		t.Errorf("with something unsent: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM outbox`); err != nil {
		t.Fatal(err)
	}
	a, err := s.Update(t.Context(), 1, id, noMail, Passwords{}) // the login goes where it went before
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(left(id)); got != "[account_pictures dav_collections dav_settings logins]" || a.Mail != nil || a.DAV.Username != "ann" {
		t.Errorf("without mail: %s, %+v", got, a)
	}
	if got := logins(t, s, id); got != "dav ann m https://dav.x.test/ https://dav.x.test/" {
		t.Errorf("without mail: %s", got)
	}
	if n := count(t, database, `SELECT COUNT(*) FROM drafts WHERE body = 'only here' AND account_id IS NULL AND sender_id IS NULL`); n != 1 {
		t.Error("the draft is gone, or still has its sender")
	}

	other := fill()
	if _, err := s.Update(t.Context(), 1, other, func(in *Settings) error { in.DAV = nil; return nil }, Passwords{}); err != nil {
		t.Fatal(err)
	}
	if got := left(other); slices.Contains(got, "dav_collections") || slices.Contains(got, "dav_settings") || !slices.Contains(got, "mailboxes") {
		t.Errorf("without calendars: %q", got)
	}
	if got := left(id); len(got) != 4 {
		t.Errorf("the first one has lost something: %q", got)
	}
	var wrong *invalid.Error
	if _, err := s.Update(t.Context(), 1, id, func(in *Settings) error { in.DAV = nil; return nil }, Passwords{}); !errors.As(err, &wrong) {
		t.Errorf("without anything: %v", err)
	}
	if err := s.Delete(t.Context(), 1, id); err != nil || len(left(id)) != 0 {
		t.Errorf("deleted: %v, %q is left", err, left(id))
	}
}

// Another server or user has other calendars, even at the same path. The same ones stay.
func TestWhichCalendarsStay(t *testing.T) {
	t.Parallel()
	s, database := newStore(t)
	a, err := s.Create(t.Context(), 1, Settings{DAV: &DAVSettings{Address: "https://dav.x.test/", Username: "ann"}}, Passwords{DAVPassword: ptr("d")})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		edit  func(*DAVSettings)
		stays bool
	}{
		{"the same", func(*DAVSettings) {}, true},
		{"another path", func(in *DAVSettings) { in.Address = "https://dav.x.test/x/" }, true},
		{"one more place for the login", func(in *DAVSettings) { in.AlsoTo = []string{"https://more.x.test"} }, true},
		{"another user", func(in *DAVSettings) { in.Username = "bob" }, false},
		{"another server", func(in *DAVSettings) { in.Address = "https://dav.y.test/" }, false},
		{"another one for contacts", func(in *DAVSettings) { in.ContactsAddress = "https://cards.y.test/" }, false},
	} {
		if _, err := database.Exec(`INSERT INTO dav_collections (user_id, account_id, kind, path, name, color, read_only) VALUES (1, ?, 'calendar', '/', '', '', 0) ON CONFLICT DO NOTHING`, a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Update(t.Context(), 1, a.ID, func(in *Settings) error { test.edit(in.DAV); return nil }, Passwords{DAVPassword: ptr("d")}); err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if stays := count(t, database, `SELECT COUNT(*) FROM dav_collections`) == 1; stays != test.stays {
			t.Errorf("%s: %v", test.name, stays)
		}
	}
	d, err := s.ForDAV(t.Context(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c := d.Server.Client(dav.AddressBooks); c == nil || d.Server.Contacts.Host != "cards.y.test" {
		t.Errorf("%+v", d.Server.Contacts)
	}
}
