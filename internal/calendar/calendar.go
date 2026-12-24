// Package calendar keeps each user's login to the calendar server and a copy
// of their calendars and events.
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
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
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
	// Hidden calendars are left out by the browser, not by the API.
	Hidden bool `json:"hidden"`
	// Unreadable counts events that Scrinium cannot read and does not show.
	Unreadable int `json:"unreadable"`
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
	client := dav.New(s.url, username, password)
	homes, err := client.Homes(ctx)
	if err != nil {
		return err
	}
	list, err := client.Calendars(ctx, homes)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		// Another user on the server has other calendars, even at the same path.
		if _, err := tx.ExecContext(ctx, `DELETE FROM dav_accounts WHERE user_id = ? AND username <> ?`, userID, username); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (?, ?, ?)
			ON CONFLICT (user_id) DO UPDATE SET password_enc = excluded.password_enc`, userID, username, sealed); err != nil {
			return err
		}
		_, err := replaceCalendars(ctx, tx, userID, list)
		return err
	})
}

func validate(username, password string) error {
	control := func(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }
	switch {
	case username == "" || password == "":
		return invalid.New("Enter the user name and password.")
	case len(username) > 255 || len(password) > 1024:
		return invalid.New("The user name or password is too long.")
	case control(username) || control(password):
		return invalid.New("The user name or password contains characters that are not allowed.")
	case strings.Contains(username, ":"):
		// HTTP separates user name and password with it.
		return invalid.New("The user name must not contain a colon.")
	}
	return nil
}

// Delete forgets the login and everything loaded with it. The server is not
// asked and keeps its calendars.
func (s *Store) Delete(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM dav_accounts WHERE user_id = ?`, userID)
	return err
}

// users returns everyone with a login.
func (s *Store) users(ctx context.Context) (ids []int64, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM dav_accounts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Calendars returns the calendars as they were loaded last.
func (s *Store) Calendars(ctx context.Context, userID int64) ([]Calendar, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, color, read_only, hidden,
		(SELECT COUNT(*) FROM dav_objects o WHERE o.collection_id = dav_collections.id AND o.unreadable) FROM dav_collections
		WHERE user_id = ? AND kind = 'calendar' ORDER BY name COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Calendar{}
	for rows.Next() {
		var c Calendar
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.ReadOnly, &c.Hidden, &c.Unreadable); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetHidden stores whether the user wants to see a calendar.
func (s *Store) SetHidden(ctx context.Context, userID, id int64, hidden bool) error {
	found, err := db.Changed(s.db.ExecContext(ctx,
		`UPDATE dav_collections SET hidden = ? WHERE id = ? AND user_id = ? AND kind = 'calendar'`, hidden, id, userID))
	if err == nil && !found {
		return ErrNoCalendar
	}
	return err
}

// client returns a client with the user's login. sealed identifies the login,
// see write.
func (s *Store) client(ctx context.Context, userID int64) (c *dav.Client, sealed []byte, err error) {
	if s.url == nil {
		return nil, nil, ErrNotConfigured
	}
	username, sealed, err := s.login(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	password, err := s.box.Open(sealed, sealContext(userID))
	if errors.Is(err, secrets.ErrOtherKey) || errors.Is(err, secrets.ErrMalformed) || errors.Is(err, secrets.ErrNoKey) {
		return nil, nil, ErrPasswordNeeded
	}
	if err != nil {
		return nil, nil, err
	}
	return dav.New(s.url, username, string(password)), sealed, nil
}

// write stores what was loaded with a login, unless the user has changed or
// removed that meanwhile.
func (s *Store) write(ctx context.Context, userID int64, sealed []byte, change func(tx *sql.Tx) error) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var same bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM dav_accounts WHERE user_id = ? AND password_enc = ?)`,
			userID, sealed).Scan(&same); err != nil {
			return err
		}
		if !same {
			return ErrChanged
		}
		return change(tx)
	})
}

// replaceCalendars makes the stored calendars equal to list. Those that stay
// keep their id and their events.
func replaceCalendars(ctx context.Context, tx *sql.Tx, userID int64, list []dav.Collection) (changed bool, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT path, name, color, read_only FROM dav_collections WHERE user_id = ? AND kind = 'calendar'`, userID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	stored := map[string]dav.Collection{}
	for rows.Next() {
		var c dav.Collection
		if err := rows.Scan(&c.Path, &c.Name, &c.Color, &c.ReadOnly); err != nil {
			return false, err
		}
		stored[c.Path] = c
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, c := range list {
		c.SyncToken = "" // belongs to the events, see Syncer
		old, exists := stored[c.Path]
		delete(stored, c.Path)
		if exists && old == c {
			continue
		}
		changed = true
		if _, err := tx.ExecContext(ctx, `INSERT INTO dav_collections (user_id, kind, path, name, color, read_only) VALUES (?, 'calendar', ?, ?, ?, ?)
			ON CONFLICT (user_id, path) DO UPDATE SET name = excluded.name, color = excluded.color, read_only = excluded.read_only`,
			userID, c.Path, c.Name, c.Color, c.ReadOnly); err != nil {
			return false, err
		}
	}
	for path := range stored {
		changed = true
		if _, err := tx.ExecContext(ctx, `DELETE FROM dav_collections WHERE user_id = ? AND path = ?`, userID, path); err != nil {
			return false, err
		}
	}
	return changed, nil
}
