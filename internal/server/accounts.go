package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/find"
	"github.com/juggle55/scrinium/internal/phrase"
)

const connectionTestTimeout = 15 * time.Second

func (s *server) listAccounts(ctx context.Context, _ none) ([]accounts.Account, error) {
	return s.opts.Accounts.List(ctx, userID(ctx))
}

// maxAccountJSON has room for a picture.
const maxAccountJSON = 16<<10 + accounts.MaxPicture*4/3

// createRequest is an account, its passwords and its picture.
type createRequest struct {
	accounts.Settings
	accounts.Passwords
	accounts.PictureChange
}

// UnmarshalJSON turns on what the request does not mention.
func (req *createRequest) UnmarshalJSON(text []byte) error {
	type fields createRequest
	given := fields{Settings: accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{SaveSent: true, SaveDrafts: true}}}
	err := json.Unmarshal(text, &given)
	if given.Mail != nil && *given.Mail == (accounts.MailSettings{SaveSent: true, SaveDrafts: true}) {
		given.Mail = nil // it was not mentioned either
	}
	*req = createRequest(given)
	return err
}

// createAccount logs in to the calendar server first, and stores nothing if that fails. Mail is only
// tried if the user wants that, see testAccount.
func (s *server) createAccount(ctx context.Context, in with[createRequest]) (a accounts.Account, err error) {
	picture, err := in.Body.PNG()
	if err != nil {
		return a, err
	}
	servers, err := s.opts.Accounts.Servers(ctx, userID(ctx), 0, in.Body.Settings, in.Body.Passwords)
	if err != nil {
		return a, err
	}
	found, err := s.findCollections(ctx, servers.DAV)
	if err != nil {
		return a, err
	}
	if a, err = s.opts.Accounts.Create(ctx, userID(ctx), in.Body.Settings, in.Body.Passwords); err == nil {
		s.opts.Sync.Refresh(a.ID)
		s.davChanged(ctx, userID(ctx), a.ID, found)
		if picture != nil {
			a.Picture, err = s.opts.Accounts.SetPicture(ctx, userID(ctx), a.ID, picture)
		}
	}
	return a, err
}

// accountChange keeps the stored passwords and the picture if there are none in it.
type accountChange struct {
	accounts.Settings
	accounts.Passwords
	accounts.PictureChange
}

// updateAccount changes the fields that are given and keeps the rest. Null takes mail, or calendars and contacts,
// out of the account.
func (s *server) updateAccount(ctx context.Context, in byIDWith[partial[accountChange]]) (a accounts.Account, err error) {
	edit := func(current *accounts.Settings) error {
		changed := accountChange{Settings: *current}
		err := in.Body.over(&changed)
		*current = changed.Settings
		return err
	}
	g, err := s.may(ctx, access.Write, access.Account, in.ID)
	if err != nil {
		return a, err
	}
	passwords := in.Body.Given.Passwords
	picture, err := in.Body.Given.PNG()
	if err != nil {
		return a, err
	}
	server, err := s.opts.Accounts.DAVAfterChange(ctx, g.Owner, in.ID, edit, passwords)
	if err != nil {
		return a, err
	}
	found, err := s.findCollections(ctx, server)
	if err != nil {
		return a, err
	}
	err = s.changeAccount(ctx, in.ID, func(owner int64) (err error) {
		a, err = s.opts.Accounts.Update(ctx, owner, in.ID, edit, passwords)
		if err == nil && in.Body.Given.NewPicture != nil {
			a.Picture, err = s.opts.Accounts.SetPicture(ctx, owner, in.ID, picture)
		}
		return err
	})
	if err != nil {
		return a, err
	}
	s.davChanged(ctx, g.Owner, in.ID, found)
	if m := in.Body.Given.Mail; m != nil && m.Email != "" {
		s.opts.Rules.SendersChanged(userID(ctx), in.ID)
	}
	return a, nil
}

// getAccountPicture is also for those who share the whole account: they see its button, too.
func (s *server) getAccountPicture(w http.ResponseWriter, r *http.Request, in byID) {
	g, err := s.mayShared(r.Context(), access.Read, access.Mail, in.ID)
	if err != nil { // it may have no mail
		g, err = s.may(r.Context(), access.Read, access.Account, in.ID)
	}
	var data []byte
	if err == nil {
		data, err = s.opts.Accounts.Picture(r.Context(), g.Owner, in.ID)
	}
	if err != nil {
		fail(w, err)
		return
	}
	writePicture(w, r, "image/png", "picture", data)
}

const maxAccountOrder = 1000

// accountOrder has the ids of accounts, the first one first.
type accountOrder struct {
	IDs []int64 `json:"ids"`
}

// sortAccounts puts the accounts of the user into an order. What others share has none.
func (s *server) sortAccounts(ctx context.Context, in with[accountOrder]) error {
	if len(in.Body.IDs) > maxAccountOrder {
		return errBadRequest
	}
	for _, id := range in.Body.IDs {
		if _, err := s.may(ctx, access.Read, access.Account, id); err != nil {
			return err
		}
	}
	return s.opts.Accounts.Sort(ctx, userID(ctx), in.Body.IDs)
}

// setPace says how often to look at an account. Unlike other changes of an account, it needs no new
// connection.
func (s *server) setPace(ctx context.Context, in byIDWith[accounts.Pace]) error {
	g, err := s.may(ctx, access.Write, access.Account, in.ID)
	if err == nil {
		err = s.opts.Accounts.SetPace(ctx, g.Owner, in.ID, in.Body)
	}
	if err == nil {
		s.opts.Sync.PaceChanged(g.Owner)
		s.opts.DAVSync.PaceChanged(g.Owner)
	}
	return err
}

func (s *server) deleteAccount(ctx context.Context, in byID) error {
	err := s.changeAccount(ctx, in.ID, func(owner int64) error {
		return s.opts.Accounts.Delete(ctx, owner, in.ID)
	})
	if err == nil {
		s.opts.DAVSync.AccountRemoved(in.ID)
	}
	return err
}

const calendarTimeout = 20 * time.Second

// findCollections logs in to a calendar server. It finds nothing without one.
func (s *server) findCollections(ctx context.Context, server *accounts.DAVServer) (found davstore.Found, err error) {
	if server == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, calendarTimeout)
	defer cancel()
	err = contain.Panics(func() (err error) {
		found, err = s.opts.DAV.Find(ctx, *server)
		return err
	})
	return found, err
}

// davChanged goes on with an account that was stored. found is what its server has, if that was asked.
func (s *server) davChanged(ctx context.Context, owner, id int64, found davstore.Found) {
	ctx = context.WithoutCancel(ctx)
	if found != nil {
		if err := s.opts.DAV.SaveFound(ctx, id, found); err != nil {
			slog.Warn("cannot store the calendars of a new login, the sync does it", "account", id, "err", err)
		}
	}
	s.opts.DAVSync.AccountChanged(ctx, id)
	// Whether something can be changed depends on the account.
	for _, status := range []events.Type{events.TypeCalendarStatus, events.TypeContactsStatus} {
		s.opts.Events.Publish(owner, events.Event{Type: status})
	}
}

// --- finding a calendar server ---------------------------------------------------

// calendarServerOf is whose server to look for: an address of mail, or a domain.
type calendarServerOf struct {
	Of string `json:"of"`
}

type foundCalendarServer struct {
	Address string `json:"address"`
	// ContactsAddress is only there if the contacts are somewhere else.
	ContactsAddress string `json:"contactsAddress,omitempty"`
}

// findCalendarServer asks the domain, without any password, before the user decides to trust what it says.
func (s *server) findCalendarServer(ctx context.Context, in with[calendarServerOf]) (out foundCalendarServer, err error) {
	domain := find.Domain(in.Body.Of)
	if domain == "" {
		return out, invalid.New(phrase.CalendarAddress.Say())
	}
	calendars, contacts := s.opts.Finder.Find(ctx, domain)
	switch {
	case calendars == "" && contacts == "":
		return out, refuse(http.StatusNotFound, phrase.CalendarNotFound.Say(domain))
	case calendars == "":
		calendars = contacts
	}
	if out.Address = calendars; contacts != calendars {
		out.ContactsAddress = contacts
	}
	return out, nil
}

// mailServerOf is an address of mail, or a domain.
type mailServerOf struct {
	Of string `json:"of"`
}

// findMailServer asks the name server whose mail server a domain has, for the form of an account. It has no
// password. Without a result, the user enters the servers.
func (s *server) findMailServer(ctx context.Context, in with[mailServerOf]) (out find.Found, err error) {
	domain := find.Domain(in.Body.Of)
	if domain == "" {
		return out, invalid.New(phrase.BadEmail.Say())
	}
	return s.opts.MailFinder.Find(ctx, domain), nil
}

// changeAccount runs change while the account's sync is stopped. Accounts of
// other users are refused before touching their sync.
func (s *server) changeAccount(ctx context.Context, id int64, change func(owner int64) error) error {
	g, err := s.may(ctx, access.Write, access.Account, id)
	if err != nil {
		return err
	}
	err = s.opts.Sync.Change(id, func() error { return change(g.Owner) })
	s.opts.Send.AccountChanged(g.Owner, id)
	return err
}

// --- addresses to send from ------------------------------------------------------

const maxSenderJSON = 64 << 10 // more than a signature itself, because of escaping

func (s *server) addSender(ctx context.Context, in byIDWith[accounts.NewSender]) (sender accounts.Sender, err error) {
	g, err := s.may(ctx, access.Write, access.Mail, in.ID)
	if err != nil {
		return sender, err
	}
	sender, err = s.opts.Accounts.AddSender(ctx, g.Owner, in.ID, in.Body)
	if err == nil {
		s.opts.Rules.SendersChanged(g.Owner, in.ID)
	}
	return sender, err
}

type senderOf struct {
	ID     int64 `path:"id"` // of the account
	Sender int64 `path:"sender"`
}

type senderChangeIn struct {
	senderOf
	Body accounts.SenderChange
}

// updateSender changes the fields that are given.
func (s *server) updateSender(ctx context.Context, in senderChangeIn) (sender accounts.Sender, err error) {
	owner, err := s.senderToChange(ctx, in.senderOf)
	if err != nil {
		return sender, err
	}
	sender, err = s.opts.Accounts.ChangeSender(ctx, owner, in.ID, in.Sender, in.Body)
	if err == nil && (in.Body.Name != nil || in.Body.Default != nil) {
		s.opts.Rules.SendersChanged(owner, in.ID)
	}
	return sender, err
}

func (s *server) deleteSender(ctx context.Context, in senderOf) error {
	owner, err := s.senderToChange(ctx, in)
	if err != nil {
		return err
	}
	err = s.opts.Accounts.RemoveSender(ctx, owner, in.ID, in.Sender)
	s.opts.Send.AccountChanged(owner, in.ID)
	if err == nil {
		s.opts.Rules.SendersChanged(owner, in.ID)
	}
	return err
}

// senderToChange asks about both ids.
func (s *server) senderToChange(ctx context.Context, in senderOf) (owner int64, err error) {
	g, err := s.may(ctx, access.Write, access.Account, in.ID)
	if err == nil {
		_, err = s.may(ctx, access.Write, access.Sender, in.Sender)
	}
	return g.Owner, err
}

// --- trying the connection -------------------------------------------------------

// accountTest is what to try. Without a password, the stored one of the account
// is used, if it was entered for the same servers.
type accountTest struct {
	accounts.Settings
	accounts.Passwords
	AccountID int64 `json:"accountId,omitempty"`
}

// accountTestResult is null for what the account does not have.
type accountTestResult struct {
	IMAP *connectionResult `json:"imap"`
	SMTP *connectionResult `json:"smtp"` // a read-only account has no login for sending
	DAV  *connectionResult `json:"dav"`
}

type connectionResult struct {
	OK    bool        `json:"ok"`
	Error phrase.Text `json:"error,omitempty"`
}

// testAccount tries to log in without saving anything.
func (s *server) testAccount(ctx context.Context, in with[accountTest]) (out accountTestResult, err error) {
	req, owner := in.Body, userID(ctx)
	if req.AccountID != 0 {
		g, err := s.may(ctx, access.Write, access.Account, req.AccountID)
		if err != nil {
			return out, err
		}
		owner = g.Owner
	}
	servers, err := s.opts.Accounts.Servers(ctx, owner, req.AccountID, req.Settings, req.Passwords)
	if err != nil {
		return out, err
	}
	var trying sync.WaitGroup
	trying.Go(func() {
		if servers.DAV != nil {
			_, err := s.findCollections(ctx, servers.DAV)
			out.DAV = toResult(err)
		}
	})
	if servers.IMAP.Host != "" {
		imapErr, smtpErr := tryLogins(ctx, servers.IMAP, servers.SMTP)
		out.IMAP = toResult(imapErr)
		if servers.SMTP.Host != "" {
			out.SMTP = toResult(smtpErr)
		}
	}
	trying.Wait()
	return out, nil
}

// tryLogins logs in to both servers at once, if there is one for sending.
func tryLogins(ctx context.Context, imapServer, smtpServer connect.Server) (imapErr, smtpErr error) {
	ctx, cancel := context.WithTimeout(ctx, connectionTestTimeout)
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() {
		imapErr = contain.Panics(func() error {
			client, err := connect.IMAP(ctx, imapServer, nil)
			if err == nil {
				client.Close() //nolint:errcheck
			}
			return err
		})
	})
	if smtpServer.Host == "" {
		wg.Wait()
		return imapErr, nil
	}
	wg.Go(func() {
		smtpErr = contain.Panics(func() error {
			client, err := connect.SMTP(ctx, smtpServer)
			if err == nil {
				client.Close() //nolint:errcheck
			}
			return err
		})
	})
	wg.Wait()
	return imapErr, smtpErr
}

func toResult(err error) *connectionResult {
	var refused *connect.Error
	var dav *dav.Error
	switch {
	case err == nil:
		return &connectionResult{OK: true}
	case errors.As(err, &refused):
		return &connectionResult{Error: refused.Message}
	case errors.As(err, &dav):
		return &connectionResult{Error: dav.Message}
	}
	slog.Error("cannot test an account", "err", err)
	return &connectionResult{Error: phrase.InternalError.Say()}
}
