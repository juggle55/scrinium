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

	"github.com/juggle55/scrinium/internal/accounts/queries"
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
	// ErrReadOnly means that the user has connected the account only for reading.
	// Whoever wants to change something on its server has to look at this, also in
	// the background: ForSync.ReadOnly.
	ErrReadOnly = errors.New("the account is read-only")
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
	// ReadOnly changes nothing in the mailbox and sends nothing. The SMTP server can
	// be missing then; one from before stays as it is.
	ReadOnly bool `json:"readOnly"`
	// The server for rules (ManageSieve). What is empty is that of IMAP, or usual.
	SieveHost     string           `json:"sieveHost,omitempty"`
	SievePort     int              `json:"sievePort,omitempty"`
	SieveSecurity connect.Security `json:"sieveSecurity,omitempty"`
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
	// HasRules means that Scrinium has stored rules on the server.
	HasRules bool `json:"hasRules"`
	// AutoReply is missing while no reply is switched on. It is what Scrinium has seen last.
	AutoReply *AutoReply `json:"autoReply,omitempty"`
}

// AutoReply is when everyone who writes gets a reply. An empty time is an open end.
type AutoReply struct {
	From  string `json:"from,omitempty"`
	Until string `json:"until,omitempty"`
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
	q         *queries.Queries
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
	s := &Store{db: db, q: queries.New(db), box: box, providers: map[string]*oauth.Provider{}, tokens: map[int64]*accessToken{}}
	for _, p := range providers {
		s.providers[p.ID] = p
	}
	return s
}

// HasKey reports whether passwords can be stored.
func (s *Store) HasKey() bool { return s.box != nil }

// account is without the senders, which are in a table of their own.
func (s *Store) account(r queries.AccountRow) Account {
	a := Account{
		ID: r.ID,
		Settings: Settings{
			DisplayName: r.DisplayName, Email: r.Email, Color: r.Color,
			IMAPHost: r.IMAPHost, IMAPPort: r.IMAPPort, IMAPSecurity: connect.Security(r.IMAPSecurity),
			SMTPHost: r.SMTPHost, SMTPPort: r.SMTPPort, SMTPSecurity: connect.Security(r.SMTPSecurity),
			Username: r.Username, Enabled: r.Enabled, SaveSent: r.SaveSent, SaveDrafts: r.SaveDrafts, ReadOnly: r.ReadOnly,
			SieveHost: r.SieveHost, SievePort: int(r.SievePort), SieveSecurity: connect.Security(r.SieveSecurity),
		},
		AuthMethod: AuthMethod(r.AuthMethod), Provider: r.OauthProvider, AuthServer: r.AuthServer, HasRules: r.HasRules,
	}
	if r.ReplyOn {
		a.AutoReply = &AutoReply{r.ReplyFrom, r.ReplyUntil}
	}
	usable := s.box.Matches(r.SecretEnc)
	a.HasPassword = usable && a.AuthMethod == Password
	a.NeedsSignIn = !usable && a.AuthMethod == XOAuth2
	return a
}

func (s *Store) get(ctx context.Context, q *queries.Queries, userID, id int64) (Account, []byte, error) {
	r, err := q.Account(ctx, queries.AccountParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return Account{}, nil, err
	}
	a := s.account(r)
	own, err := senders(ctx, q, userID, id)
	a.Senders = own[id]
	return a, r.SecretEnc, err
}

