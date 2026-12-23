// Package calendar keeps each user's login to the calendar server and a copy
// of their calendars.
package calendar

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/secrets"
)

var (
	// ErrNotConfigured means that Scrinium has no calendar server.
	ErrNotConfigured = errors.New("no calendar server is configured")
	// ErrNoLogin means that the user has not entered a login.
	ErrNoLogin = errors.New("no login for the calendar server")
	// ErrPasswordNeeded means that the current key cannot read the password.
	ErrPasswordNeeded = errors.New("the password must be entered again")
	// ErrChanged means that the login was changed or removed meanwhile.
	ErrChanged = errors.New("the login has changed")
)

// InvalidError reports input the user has to correct.
type InvalidError struct{ Reason string }

func (e *InvalidError) Error() string { return e.Reason }

// Account is a user's login. The password is never part of it.
type Account struct {
	// Configured is false if the administrator has not set up a server.
	Configured bool   `json:"configured"`
	Username   string `json:"username"` // empty without a login
	// NeedsPassword means that the stored password cannot be read.
	NeedsPassword bool `json:"needsPassword"`
}

// Calendar is a calendar on the server.
type Calendar struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"` // #rrggbb or #rrggbbaa, empty if the server has none
	ReadOnly bool   `json:"readOnly"`
}

// Store reads and writes logins and calendars. Every method is limited to one
// user.
type Store struct {
	db  *sql.DB
	box *secrets.Box
	url *url.URL
}

// NewStore returns a Store. url is nil without a calendar server.
func NewStore(db *sql.DB, box *secrets.Box, url *url.URL) *Store {
	return &Store{db: db, box: box, url: url}
}

// sealContext binds a sealed password to its user and purpose.
func sealContext(userID int64) string { return fmt.Sprintf("dav:%d:password", userID) }

func (s *Store) login(ctx context.Context, userID int64) (username string, sealed []byte, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT username, password_enc FROM dav_accounts WHERE user_id = ?`, userID).Scan(&username, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoLogin
	}
	return username, sealed, err
}

// Account returns the user's login.
func (s *Store) Account(ctx context.Context, userID int64) (Account, error) {
	a := Account{Configured: s.url != nil}
	username, sealed, err := s.login(ctx, userID)
	if errors.Is(err, ErrNoLogin) {
		return a, nil
	}
	a.Username, a.NeedsPassword = username, !s.box.Matches(sealed)
	return a, err
}

// Save logs in and stores the login together with the calendars. Nothing
// changes if the login fails.
func (s *Store) Save(ctx context.Context, userID int64, username, password string) error {
	if s.url == nil {
		return ErrNotConfigured
	}
	username = strings.TrimSpace(username)
	if err := validate(username, password); err != nil {
		return err
	}
	sealed, err := s.box.Seal([]byte(password), sealContext(userID))
	if err != nil {
		return err
	}
	list, err := dav.New(s.url, username, password).Calendars(ctx)
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		// Another user on the server has other calendars, even at the same path.
		if _, err := tx.ExecContext(ctx, `DELETE FROM dav_accounts WHERE user_id = ? AND username <> ?`, userID, username); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (?, ?, ?)
			ON CONFLICT (user_id) DO UPDATE SET password_enc = excluded.password_enc`, userID, username, sealed); err != nil {
			return err
		}
		return replaceCalendars(ctx, tx, userID, list)
	})
}

func validate(username, password string) error {
	control := func(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }
	switch {
	case username == "" || password == "":
		return &InvalidError{"Enter the user name and password."}
	case len(username) > 255 || len(password) > 1024:
		return &InvalidError{"The user name or password is too long."}
	case control(username) || control(password):
		return &InvalidError{"The user name or password contains characters that are not allowed."}
	case strings.Contains(username, ":"):
		// HTTP separates user name and password with it.
		return &InvalidError{"The user name must not contain a colon."}
	}
	return nil
}

// Delete forgets the login and everything loaded with it. The server is not
// asked and keeps its calendars.
func (s *Store) Delete(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM dav_accounts WHERE user_id = ?`, userID)
	return err
}

// Calendars returns the calendars as they were loaded last.
func (s *Store) Calendars(ctx context.Context, userID int64) ([]Calendar, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, color, read_only FROM dav_collections
		WHERE user_id = ? AND kind = 'calendar' ORDER BY name COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Calendar{}
	for rows.Next() {
		var c Calendar
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.ReadOnly); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Refresh loads the list of calendars from the server.
func (s *Store) Refresh(ctx context.Context, userID int64) error {
	if s.url == nil {
		return ErrNotConfigured
	}
	username, sealed, err := s.login(ctx, userID)
	if err != nil {
		return err
	}
	password, err := s.box.Open(sealed, sealContext(userID))
	if errors.Is(err, secrets.ErrOtherKey) || errors.Is(err, secrets.ErrMalformed) {
		return ErrPasswordNeeded
	}
	if err != nil {
		return err
	}
	list, err := dav.New(s.url, username, string(password)).Calendars(ctx)
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		// The user may have changed the login while the server answered.
		var same bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM dav_accounts WHERE user_id = ? AND password_enc = ?)`,
			userID, sealed).Scan(&same); err != nil {
			return err
		}
		if !same {
			return ErrChanged
		}
		return replaceCalendars(ctx, tx, userID, list)
	})
}

func (s *Store) write(ctx context.Context, change func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// replaceCalendars makes the stored calendars equal to list. Those that stay
// keep their id.
func replaceCalendars(ctx context.Context, tx *sql.Tx, userID int64, list []dav.Collection) error {
	stored, err := tx.QueryContext(ctx, `SELECT path FROM dav_collections WHERE user_id = ? AND kind = 'calendar'`, userID)
	if err != nil {
		return err
	}
	defer stored.Close()
	gone := map[string]bool{}
	for stored.Next() {
		var path string
		if err := stored.Scan(&path); err != nil {
			return err
		}
		gone[path] = true
	}
	if err := stored.Err(); err != nil {
		return err
	}
	for _, c := range list {
		delete(gone, c.Path)
		if _, err := tx.ExecContext(ctx, `INSERT INTO dav_collections (user_id, kind, path, name, color, read_only) VALUES (?, 'calendar', ?, ?, ?, ?)
			ON CONFLICT (user_id, path) DO UPDATE SET name = excluded.name, color = excluded.color, read_only = excluded.read_only`,
			userID, c.Path, c.Name, c.Color, c.ReadOnly); err != nil {
			return err
		}
	}
	for path := range gone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM dav_collections WHERE user_id = ? AND path = ?`, userID, path); err != nil {
			return err
		}
	}
	return nil
}
