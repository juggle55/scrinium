package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/secrets"
)

const connectionTestTimeout = 15 * time.Second

var errBadRequest = errors.New("invalid request")

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Accounts.List(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) createAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		accounts.Settings
		Password string `json:"password"`
	}
	req.Enabled, req.SaveSent = true, true // unless the request says otherwise
	if err := readJSON(w, r, &req); err != nil {
		accountError(w, err)
		return
	}
	a, err := s.opts.Accounts.Create(r.Context(), currentUser(r.Context()).ID, req.Settings, req.Password)
	if err != nil {
		accountError(w, err)
		return
	}
	s.opts.Sync.Refresh(a.ID)
	writeJSON(w, http.StatusCreated, a)
}

// updateAccount changes the fields present in the request and keeps the rest.
func (s *server) updateAccount(w http.ResponseWriter, r *http.Request) {
	id, err := accountID(r)
	if err != nil {
		accountError(w, err)
		return
	}
	var body json.RawMessage
	var req struct {
		Password *string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		accountError(w, err)
		return
	}
	if err := json.Unmarshal(body, &req); err != nil {
		accountError(w, errBadRequest)
		return
	}
	edit := func(current *accounts.Settings) error {
		if err := json.Unmarshal(body, current); err != nil {
			return errBadRequest
		}
		return nil
	}
	var a accounts.Account
	err = s.changeAccount(r, id, func(userID int64) (err error) {
		a, err = s.opts.Accounts.Update(r.Context(), userID, id, edit, req.Password)
		return err
	})
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	id, err := accountID(r)
	if err == nil {
		err = s.changeAccount(r, id, func(userID int64) error {
			return s.opts.Accounts.Delete(r.Context(), userID, id)
		})
	}
	if err != nil {
		accountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeAccount runs change while the account's sync is stopped. Accounts of
// other users are refused before touching their sync.
func (s *server) changeAccount(r *http.Request, id int64, change func(userID int64) error) error {
	userID := currentUser(r.Context()).ID
	if _, err := s.opts.Accounts.Get(r.Context(), userID, id); err != nil {
		return err
	}
	return s.opts.Sync.Change(id, func() error { return change(userID) })
}

type connectionResult struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// testAccount tries to log in without saving anything. Without a password it
// uses the stored one of accountId.
func (s *server) testAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		accounts.Settings
		Password  *string `json:"password"`
		AccountID int64   `json:"accountId"`
	}
	if err := readJSON(w, r, &req); err != nil {
		accountError(w, err)
		return
	}
	imapServer, smtpServer, err := s.opts.Accounts.Servers(r.Context(), currentUser(r.Context()).ID, req.AccountID, req.Settings, req.Password)
	if err != nil {
		accountError(w, err)
		return
	}

	imapErr, smtpErr := tryLogins(r.Context(), imapServer, smtpServer)
	writeJSON(w, http.StatusOK, struct {
		IMAP connectionResult `json:"imap"`
		SMTP connectionResult `json:"smtp"`
	}{toResult(imapErr), toResult(smtpErr)})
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
	if err != nil {
		return connectionResult{Error: err.Error()}
	}
	return connectionResult{OK: true}
}

func accountID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, accounts.ErrNotFound
	}
	return id, nil
}

// readJSON decodes a request body of limited size that holds one JSON value.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	return readLargeJSON(w, r, v, 16<<10)
}

func readLargeJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if d.Decode(v) != nil {
		return errBadRequest
	}
	if _, err := d.Token(); err != io.EOF {
		return errBadRequest
	}
	return nil
}

func accountError(w http.ResponseWriter, err error) {
	var invalid *accounts.InvalidError
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		writeError(w, http.StatusNotFound, "This account does not exist.")
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, invalid.Reason)
	case errors.Is(err, accounts.ErrPasswordNeeded):
		writeError(w, http.StatusBadRequest, "Enter the password again. It is needed when the server, encryption or user name changes, or when the stored one cannot be read.")
	case errors.Is(err, accounts.ErrUnsent):
		writeError(w, http.StatusConflict, "This account still has messages in the outbox. Send or discard them first.")
	case errors.Is(err, secrets.ErrNoKey):
		writeError(w, http.StatusConflict, "Scrinium has no secret key, so it cannot store or read passwords. Set SCRINIUM_SECRET_KEY_FILE, see the README.")
	case errors.Is(err, errBadRequest):
		writeError(w, http.StatusBadRequest, "invalid request")
	case accounts.Explain(err) != "":
		writeError(w, http.StatusConflict, accounts.Explain(err))
	default:
		internalError(w, err)
	}
}