// List returns the user's accounts in the order they were added.
func (s *Store) List(ctx context.Context, userID int64) ([]Account, error) {
	own, err := senders(ctx, s.q, userID, 0)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.Accounts(ctx, userID)
	if err != nil {
		return nil, err
	}
	list := []Account{} // not nil: it becomes [] in JSON
	for _, r := range rows {
		a := s.account(queries.AccountRow(r))
		if a.Senders = own[a.ID]; a.Senders == nil {
			continue // added between the two queries
		}
		list = append(list, a)
	}
	return list, nil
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
		q := s.q.WithTx(tx)
		id, err := q.AddAccount(ctx, queries.AddAccountParams{
			UserID: userID, DisplayName: in.DisplayName, Email: in.Email, Color: text(in.Color),
			IMAPHost: in.IMAPHost, IMAPPort: in.IMAPPort, IMAPSecurity: string(in.IMAPSecurity),
			SMTPHost: in.SMTPHost, SMTPPort: in.SMTPPort, SMTPSecurity: string(in.SMTPSecurity),
			Username: in.Username, Enabled: in.Enabled, SaveSent: in.SaveSent, SaveDrafts: in.SaveDrafts, ReadOnly: in.ReadOnly,
			SieveHost: in.SieveHost, SievePort: int64(in.SievePort), SieveSecurity: string(in.SieveSecurity),
		})
		if err != nil {
			return err
		}
		// The encryption is bound to the id, so the row has to exist first.
		if sealed, err = s.setSecret(ctx, q, id, sec); err != nil {
			return err
		}
		if a, _, err = s.get(ctx, q, userID, id); err != nil {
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
		q := s.q.WithTx(tx)
		a, _, err = s.get(ctx, q, userID, id)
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
		if err := q.UpdateAccount(ctx, queries.UpdateAccountParams{
			DisplayName: in.DisplayName, Email: in.Email, Color: text(in.Color),
			IMAPHost: in.IMAPHost, IMAPPort: in.IMAPPort, IMAPSecurity: string(in.IMAPSecurity),
			SMTPHost: in.SMTPHost, SMTPPort: in.SMTPPort, SMTPSecurity: string(in.SMTPSecurity),
			Username: in.Username, Enabled: in.Enabled, SaveSent: in.SaveSent, SaveDrafts: in.SaveDrafts, ReadOnly: in.ReadOnly,
			SieveHost: in.SieveHost, SievePort: int64(in.SievePort), SieveSecurity: string(in.SieveSecurity),
			UpdatedAt: db.Timestamp(time.Now()), ID: id,
		}); err != nil {
			return err
		}
		if s.mailHost(in.IMAPHost) != s.mailHost(before.IMAPHost) || in.IMAPPort != before.IMAPPort || in.Username != before.Username {
			// This is another mailbox now. Its UIDs could match cached messages of
			// the old one, so forget those.
			for _, forget := range []func(context.Context, int64) error{q.ForgetMailboxes, q.ForgetAddresses, q.ForgetDraftCopies, q.ForgetPlaces} {
				if err := forget(ctx, id); err != nil {
					return err
				}
			}
			if err := q.ForgetCopied(ctx, sql.NullInt64{Int64: id, Valid: true}); err != nil {
				return err
			}
		}
		if sec != nil {
			if sealed, err = s.setSecret(ctx, q, id, *sec); err != nil {
				return err
			}
		}
		a, _, err = s.get(ctx, q, userID, id)
		return err
	})
	return a, sealed, err
}

// Count returns how many accounts a user has.
func (s *Store) Count(ctx context.Context, userID int64) (int, error) {
	n, err := s.q.CountAccounts(ctx, userID)
	return int(n), err
}

// Delete removes an account and everything cached for it. It refuses while
// messages wait in the outbox, because they exist nowhere else.
func (s *Store) Delete(ctx context.Context, userID, id int64) error {
	deleted, err := s.q.DeleteAccount(ctx, queries.DeleteAccountParams{ID: id, UserID: userID})
	if err != nil || deleted > 0 {
		return err
	}
	if _, err := s.Get(ctx, userID, id); err != nil {
		return err
	}
	return ErrUnsent
}

// Servers returns how to connect with the given settings. If password is nil,
// the stored password of account id is used, under the same condition as in
// Update. A read-only account has no server for sending.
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
	a, sealed, err := s.get(ctx, s.q, userID, id)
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
	a, _, err := s.get(ctx, s.q, userID, id)
	return a, err
}

// ForSync is what background work needs to know about an account.
type ForSync struct {
	UserID   int64
	Enabled  bool
	SaveSent bool
	ReadOnly bool // see ErrReadOnly
	IMAP     connect.Server
	SMTP     connect.Server // not for a read-only account
	// Sieve is for rules, and empty where Scrinium cannot change them: not for a read-only
	// account, nor for one of an OAuth provider, none of which has such a server.
	Sieve connect.Server
}

