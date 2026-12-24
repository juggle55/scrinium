// Package accounts stores the mail accounts of each user. Passwords and
// refresh tokens are encrypted, see package secrets.
package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

var (
	ErrNotFound = errors.New("account not found")
	// ErrPasswordNeeded means the stored password cannot be used, either
	// because there is none that can be read, or because the server changed.
	ErrPasswordNeeded = errors.New("the password must be entered again")
	// ErrUnsent means that the account still has messages to send.
	ErrUnsent = errors.New("the account has unsent messages")
)

// Settings is everything about an account that the user can edit, except the
// password.
type Settings struct {
	DisplayName  string           `json:"displayName"`
	Email        string           `json:"email"`
	Color        string           `json:"color"` // #rrggbb
	IMAPHost     string           `json:"imapHost"`
	IMAPPort     int              `json:"imapPort"`
	IMAPSecurity connect.Security `json:"imapSecurity"`
	SMTPHost     string           `json:"smtpHost"`
	SMTPPort     int              `json:"smtpPort"`
	SMTPSecurity connect.Security `json:"smtpSecurity"`
	Username     string           `json:"username"`
	Enabled      bool             `json:"enabled"` // false pauses syncing
	// SaveSent stores a copy of sent mail in the Sent folder. Off if the
	// provider does that itself.
	SaveSent bool `json:"saveSent"`
	// SaveDrafts keeps copies of drafts in the Drafts folder.
	SaveDrafts bool `json:"saveDrafts"`
}

// Account is a stored account. The password is never part of it.
type Account struct {
	ID int64 `json:"id"`
	Settings
	// HasPassword is false if there is no password, or none that the current
	// key can decrypt.
	HasPassword bool       `json:"hasPassword"`
	AuthMethod  AuthMethod `json:"authMethod"`
	Provider    string     `json:"provider,omitempty"` // only with XOAuth2
	// NeedsSignIn means that the permission of the provider has ended, or
	// cannot be read with the current key.
	NeedsSignIn bool `json:"needsSignIn"`
	// Senders are the addresses to send from, the account's own first.
	Senders []Sender `json:"senders"`
	// AuthServer is the confirmed name with which the mail server signs its checks
	// of senders. It is empty without one, and "-" for a server without a name.
	AuthServer string `json:"authServer"`
}

// AuthMethod is how an account logs in to its servers.
type AuthMethod string

const (
	Password AuthMethod = "password"
	XOAuth2  AuthMethod = "xoauth2" // with tokens of an OAuth provider
)

// Store reads and writes accounts. Every method is limited to one user; other
// users' accounts are ErrNotFound.
type Store struct {
	db        *sql.DB
	box       *secrets.Box
	providers map[string]*oauth.Provider // by id

	tokensMu sync.Mutex
	tokens   map[int64]*accessToken // by account
}

// NewStore returns a Store. Without a key (nil box), accounts can be listed
// and deleted, but no password can be stored or read.
//
// Accounts of OAuth providers that are not passed cannot log in.
func NewStore(db *sql.DB, box *secrets.Box, providers ...*oauth.Provider) *Store {
	s := &Store{db: db, box: box, providers: map[string]*oauth.Provider{}, tokens: map[int64]*accessToken{}}
	for _, p := range providers {
		s.providers[p.ID] = p
	}
	return s
}

// HasKey reports whether passwords can be stored.
func (s *Store) HasKey() bool { return s.box != nil }

const columns = `id, display_name, email, COALESCE(color, ''), imap_host, imap_port, imap_security,
	smtp_host, smtp_port, smtp_security, username, enabled, save_sent, save_drafts, auth_method,
	COALESCE(oauth_provider, ''), auth_server, secret_enc`

type row interface{ Scan(dest ...any) error }

