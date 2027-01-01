// Package accounts stores the accounts of each user, with mail, with calendars and contacts, or
// with both, and their logins. Passwords and refresh tokens are encrypted, see package secrets.
package accounts

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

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
	// ErrNoBuiltin means that the administrator has not set a calendar server.
	ErrNoBuiltin = errors.New("no calendar server is configured")
)

// Account is a stored account. The passwords are never part of it. Its first fields are those of
// Settings, so that a change can be laid over them.
type Account struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Icon     Icon   `json:"icon"` // empty for its letter
	Enabled  bool   `json:"enabled"`
	ReadOnly bool   `json:"readOnly"`
	// Picture goes before the icon. It is empty without one, and otherwise another text for each picture.
	Picture string `json:"picture,omitempty"`
	Pace
	Mail *Mail `json:"mail"` // null if it has none
	DAV  *DAV  `json:"dav"`  // the same for calendars, contacts and tasks
}

// Mail is what an account has of mail.
type Mail struct {
	MailSettings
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

// DAV is what an account has of calendars, contacts and tasks.
type DAV struct {
	DAVSettings
	// HasPassword is about the login that it uses, which can be that of the mail.
	HasPassword bool `json:"hasPassword"`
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

// Settings returns what the user can edit.
func (a Account) Settings() Settings {
	in := Settings{Name: a.Name, Color: a.Color, Icon: a.Icon, Enabled: a.Enabled, ReadOnly: a.ReadOnly}
	if a.Mail != nil {
		in.Mail = &a.Mail.MailSettings
	}
	if a.DAV != nil {
		in.DAV = &a.DAV.DAVSettings
	}
	return in.clone()
}

// Senders are the addresses to send from. An account without mail has none.
func (a Account) Senders() []Sender {
	if a.Mail == nil {
		return nil
	}
	return a.Mail.Senders
}

// AuthServer is that of its mail, see Mail.
func (a Account) AuthServer() string {
	if a.Mail == nil {
		return ""
	}
	return a.Mail.AuthServer
}

// Passwords are those that the user has entered. Nil keeps the stored one, which is only
// allowed while it goes to the same places: otherwise someone with access to an open session
// could send it to a server of their own.
type Passwords struct {
	Password *string `json:"password,omitempty"` // of the mail
	// DAVPassword is for a login of its own, not for that of the mail.
	DAVPassword *string `json:"davPassword,omitempty"`
}

// MailPassword is for an account with one login.
func MailPassword(password string) Passwords { return Passwords{Password: &password} }

func (p Passwords) secrets() (g given, err error) {
	if p.Password != nil {
		if err := checkPassword(*p.Password); err != nil {
			return g, err
		}
		g.mail = &secret{value: *p.Password}
	}
	if p.DAVPassword != nil {
		if err := checkDAVPassword(*p.DAVPassword); err != nil {
			return g, err
		}
		g.dav = &secret{value: *p.DAVPassword}
	}
	return g, nil
}

// given are new secrets.
type given struct{ mail, dav *secret }

// Store reads and writes accounts. Every method is limited to one user; other
// users' accounts are ErrNotFound.
type Store struct {
	db        *sql.DB
	q         *queries.Queries
	box       *secrets.Box
	builtin   *url.URL                   // the calendar server of the administrator, or nil
	providers map[string]*oauth.Provider // by id
	minPace   int                        // see SetMinPace
	// Minute is what one of those in a Pace takes. It is shorter in tests.
	Minute time.Duration

	tokensMu sync.Mutex
	tokens   map[int64]*accessToken // by account
}

// NewStore returns a Store. Without a key (nil box), accounts can be listed
// and deleted, but no password can be stored or read.
//
// Accounts of OAuth providers that are not passed cannot log in.
func NewStore(db *sql.DB, box *secrets.Box, providers ...*oauth.Provider) *Store {
	s := &Store{db: db, q: queries.New(db), box: box, providers: map[string]*oauth.Provider{}, tokens: map[int64]*accessToken{}, Minute: time.Minute}
	for _, p := range providers {
		s.providers[p.ID] = p
	}
	return s
}

// SetBuiltin says where the calendar server of the administrator is, before anything else is
// done with the Store. No account has this address in the database.
func (s *Store) SetBuiltin(address *url.URL) { s.builtin = address }

// Builtin returns that address, or an empty text.
func (s *Store) Builtin() string {
	if s.builtin == nil {
		return ""
	}
	return s.builtin.String()
}

// HasKey reports whether passwords can be stored.
func (s *Store) HasKey() bool { return s.box != nil }

// --- reading -----------------------------------------------------------------------

// stored is an account with its logins, which can be the same.
type stored struct {
	Account
	mailLogin, davLogin *storedLogin
}

type storedLogin struct {
	queries.LoginsRow
	hosts []string
}

// load returns the accounts of a user in the order they were added, or only the one with an id.
func (s *Store) load(ctx context.Context, q *queries.Queries, userID, id int64) (list []stored, err error) {
	rows, err := q.Accounts(ctx, queries.AccountsParams{UserID: userID, AccountID: id})
	if err != nil {
		return nil, err
	}
	logins, err := q.Logins(ctx, queries.LoginsParams{UserID: userID, AccountID: id})
	if err != nil {
		return nil, err
	}
	byID := map[int64]*storedLogin{}
	for _, l := range logins {
		login := &storedLogin{LoginsRow: l}
		if err := json.Unmarshal([]byte(l.Hosts), &login.hosts); err != nil {
			return nil, fmt.Errorf("login %d: %w", l.ID, err)
		}
		byID[l.ID] = login
	}
	mails, err := q.MailSettings(ctx, queries.MailSettingsParams{UserID: userID, AccountID: id})
	if err != nil {
		return nil, err
	}
	davs, err := q.DAVSettings(ctx, queries.DAVSettingsParams{UserID: userID, AccountID: id})
	if err != nil {
		return nil, err
	}
	own, err := senders(ctx, q, userID, id)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		a := stored{Account: Account{ID: r.ID, Name: r.Name, Color: r.Color, Icon: Icon(r.Icon), Enabled: r.Enabled, ReadOnly: r.ReadOnly, Picture: r.Picture,
			Pace: Pace{SyncFoldersMinutes: r.SyncFoldersMinutes, SyncDAVMinutes: r.SyncDavMinutes}}}
		if i := slices.IndexFunc(mails, func(m queries.MailSettingsRow) bool { return m.AccountID == r.ID }); i >= 0 {
			a.mailLogin = byID[mails[i].LoginID]
			a.Mail = s.mail(mails[i], a.mailLogin)
			a.Mail.Senders = own[r.ID]
		}
		if i := slices.IndexFunc(davs, func(d queries.DavSetting) bool { return d.AccountID == r.ID }); i >= 0 {
			a.davLogin = byID[davs[i].LoginID]
			a.DAV = s.dav(davs[i], a.davLogin, a.davLogin == a.mailLogin)
		}
		list = append(list, a)
	}
	return list, nil
}

func (s *Store) mail(r queries.MailSettingsRow, l *storedLogin) *Mail {
	m := &Mail{
		MailSettings: MailSettings{
			Email:    r.Email,
			IMAPHost: r.IMAPHost, IMAPPort: r.IMAPPort, IMAPSecurity: connect.Security(r.IMAPSecurity),
			SMTPHost: r.SMTPHost, SMTPPort: r.SMTPPort, SMTPSecurity: connect.Security(r.SMTPSecurity),
			Username: l.Username, SaveSent: r.SaveSent, SaveDrafts: r.SaveDrafts,
			SieveHost: r.SieveHost, SievePort: int(r.SievePort), SieveSecurity: connect.Security(r.SieveSecurity),
		},
		AuthMethod: AuthMethod(l.Method), Provider: l.OauthProvider, AuthServer: r.AuthServer, HasRules: r.HasRules,
	}
	if r.ReplyOn {
		m.AutoReply = &AutoReply{r.ReplyFrom, r.ReplyUntil}
	}
	usable := s.box.Matches(l.SecretEnc)
	m.HasPassword = usable && m.AuthMethod == Password
	m.NeedsSignIn = !usable && m.AuthMethod == XOAuth2
	return m
}

func (s *Store) dav(r queries.DavSetting, l *storedLogin, shared bool) *DAV {
	d := &DAV{DAVSettings: DAVSettings{Builtin: r.Builtin, Address: r.Address, ContactsAddress: r.ContactsAddress, MailLogin: shared, Username: l.Username}, HasPassword: s.box.Matches(l.SecretEnc)}
	if d.Builtin {
		d.Address = s.Builtin()
		return d
	}
	own := d.addresses()
	for _, host := range l.hosts {
		if strings.HasPrefix(host, "https://") && !slices.Contains(own, host) {
			d.AlsoTo = append(d.AlsoTo, host)
		}
	}
	return d
}

func (s *Store) get(ctx context.Context, q *queries.Queries, userID, id int64) (stored, error) {
	if id == 0 { // would mean all
		return stored{}, ErrNotFound
	}
	list, err := s.load(ctx, q, userID, id)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return stored{}, err
	}
	return list[0], nil
}

// view reads in one transaction, so that the parts of an account fit together.
func (s *Store) view(ctx context.Context, see func(q *queries.Queries) error) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error { return see(s.q.WithTx(tx)) })
}

// List returns the user's accounts in the order they were added.
func (s *Store) List(ctx context.Context, userID int64) ([]Account, error) {
	out := []Account{} // not nil: it becomes [] in JSON
	err := s.view(ctx, func(q *queries.Queries) error {
		list, err := s.load(ctx, q, userID, 0)
		for _, a := range list {
			out = append(out, a.Account)
		}
		return err
	})
	return out, err
}

// Get returns one account.
func (s *Store) Get(ctx context.Context, userID, id int64) (Account, error) {
	a, err := s.one(ctx, userID, id)
	return a.Account, err
}

func (s *Store) one(ctx context.Context, userID, id int64) (a stored, err error) {
	err = s.view(ctx, func(q *queries.Queries) (err error) {
		a, err = s.get(ctx, q, userID, id)
		return err
	})
	return a, err
}

// Count returns how many accounts a user has.
func (s *Store) Count(ctx context.Context, userID int64) (int, error) {
	n, err := s.q.CountAccounts(ctx, userID)
	return int(n), err
}

// --- changing ------------------------------------------------------------------------

// signIn is what one login becomes.
type signIn struct {
	old      *storedLogin // nil for a new one
	username string
	places   []string
	secret   *secret // nil keeps the old one
}

// plan says what becomes of the logins of an account, or returns ErrPasswordNeeded if one of them
// would go to a place that it was not entered for. dav is nil if it is that of the mail.
func plan(was stored, in Settings, g given) (mail, dav *signIn, err error) {
	if in.Mail != nil {
		token := g.mail == nil && was.mailLogin != nil && was.mailLogin.Method == string(XOAuth2) || g.mail != nil && g.mail.provider != ""
		mail = &signIn{old: was.mailLogin, username: in.Mail.Username, places: in.Mail.places(token), secret: g.mail}
		if token && in.DAV != nil {
			return nil, nil, invalid.New(phrase.MailOnly.Say(cmp.Or(MailOnly(in.Mail.IMAPHost), in.Mail.IMAPHost)))
		}
	}
	switch {
	case in.DAV == nil:
	case in.DAV.MailLogin:
		mail.places = append(mail.places, in.DAV.places()...)
	default:
		dav = &signIn{old: was.davLogin, username: in.DAV.Username, places: in.DAV.places(), secret: g.dav}
		if mail != nil && was.davLogin == was.mailLogin {
			dav.old = nil // it stays with the mail
		}
	}
	for _, l := range []*signIn{mail, dav} {
		if l == nil || l.secret != nil {
			continue
		}
		if l.old == nil {
			return nil, nil, ErrPasswordNeeded
		}
		if l.old.Username == l.username && !slices.ContainsFunc(l.places, func(p string) bool { return !slices.Contains(l.old.hosts, p) }) {
			continue
		}
		if l.old.Method == string(XOAuth2) {
			return nil, nil, invalid.New(phrase.FixedServers.Say())
		}
		return nil, nil, ErrPasswordNeeded
	}
	return mail, dav, nil
}

// put stores what one login becomes, and returns its id.
func (s *Store) put(ctx context.Context, q *queries.Queries, accountID int64, l *signIn) (id int64, err error) {
	if l.old != nil && l.secret == nil {
		return l.old.ID, nil // nothing about it has changed
	}
	if l.old != nil {
		id = l.old.ID
	} else if id, err = q.AddLogin(ctx, queries.AddLoginParams{AccountID: accountID, Username: l.username}); err != nil {
		return 0, err
	}
	sealed, err := s.box.Seal([]byte(l.secret.value), l.secret.context(id))
	if err != nil {
		return 0, err
	}
	places := append([]string{}, l.places...)
	slices.Sort(places)
	hosts, err := json.Marshal(slices.Compact(places))
	if err != nil {
		return 0, err
	}
	method, provider := Password, sql.NullString{}
	if l.secret.provider != "" {
		method, provider = XOAuth2, text(l.secret.provider)
	}
	return id, q.SetLogin(ctx, queries.SetLoginParams{Method: string(method), Username: l.username, OauthProvider: provider, SecretEnc: sealed, Hosts: string(hosts), ID: id})
}

// Create adds an account.
func (s *Store) Create(ctx context.Context, userID int64, in Settings, p Passwords) (Account, error) {
	g, err := p.secrets()
	if err != nil {
		return Account{}, err
	}
	a, err := s.create(ctx, userID, in, g)
	return a.Account, err
}

func (s *Store) create(ctx context.Context, userID int64, in Settings, g given) (a stored, err error) {
	in = in.clone()
	if err := in.normalize(); err != nil {
		return a, err
	}
	if !s.HasKey() {
		return a, secrets.ErrNoKey
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		id, err := q.AddAccount(ctx, queries.AddAccountParams{UserID: userID, Name: in.Name, Color: in.Color, Icon: string(in.Icon), Enabled: in.Enabled, ReadOnly: in.ReadOnly})
		if err != nil {
			return err
		}
		a, err = s.write(ctx, q, userID, stored{Account: Account{ID: id}}, in, g)
		return err
	})
	return a, err
}

// Update changes an account. edit is applied to the current settings, and can also give it
// mail or calendars, or take them away.
func (s *Store) Update(ctx context.Context, userID, id int64, edit func(*Settings) error, p Passwords) (Account, error) {
	g, err := p.secrets()
	if err != nil {
		return Account{}, err
	}
	a, err := s.update(ctx, userID, id, edit, g)
	return a.Account, err
}

func (s *Store) update(ctx context.Context, userID, id int64, edit func(*Settings) error, g given) (a stored, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		was, err := s.get(ctx, q, userID, id)
		if err != nil {
			return err
		}
		in, err := changed(was, edit)
		if err != nil {
			return err
		}
		if err := q.UpdateAccount(ctx, queries.UpdateAccountParams{Name: in.Name, Color: in.Color, Icon: string(in.Icon), Enabled: in.Enabled, ReadOnly: in.ReadOnly, UpdatedAt: db.Timestamp(time.Now()), ID: id}); err != nil {
			return err
		}
		a, err = s.write(ctx, q, userID, was, in, g)
		return err
	})
	return a, err
}

// changed returns the settings after a change, cleaned and checked.
func changed(was stored, edit func(*Settings) error) (in Settings, err error) {
	in = was.Settings()
	if err := edit(&in); err != nil {
		return in, err
	}
	return in, in.normalize()
}

// write stores the logins and the settings of an account, and forgets what belongs to servers that it
// does not have any more. It returns the account as it is then.
func (s *Store) write(ctx context.Context, q *queries.Queries, userID int64, was stored, in Settings, g given) (a stored, err error) {
	id := was.ID
	mail, dav, err := plan(was, in, g)
	if err != nil {
		return a, err
	}
	if was.DAV != nil && in.DAV != nil && was.DAV.Builtin != in.DAV.Builtin {
		return a, invalid.New(phrase.Untranslated("the built-in server is an account of its own"))
	}
	if in.DAV != nil && in.DAV.Builtin && was.DAV == nil {
		if s.builtin == nil {
			return a, ErrNoBuiltin
		}
		if has, err := q.HasBuiltin(ctx, queries.HasBuiltinParams{UserID: userID, AccountID: id}); err != nil {
			return a, err
		} else if has {
			return a, invalid.New(phrase.BuiltinOnce.Say())
		}
	}
	if m := in.Mail; m != nil && was.Mail != nil && !strings.EqualFold(m.Email, was.Mail.Email) && was.has(m.Email) {
		return a, invalid.New(phrase.SenderExists.Say(m.Email))
	}

	// First what goes, because the login of something can stay with the rest.
	switch {
	case was.Mail == nil:
	case in.Mail == nil:
		if err := removeMail(ctx, q, id); err != nil {
			return a, err
		}
	case s.mailHost(in.Mail.IMAPHost) != s.mailHost(was.Mail.IMAPHost) || in.Mail.IMAPPort != was.Mail.IMAPPort || in.Mail.Username != was.Mail.Username:
		// This is another mailbox now. Its UIDs could match cached messages of
		// the old one, so forget those.
		if err := forgetMailbox(ctx, q, id); err != nil {
			return a, err
		}
	}
	if was.DAV != nil && (in.DAV == nil || in.DAV.server() != was.DAV.normalized().server()) {
		if err := q.ForgetCollections(ctx, number(id)); err != nil {
			return a, err
		}
		if in.DAV == nil {
			if err := q.DeleteDAVSettings(ctx, id); err != nil {
				return a, err
			}
		}
	}

	var mailLogin, davLogin int64
	if m := in.Mail; m != nil {
		if mailLogin, err = s.put(ctx, q, id, mail); err != nil {
			return a, err
		}
		if err := q.PutMailSettings(ctx, queries.PutMailSettingsParams{
			AccountID: id, LoginID: mailLogin, Email: m.Email,
			IMAPHost: m.IMAPHost, IMAPPort: m.IMAPPort, IMAPSecurity: string(m.IMAPSecurity),
			SMTPHost: m.SMTPHost, SMTPPort: m.SMTPPort, SMTPSecurity: string(m.SMTPSecurity),
			SieveHost: m.SieveHost, SievePort: int64(m.SievePort), SieveSecurity: string(m.SieveSecurity),
			SaveSent: m.SaveSent, SaveDrafts: m.SaveDrafts,
		}); err != nil {
			return a, err
		}
	}
	if d := in.DAV; d != nil {
		if davLogin = mailLogin; dav != nil {
			if davLogin, err = s.put(ctx, q, id, dav); err != nil {
				return a, err
			}
		}
		if err := q.PutDAVSettings(ctx, queries.PutDAVSettingsParams{AccountID: id, LoginID: davLogin, Builtin: d.Builtin, Address: d.Address, ContactsAddress: d.ContactsAddress}); err != nil {
			return a, err
		}
	}
	if err := q.DeleteOtherLogins(ctx, queries.DeleteOtherLoginsParams{AccountID: id, MailLogin: mailLogin, DavLogin: davLogin}); err != nil {
		return a, err
	}
	return s.get(ctx, q, userID, id)
}

// normalized is without the address of the built-in server, which is only for reading.
func (d DAV) normalized() DAVSettings {
	if d.Builtin {
		d.Address = ""
	}
	return d.DAVSettings
}

func forgetMailbox(ctx context.Context, q *queries.Queries, id int64) error {
	for _, forget := range []func(context.Context, int64) error{q.ForgetMailboxes, q.ForgetAddresses, q.ForgetDraftCopies, q.ForgetPlaces} {
		if err := forget(ctx, id); err != nil {
			return err
		}
	}
	return q.ForgetCopied(ctx, number(id))
}

// removeMail takes the mail out of an account: the copy of it, the addresses to send from, and
// the share of all of it. The server is not asked and keeps everything. Drafts stay.
func removeMail(ctx context.Context, q *queries.Queries, id int64) error {
	if unsent, err := q.HasUnsent(ctx, id); err != nil {
		return err
	} else if unsent {
		return ErrUnsent
	}
	if err := forgetMailbox(ctx, q, id); err != nil {
		return err
	}
	if err := errors.Join(q.DetachDrafts(ctx, number(id)), q.EndMailShares(ctx, number(id))); err != nil {
		return err
	}
	for _, forget := range []func(context.Context, int64) error{q.ForgetSenders, q.ForgetConversationIDs, q.ForgetLater, q.ForgetAwaited, q.ForgetEndedShares, q.DeleteMailSettings} {
		if err := forget(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes an account and everything cached for it, mail and calendars alike. It refuses
// while messages wait in the outbox, because they exist nowhere else.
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

// SetRules remembers what was seen in the script on the server. It tells whether that is new.
func (s *Store) SetRules(ctx context.Context, id int64, has bool, reply *AutoReply) (changed bool, err error) {
	p := queries.SetRulesParams{HasRules: has, AccountID: id}
	if reply != nil {
		p.ReplyOn, p.ReplyFrom, p.ReplyUntil = true, reply.From, reply.Until
	}
	n, err := s.q.SetRules(ctx, p)
	return n > 0, err
}

// --- secrets ---------------------------------------------------------------------------

// secret is a password, or a refresh token of a provider.
type secret struct {
	value    string
	provider string // empty for a password
}

// context binds an encrypted secret to its login and kind, so that a password cannot be used
// as a token, or the other way round. Migration 0044 uses the same texts.
func (sec secret) context(loginID int64) string {
	if sec.provider != "" {
		return fmt.Sprintf("login:%d:oauth:%s", loginID, sec.provider)
	}
	return fmt.Sprintf("login:%d:password", loginID)
}

// text is for columns that can be NULL. An empty text is not.
func text(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func number(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
