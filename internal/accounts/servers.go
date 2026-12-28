package accounts

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/url"
	"reflect"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/secrets"
)

// This file is about how to connect: for the workers in the background, and for trying settings
// before they are stored.

// DAVServer is how to reach the calendars and contacts of an account.
type DAVServer struct {
	Address  *url.URL
	Contacts *url.URL // the same if there is only one
	Username string
	Builtin  bool
	password string
	others   []string
	// What it was made of, see Mark.
	sealed                   []byte
	address, contactsAddress string
}

// Client returns a client for calendars or address books. The password goes to no other places
// than those that it was entered for.
func (d DAVServer) Client(content *dav.Content) *dav.Client {
	address := d.Address
	if content == dav.AddressBooks {
		address = d.Contacts
	}
	c := dav.New(address, d.Username, d.password)
	if d.Builtin {
		return c
	}
	return c.Allow(d.others)
}

// Mark is what is stored of a server and its login. It is different after each change of them, also after
// entering the same password again.
type Mark struct {
	Username, Address, ContactsAddress string
	Sealed                             []byte
}

// Mark is for finding out whether the server is still the one that something was loaded from.
func (d DAVServer) Mark() Mark { return Mark{d.Username, d.address, d.contactsAddress, d.sealed} }

// Servers is how to connect. What an account does not have is empty or nil.
type Servers struct {
	IMAP connect.Server
	SMTP connect.Server // not for a read-only account
	DAV  *DAVServer
}

// Servers returns how to connect with the given settings, to try them. What there is no password for
// is done with the stored one of account id, under the same condition as in Update. The
// id is 0 for a new account.
func (s *Store) Servers(ctx context.Context, userID, id int64, in Settings, p Passwords) (out Servers, err error) {
	g, err := p.secrets()
	if err != nil {
		return out, err
	}
	var was stored
	if id != 0 {
		if was, err = s.one(ctx, userID, id); err != nil {
			return out, err
		}
	}
	in = in.clone()
	if err := in.normalize(); err != nil {
		return out, err
	}
	return s.servers(was, in, g)
}

// DAVAfterChange returns the calendar server as it would be after a change as in Update, to try it before. It is
// nil if the change does not concern it.
func (s *Store) DAVAfterChange(ctx context.Context, userID, id int64, edit func(*Settings) error, p Passwords) (*DAVServer, error) {
	g, err := p.secrets()
	if err != nil {
		return nil, err
	}
	was, err := s.one(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	in, err := changed(was, edit)
	if err != nil || in.DAV == nil || was.DAV != nil && g.dav == nil && reflect.DeepEqual(*in.DAV, was.DAV.normalized()) {
		return nil, err
	}
	out, err := s.servers(was, in, g)
	return out.DAV, err
}

func (s *Store) servers(was stored, in Settings, g given) (out Servers, err error) {
	mail, dav, err := plan(was, in, g)
	if err != nil {
		return out, err
	}
	var ofMail login
	if in.Mail != nil {
		if ofMail, err = s.open(was.ID, mail); err != nil {
			return out, err
		}
		out.IMAP, out.SMTP = in.Mail.imapServer(ofMail), in.smtpServer(ofMail)
	}
	if in.DAV != nil {
		l := ofMail
		if dav != nil {
			if l, err = s.open(was.ID, dav); err != nil {
				return out, err
			}
		}
		out.DAV, err = s.davServer(*in.DAV, l)
	}
	return out, err
}

func (s *Store) open(accountID int64, l *signIn) (login, error) {
	if l.secret != nil {
		return login{password: l.secret.value}, nil
	}
	return s.login(accountID, l.old)
}

func (s *Store) davServer(in DAVSettings, l login) (*DAVServer, error) {
	d := &DAVServer{Username: in.Username, Builtin: in.Builtin, password: l.password, sealed: l.sealed}
	if in.Builtin {
		if s.builtin == nil {
			return nil, ErrNoBuiltin
		}
		d.Address, d.Contacts = s.builtin, s.builtin
		return d, nil
	}
	d.address, d.contactsAddress, d.others = in.Address, in.ContactsAddress, in.places()
	var err error
	if d.Address, err = url.Parse(in.Address); err != nil {
		return nil, err
	}
	if d.Contacts = d.Address; in.ContactsAddress != "" {
		d.Contacts, err = url.Parse(in.ContactsAddress)
	}
	return d, err
}

// ForSync is what background work needs to know about an account with mail.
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
// An account without mail is ErrNotFound.
func (s *Store) ForSync(ctx context.Context, id int64) (out ForSync, err error) {
	a, userID, err := s.ofAnyone(ctx, id)
	if err == nil && a.Mail == nil {
		err = ErrNotFound
	}
	if out.UserID = userID; err != nil {
		return out, err
	}
	out.Enabled, out.SaveSent, out.ReadOnly = a.Enabled, a.Mail.SaveSent, a.ReadOnly
	l, err := s.login(id, a.mailLogin)
	in := a.Settings()
	out.IMAP, out.SMTP = in.Mail.imapServer(l), in.smtpServer(l)
	if a.Mail.AuthMethod == Password && !a.ReadOnly {
		out.Sieve = in.Mail.sieveServer(l)
	}
	return out, err
}

// ForDAV is the same for an account with calendars and contacts.
type ForDAV struct {
	UserID  int64
	Enabled bool
	Builtin bool
	Server  DAVServer // empty with an error
}

// ForDAV returns an account of any user. One without calendars and contacts is ErrNotFound.
func (s *Store) ForDAV(ctx context.Context, id int64) (out ForDAV, err error) {
	a, userID, err := s.ofAnyone(ctx, id)
	if err == nil && a.DAV == nil {
		err = ErrNotFound
	}
	if out.UserID = userID; err != nil {
		return out, err
	}
	out.Enabled, out.Builtin = a.Enabled, a.DAV.Builtin
	l, err := s.login(id, a.davLogin)
	if err != nil {
		return out, err
	}
	server, err := s.davServer(a.DAV.DAVSettings, l)
	if err != nil {
		return out, err
	}
	out.Server = *server
	return out, nil
}

func (s *Store) ofAnyone(ctx context.Context, id int64) (a stored, userID int64, err error) {
	if userID, err = s.q.AccountUser(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return a, 0, err
	}
	a, err = s.one(ctx, userID, id)
	return a, userID, err
}

// WithMail returns the accounts of all users that have mail.
func (s *Store) WithMail(ctx context.Context) ([]int64, error) { return s.q.WithMail(ctx) }

// WithDAV returns those that have calendars and contacts.
func (s *Store) WithDAV(ctx context.Context) ([]int64, error) { return s.q.WithDAV(ctx) }

// login is what an account proves its identity with.
type login struct {
	password string
	token    func(ctx context.Context, refused string) (string, error)
	sealed   []byte // what the password was made of
}

// login decrypts the stored password, or prepares getting access tokens.
func (s *Store) login(accountID int64, l *storedLogin) (login, error) {
	if l.Method == string(XOAuth2) {
		return s.tokenLogin(accountID, l)
	}
	if len(l.SecretEnc) == 0 {
		return login{}, ErrPasswordNeeded
	}
	plain, err := s.box.Open(l.SecretEnc, secret{}.context(l.ID))
	if errors.Is(err, secrets.ErrOtherKey) || errors.Is(err, secrets.ErrMalformed) {
		return login{}, ErrPasswordNeeded
	}
	return login{password: string(plain), sealed: bytes.Clone(l.SecretEnc)}, err
}

func (in MailSettings) imapServer(l login) connect.Server {
	return connect.Server{Host: in.IMAPHost, Port: in.IMAPPort, Security: in.IMAPSecurity, Username: in.Username, Password: l.password, Token: l.token}
}

// smtpServer is empty for a read-only account, whatever it has from before.
func (in Settings) smtpServer(l login) connect.Server {
	if in.ReadOnly {
		return connect.Server{}
	}
	m := in.Mail
	return connect.Server{Host: m.SMTPHost, Port: m.SMTPPort, Security: m.SMTPSecurity, Username: m.Username, Password: l.password, Token: l.token}
}

const sievePort = 4190

func (in MailSettings) sieveServer(l login) connect.Server {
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