// ForSync returns an account of any user. It is not for use by the API. If
// only the password or token is unusable, the rest is returned along with the error.
func (s *Store) ForSync(ctx context.Context, id int64) (out ForSync, err error) {
	if out.UserID, err = s.q.AccountUser(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return out, err
	}
	a, sealed, err := s.get(ctx, s.q, out.UserID, id)
	if err != nil {
		return out, err
	}
	out.Enabled, out.SaveSent, out.ReadOnly = a.Enabled, a.SaveSent, a.ReadOnly
	l, err := s.login(a, sealed)
	out.IMAP, out.SMTP = a.imapServer(l), a.smtpServer(l)
	if a.AuthMethod == Password && !a.ReadOnly {
		out.Sieve = a.sieveServer(l)
	}
	return out, err
}

// IDs returns the accounts of all users.
func (s *Store) IDs(ctx context.Context) ([]int64, error) { return s.q.AccountIDs(ctx) }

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

// smtpServer is empty for a read-only account, whatever it has from before.
func (in Settings) smtpServer(l login) connect.Server {
	if in.ReadOnly {
		return connect.Server{}
	}
	return connect.Server{Host: in.SMTPHost, Port: in.SMTPPort, Security: in.SMTPSecurity, Username: in.Username, Password: l.password, Token: l.token}
}

const sievePort = 4190

func (in Settings) sieveServer(l login) connect.Server {
	s := connect.Server{Host: in.SieveHost, Port: in.SievePort, Security: in.SieveSecurity, Username: in.Username, Password: l.password}
	if s.Host == "" {
		s.Host = in.IMAPHost
	}
	if s.Port == 0 {
		s.Port = sievePort
	}
	if s.Security == "" {
		// The password only goes out unencrypted where the user has allowed that already.
		if s.Security = connect.StartTLS; in.IMAPSecurity == connect.None {
			s.Security = connect.None
		}
	}
	return s
}

// SetRules remembers what was seen in the script on the server. It tells whether that is new.
func (s *Store) SetRules(ctx context.Context, id int64, has bool, reply *AutoReply) (changed bool, err error) {
	p := queries.SetRulesParams{HasRules: has, ID: id}
	if reply != nil {
		p.ReplyOn, p.ReplyFrom, p.ReplyUntil = true, reply.From, reply.Until
	}
	n, err := s.q.SetRules(ctx, p)
	return n > 0, err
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

func (s *Store) setSecret(ctx context.Context, q *queries.Queries, id int64, sec secret) (sealed []byte, err error) {
	if sealed, err = s.box.Seal([]byte(sec.value), sec.context(id)); err != nil {
		return nil, err
	}
	method, provider := Password, sql.NullString{}
	if sec.provider != "" {
		method, provider = XOAuth2, text(sec.provider)
	}
	return sealed, q.SetSecret(ctx, queries.SetSecretParams{AuthMethod: string(method), OauthProvider: provider, SecretEnc: sealed, ID: id})
}

// text is for columns that can be NULL. An empty text is not.
func text(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

// sameConnection reports whether the password would go to the same place.
func (in Settings) sameConnection(other Settings) bool {
	return in.IMAPHost == other.IMAPHost && in.IMAPPort == other.IMAPPort && in.IMAPSecurity == other.IMAPSecurity &&
		in.SMTPHost == other.SMTPHost && in.SMTPPort == other.SMTPPort && in.SMTPSecurity == other.SMTPSecurity &&
		in.SieveHost == other.SieveHost && in.SievePort == other.SievePort && in.SieveSecurity == other.SieveSecurity &&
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
	in.SieveHost = strings.ToLower(strings.TrimSpace(in.SieveHost))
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
	withoutSMTP := in.ReadOnly && in.SMTPHost == ""
	if withoutSMTP {
		in.SMTPPort, in.SMTPSecurity = 465, connect.TLS // to begin with, if it ever gets one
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
		if s.name == "SMTP" && withoutSMTP {
			continue
		}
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
	switch {
	case in.SieveHost != "" && !validHost.MatchString(in.SieveHost):
		return invalid.New(phrase.BadHost.Say("ManageSieve"))
	case in.SievePort < 0 || in.SievePort > 65535:
		return invalid.New(phrase.BadPort.Say("ManageSieve"))
	}
	switch in.SieveSecurity {
	case "", connect.TLS, connect.StartTLS, connect.None:
		return nil
	}
	return invalid.New(phrase.BadSecurity.Say("ManageSieve"))
}

func checkPassword(password string) error {
	if password == "" || len(password) > 1024 || !utf8.ValidString(password) || hasControl(password) {
		return invalid.New(phrase.EnterMailPassword.Say())
	}
	return nil
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }
