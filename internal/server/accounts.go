package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/phrase"
)

const connectionTestTimeout = 15 * time.Second

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Accounts.List(r.Context(), userID(r.Context()))
	respond(w, http.StatusOK, list, err)
}

// createRequest is an account and its password.
type createRequest struct {
	accounts.Settings
	Password string `json:"password"`
}

func (s *server) createAccount(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	req.Enabled, req.SaveSent, req.SaveDrafts = true, true, true // unless the request says otherwise
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	a, err := s.opts.Accounts.Create(r.Context(), userID(r.Context()), req.Settings, req.Password)
	if err != nil {
		fail(w, err)
		return
	}
	s.opts.Sync.Refresh(a.ID)
	writeJSON(w, http.StatusCreated, a)
}

// updateAccount changes the fields present in the request and keeps the rest.
func (s *server) updateAccount(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var body json.RawMessage
	var req struct {
		Password *string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := json.Unmarshal(body, &req); err != nil {
		fail(w, errBadRequest)
		return
	}
	edit := func(current *accounts.Settings) error {
		if err := json.Unmarshal(body, current); err != nil {
			return errBadRequest
		}
		return nil
	}
	var a accounts.Account
	err := s.changeAccount(r, id, func(owner int64) (err error) {
		a, err = s.opts.Accounts.Update(r.Context(), owner, id, edit, req.Password)
		return err
	})
	respond(w, http.StatusOK, a, err)
}

func (s *server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	err := s.changeAccount(r, id, func(owner int64) error {
		return s.opts.Accounts.Delete(r.Context(), owner, id)
	})
	respond(w, http.StatusNoContent, nil, err)
}

// changeAccount runs change while the account's sync is stopped. Accounts of
// other users are refused before touching their sync.
func (s *server) changeAccount(r *http.Request, id int64, change func(owner int64) error) error {
	g, err := s.may(r.Context(), access.Write, access.Account, id)
	if err != nil {
		return err
	}
	err = s.opts.Sync.Change(id, func() error { return change(g.Owner) })
	s.opts.Send.AccountChanged(g.Owner, id)
	return err
}

// --- addresses to send from ------------------------------------------------------

const maxSenderJSON = 64 << 10 // more than a signature itself, because of escaping

func (s *server) addSender(w http.ResponseWriter, r *http.Request) {
	var req accounts.NewSender
	if err := readLargeJSON(w, r, &req, maxSenderJSON); err != nil {
		fail(w, err)
		return
	}
	g, err := s.may(r.Context(), access.Write, access.Account, pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	sender, err := s.opts.Accounts.AddSender(r.Context(), g.Owner, pathID(r), req)
	respond(w, http.StatusCreated, sender, err)
}

// updateSender changes the fields present in the request.
func (s *server) updateSender(w http.ResponseWriter, r *http.Request) {
	var req accounts.SenderChange
	if err := readLargeJSON(w, r, &req, maxSenderJSON); err != nil {
		fail(w, err)
		return
	}
	owner, err := s.senderToChange(r)
	if err != nil {
		fail(w, err)
		return
	}
	sender, err := s.opts.Accounts.ChangeSender(r.Context(), owner, pathID(r), senderID(r), req)
	respond(w, http.StatusOK, sender, err)
}

func (s *server) deleteSender(w http.ResponseWriter, r *http.Request) {
	owner, err := s.senderToChange(r)
	if err == nil {
		err = s.opts.Accounts.RemoveSender(r.Context(), owner, pathID(r), senderID(r))
		s.opts.Send.AccountChanged(owner, pathID(r))
	}
	respond(w, http.StatusNoContent, nil, err)
}

// senderToChange asks about both ids in the path.
func (s *server) senderToChange(r *http.Request) (owner int64, err error) {
	g, err := s.may(r.Context(), access.Write, access.Account, pathID(r))
	if err == nil {
		_, err = s.may(r.Context(), access.Write, access.Sender, senderID(r))
	}
	return g.Owner, err
}

func senderID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("sender"), 10, 64)
	return id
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
	SMTP connectionResult `json:"smtp"`
}

type connectionResult struct {
	OK    bool        `json:"ok"`
	Error phrase.Text `json:"error,omitempty"`
}

// testAccount tries to log in without saving anything.
func (s *server) testAccount(w http.ResponseWriter, r *http.Request) {
	var req accountTest
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	owner := userID(r.Context())
	if req.Password == nil { // otherwise the account does not matter
		g, err := s.may(r.Context(), access.Write, access.Account, req.AccountID)
		if err != nil {
			fail(w, err)
			return
		}
		owner = g.Owner
	}
	imapServer, smtpServer, err := s.opts.Accounts.Servers(r.Context(), owner, req.AccountID, req.Settings, req.Password)
	if err != nil {
		fail(w, err)
		return
	}

	imapErr, smtpErr := tryLogins(r.Context(), imapServer, smtpServer)
	writeJSON(w, http.StatusOK, accountTestResult{toResult(imapErr), toResult(smtpErr)})
}

// tryLogins logs in to both servers at once.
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