func (s *Store) scan(r row) (a Account, sealed []byte, err error) {
	err = r.Scan(&a.ID, &a.DisplayName, &a.Email, &a.Color, &a.IMAPHost, &a.IMAPPort, &a.IMAPSecurity,
		&a.SMTPHost, &a.SMTPPort, &a.SMTPSecurity, &a.Username, &a.Enabled, &a.SaveSent, &a.SaveDrafts,
		&a.AuthMethod, &a.Provider, &a.AuthServer, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	usable := s.box.Matches(sealed)
	a.HasPassword = usable && a.AuthMethod == Password
	a.NeedsSignIn = !usable && a.AuthMethod == XOAuth2
	return a, sealed, err
}

type queryer interface {
	querier
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) get(ctx context.Context, q queryer, userID, id int64) (Account, []byte, error) {
	a, sealed, err := s.scan(q.QueryRowContext(ctx, `SELECT `+columns+` FROM accounts WHERE id = ? AND user_id = ?`, id, userID))
	if err != nil {
		return a, sealed, err
	}
	own, err := senders(ctx, q, userID, id)
	a.Senders = own[id]
	return a, sealed, err
}

// List returns the user's accounts in the order they were added.
func (s *Store) List(ctx context.Context, userID int64) ([]Account, error) {
	own, err := senders(ctx, s.db, userID, 0)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM accounts WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Account{} // not nil: it becomes [] in JSON
	for rows.Next() {
		a, _, err := s.scan(rows)
		if err != nil {
			return nil, err
		}
		if a.Senders = own[a.ID]; a.Senders == nil {
			continue // added between the two queries
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// Create adds an account.
func (s *Store) Create(ctx context.Context, userID int64, in Settings, password string) (Account, error) {
	if err := checkPassword(password); err != nil {
		return Account{}, err
	}
	a, _, err := s.create(ctx, userID, in, secret{value: password})
	return a, err
}

func (s *Store) create(ctx context.Context, userID int64, in Settings, sec secret) (a Account, sealed []byte, err error) {
	if err := in.normalize(); err != nil {
		return Account{}, nil, err
	}
	if !s.HasKey() {
		return Account{}, nil, secrets.ErrNoKey
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO accounts (user_id, display_name, email, color, imap_host, imap_port, imap_security,
				smtp_host, smtp_port, smtp_security, username, enabled, save_sent, save_drafts)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			userID, in.DisplayName, in.Email, in.Color, in.IMAPHost, in.IMAPPort, in.IMAPSecurity,
			in.SMTPHost, in.SMTPPort, in.SMTPSecurity, in.Username, in.Enabled, in.SaveSent, in.SaveDrafts)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		// The encryption is bound to the id, so the row has to exist first.
		if sealed, err = s.setSecret(ctx, tx, id, sec); err != nil {
			return err
		}
		if a, _, err = s.get(ctx, tx, userID, id); err != nil {
			return err
		}
		return nil
	})
	return a, sealed, err
}

// Update changes an account. edit is applied to the current settings. A nil
// password keeps the stored one, which is only allowed while the connection
// settings stay the same: otherwise someone with access to an open session
// could send the password to a server of their own.
func (s *Store) Update(ctx context.Context, userID, id int64, edit func(*Settings) error, password *string) (Account, error) {
	var sec *secret
	if password != nil {
		if err := checkPassword(*password); err != nil {
			return Account{}, err
		}
		sec = &secret{value: *password}
	}
	a, _, err := s.update(ctx, userID, id, edit, sec)
	return a, err
}

func (s *Store) update(ctx context.Context, userID, id int64, edit func(*Settings) error, sec *secret) (a Account, sealed []byte, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		a, _, err = s.get(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		before := a.Settings
		if err := edit(&a.Settings); err != nil {
			return err
		}
		if err := a.Settings.normalize(); err != nil {
			return err
		}
		if sec == nil && !a.Settings.sameConnection(before) {
			if a.AuthMethod == XOAuth2 {
				return invalid.New(phrase.FixedServers.Say())
			}
			return ErrPasswordNeeded
		}

		in := a.Settings
		if !strings.EqualFold(in.Email, before.Email) && a.has(in.Email) {
			return invalid.New(phrase.SenderExists.Say(in.Email))
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE accounts SET display_name = ?, email = ?, color = ?, imap_host = ?, imap_port = ?, imap_security = ?,
				smtp_host = ?, smtp_port = ?, smtp_security = ?, username = ?, enabled = ?, save_sent = ?, save_drafts = ?, updated_at = ?
			WHERE id = ?`,
			in.DisplayName, in.Email, in.Color, in.IMAPHost, in.IMAPPort, in.IMAPSecurity,
			in.SMTPHost, in.SMTPPort, in.SMTPSecurity, in.Username, in.Enabled, in.SaveSent, in.SaveDrafts,
			db.Timestamp(time.Now()), id); err != nil {
			return err
		}
		if s.mailHost(in.IMAPHost) != s.mailHost(before.IMAPHost) || in.IMAPPort != before.IMAPPort || in.Username != before.Username {
			// This is another mailbox now. Its UIDs could match cached messages of
			// the old one, so forget those.
			for _, table := range []string{"mailboxes", "addresses", "draft_copies"} {
				if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE account_id = ?`, id); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE accounts SET archive_folder = NULL, auth_server = '' WHERE id = ?`, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE drafts SET copied = -1, message_id = '' WHERE account_id = ?`, id); err != nil {
				return err
			}
		}
		if sec != nil {
			if sealed, err = s.setSecret(ctx, tx, id, *sec); err != nil {
				return err
			}
		}
		a, _, err = s.get(ctx, tx, userID, id)
		return err
	})
	return a, sealed, err
}

// Count returns how many accounts a user has.
func (s *Store) Count(ctx context.Context, userID int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE user_id = ?`, userID).Scan(&n)
	return n, err
}

// Delete removes an account and everything cached for it. It refuses while
// messages wait in the outbox, because they exist nowhere else.
func (s *Store) Delete(ctx context.Context, userID, id int64) error {
	deleted, err := db.Changed(s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ? AND user_id = ?
		AND NOT EXISTS (SELECT 1 FROM outbox WHERE account_id = accounts.id)`, id, userID))
	if err != nil || deleted {
		return err
	}
	if _, err := s.Get(ctx, userID, id); err != nil {
		return err
	}
	return ErrUnsent
}

// Servers returns how to connect with the given settings. If password is nil,
// the stored password of account id is used, under the same condition as in
// Update.
func (s *Store) Servers(ctx context.Context, userID, id int64, in Settings, password *string) (imap, smtp connect.Server, err error) {
	if err := in.normalize(); err != nil {
		return imap, smtp, err
	}
	if password != nil {
		if err := checkPassword(*password); err != nil {
			return imap, smtp, err
		}
		l := login{password: *password}
		return in.imapServer(l), in.smtpServer(l), nil
	}
	a, sealed, err := s.get(ctx, s.db, userID, id)
	if err != nil {
		return imap, smtp, err
	}
	if !in.sameConnection(a.Settings) {
		return imap, smtp, ErrPasswordNeeded
	}
	l, err := s.login(a, sealed)
	return in.imapServer(l), in.smtpServer(l), err
}

// Get returns one account.
func (s *Store) Get(ctx context.Context, userID, id int64) (Account, error) {
	a, _, err := s.get(ctx, s.db, userID, id)
	return a, err
}

// ForSync is what background work needs to know about an account.
type ForSync struct {
	UserID   int64
	Enabled  bool
	SaveSent bool
	IMAP     connect.Server
	SMTP     connect.Server
}

// ForSync returns an account of any user. It is not for use by the API. If
// only the password or token is unusable, the rest is returned along with the error.
func (s *Store) ForSync(ctx context.Context, id int64) (ForSync, error) {
	var out ForSync
	if err := s.db.QueryRowContext(ctx, `SELECT user_id FROM accounts WHERE id = ?`, id).Scan(&out.UserID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return out, err
	}
	a, sealed, err := s.get(ctx, s.db, out.UserID, id)
	if err != nil {
		return out, err
	}
	out.Enabled, out.SaveSent = a.Enabled, a.SaveSent
	l, err := s.login(a, sealed)
	out.IMAP, out.SMTP = a.imapServer(l), a.smtpServer(l)
	return out, err
}

// IDs returns the accounts of all users.
func (s *Store) IDs(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM accounts ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// login is what an account proves its identity with.
type login struct {
	password string
	token    func(ctx context.Context, refused string) (string, error)
}

// login decrypts the stored password, or prepares getting access tokens.
func (s *Store) login(a Account, sealed []byte) (login, error) {
	if a.AuthMethod == XOAuth2 {
		return s.tokenLogin(a, sealed)
	}
	if len(sealed) == 0 {
		return login{}, ErrPasswordNeeded
	}
	plain, err := s.box.Open(sealed, secret{}.context(a.ID))
	if errors.Is(err, secrets.ErrOtherKey) || errors.Is(err, secrets.ErrMalformed) {
		return login{}, ErrPasswordNeeded
	}
	return login{password: string(plain)}, err
}

func (in Settings) imapServer(l login) connect.Server {
	return connect.Server{Host: in.IMAPHost, Port: in.IMAPPort, Security: in.IMAPSecurity, Username: in.Username, Password: l.password, Token: l.token}
}

func (in Settings) smtpServer(l login) connect.Server {
	return connect.Server{Host: in.SMTPHost, Port: in.SMTPPort, Security: in.SMTPSecurity, Username: in.Username, Password: l.password, Token: l.token}
}

// secret is a password, or a refresh token of a provider.
type secret struct {
	value    string
	provider string // empty for a password
}

// context binds an encrypted secret to its account and kind, so that a
// password cannot be used as a token, or the other way round.
func (sec secret) context(id int64) string {
	if sec.provider != "" {
		return fmt.Sprintf("account:%d:oauth:%s", id, sec.provider)
	}
	return fmt.Sprintf("account:%d:secret", id)
}

func (s *Store) setSecret(ctx context.Context, tx *sql.Tx, id int64, sec secret) (sealed []byte, err error) {
	if sealed, err = s.box.Seal([]byte(sec.value), sec.context(id)); err != nil {
		return nil, err
	}
	method, provider := Password, sql.NullString{}
	if sec.provider != "" {
		method, provider = XOAuth2, sql.NullString{String: sec.provider, Valid: true}
	}
	_, err = tx.ExecContext(ctx, `UPDATE accounts SET auth_method = ?, oauth_provider = ?, secret_enc = ? WHERE id = ?`, method, provider, sealed, id)
	return sealed, err
}

// sameConnection reports whether the password would go to the same place.
func (in Settings) sameConnection(other Settings) bool {
	return in.IMAPHost == other.IMAPHost && in.IMAPPort == other.IMAPPort && in.IMAPSecurity == other.IMAPSecurity &&
		in.SMTPHost == other.SMTPHost && in.SMTPPort == other.SMTPPort && in.SMTPSecurity == other.SMTPSecurity &&
		in.Username == other.Username
}

var (
	validColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	validHost  = regexp.MustCompile(`^[a-z0-9_:]([a-z0-9._:-]{0,252})$`) // name, IPv4 or IPv6
)

const defaultColor = "#1f4e79"

// normalize cleans up and checks the settings.
func (in *Settings) normalize() error {
	in.Email = strings.TrimSpace(in.Email)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.Username = strings.TrimSpace(in.Username)
	in.Color = strings.ToLower(in.Color)
	in.IMAPHost = strings.ToLower(strings.TrimSpace(in.IMAPHost))
	in.SMTPHost = strings.ToLower(strings.TrimSpace(in.SMTPHost))
	if in.DisplayName == "" {
		in.DisplayName = in.Email
	}
	if in.Color == "" {
		in.Color = defaultColor
	}

	if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email || len(in.Email) > 254 {
		return invalid.New(phrase.BadEmail.Say())
	}
	if utf8.RuneCountInString(in.DisplayName) > 100 || hasControl(in.DisplayName) {
		return invalid.New(phrase.BadAccountName.Say())
	}
	if !validColor.MatchString(in.Color) {
		return invalid.New(phrase.BadColor.Say())
	}
	if in.Username == "" || len(in.Username) > 320 || hasControl(in.Username) {
		return invalid.New(phrase.EnterMailUser.Say())
	}
	for _, s := range []struct {
		name     string
		host     string
		port     int
		security connect.Security
	}{
		{"IMAP", in.IMAPHost, in.IMAPPort, in.IMAPSecurity},
		{"SMTP", in.SMTPHost, in.SMTPPort, in.SMTPSecurity},
	} {
		if !validHost.MatchString(s.host) {
			return invalid.New(phrase.BadHost.Say(s.name))
		}
		if s.port < 1 || s.port > 65535 {
			return invalid.New(phrase.BadPort.Say(s.name))
		}
		switch s.security {
		case connect.TLS, connect.StartTLS, connect.None:
		default:
			return invalid.New(phrase.BadSecurity.Say(s.name))
		}
	}
	return nil
}

func checkPassword(password string) error {
	if password == "" || len(password) > 1024 || !utf8.ValidString(password) || hasControl(password) {
		return invalid.New(phrase.EnterMailPassword.Say())
	}
	return nil
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }
