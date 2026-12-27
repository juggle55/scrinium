package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/phrase"
)

const connectionTestTimeout = 15 * time.Second

func (s *server) listAccounts(ctx context.Context, _ none) ([]accounts.Account, error) {
	return s.opts.Accounts.List(ctx, userID(ctx))
}

// createRequest is an account and its password.
type createRequest struct {
	accounts.Settings
	Password string `json:"password"`
}

// UnmarshalJSON turns on what the request does not mention.
func (req *createRequest) UnmarshalJSON(text []byte) error {
	type fields createRequest
	var given fields
	given.Enabled, given.SaveSent, given.SaveDrafts = true, true, true
	err := json.Unmarshal(text, &given)
	*req = createRequest(given)
	return err
}

func (s *server) createAccount(ctx context.Context, in with[createRequest]) (accounts.Account, error) {
	a, err := s.opts.Accounts.Create(ctx, userID(ctx), in.Body.Settings, in.Body.Password)
	if err == nil {
		s.opts.Sync.Refresh(a.ID)
	}
	return a, err
}

// accountChange keeps the stored password if there is none in it.
type accountChange struct {
	accounts.Settings
	Password *string `json:"password,omitempty"`
}

// updateAccount changes the fields that are given and keeps the rest.
func (s *server) updateAccount(ctx context.Context, in byIDWith[partial[accountChange]]) (a accounts.Account, err error) {
	edit := func(current *accounts.Settings) error {
		changed := accountChange{Settings: *current}
		err := in.Body.over(&changed)
		*current = changed.Settings
		return err
	}
	err = s.changeAccount(ctx, in.ID, func(owner int64) (err error) {
		a, err = s.opts.Accounts.Update(ctx, owner, in.ID, edit, in.Body.Given.Password)
		return err
	})
	if err == nil && in.Body.Given.Email != "" {
		s.opts.Rules.SendersChanged(userID(ctx), in.ID)
	}
	return a, err
}

func (s *server) deleteAccount(ctx context.Context, in byID) error {
	return s.changeAccount(ctx, in.ID, func(owner int64) error {
		return s.opts.Accounts.Delete(ctx, owner, in.ID)
	})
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
// is used.
type accountTest struct {
	accounts.Settings
	Password  *string `json:"password,omitempty"`
	AccountID int64   `json:"accountId,omitempty"`
}

type accountTestResult struct {
	IMAP connectionResult `json:"imap"`
	// SMTP is null for a read-only account, which has no login for sending.
	SMTP *connectionResult `json:"smtp"`
}

type connectionResult struct {
	OK    bool        `json:"ok"`
	Error phrase.Text `json:"error,omitempty"`
}

// testAccount tries to log in without saving anything.
func (s *server) testAccount(ctx context.Context, in with[accountTest]) (out accountTestResult, err error) {
	req, owner := in.Body, userID(ctx)
	if req.Password == nil { // otherwise the account does not matter
		g, err := s.may(ctx, access.Write, access.Account, req.AccountID)
		if err != nil {
			return out, err
		}
		owner = g.Owner
	}
	imapServer, smtpServer, err := s.opts.Accounts.Servers(ctx, owner, req.AccountID, req.Settings, req.Password)
	if err != nil {
		return out, err
	}
	imapErr, smtpErr := tryLogins(ctx, imapServer, smtpServer)
	out.IMAP = toResult(imapErr)
	if smtpServer.Host != "" {
		result := toResult(smtpErr)
		out.SMTP = &result
	}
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

func toResult(err error) connectionResult {
	var refused *connect.Error
	switch {
	case err == nil:
		return connectionResult{OK: true}
	case errors.As(err, &refused):
		return connectionResult{Error: refused.Message}
	}
	slog.Error("cannot test an account", "err", err)
	return connectionResult{Error: phrase.InternalError.Say()}
}
