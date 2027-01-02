// Package auth manages users, passwords and login sessions.
package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"log/slog"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/auth/queries"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/pace"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

const (
	// SessionLifetime is how long a session lasts without being used.
	SessionLifetime = 30 * 24 * time.Hour
	refreshInterval = time.Hour

	minPasswordChars = 12
	maxPasswordBytes = 1024
	maxUserAgent     = 256

	// Each password check needs 64 MiB, so only a few run at the same time.
	maxParallelHashes = 2
)

var (
	ErrInvalidLogin = errors.New("wrong user name or password")
	ErrNoSession    = errors.New("no valid session")
	ErrUserExists   = errors.New("user already exists")
	ErrUserNotFound = errors.New("user not found")
	// ErrLocked means that a user who has proven who they are must not log in.
	ErrLocked = errors.New("the user is locked")
)

// RateLimitedError is returned by Login after too many failed attempts.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "too many failed login attempts" }

// User is a person who can log in.
type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Admin means that they manage the users.
	Admin bool `json:"admin"`
}

// Service implements login and sessions on top of the database.
type Service struct {
	db      *sql.DB
	q       *queries.Queries
	box     *secrets.Box // nil without a secret key
	limiter *limiter
	// challenges are what passkeys were asked to sign.
	challenges challenges
	halfway    *tickets[halfway]
	newFactors *tickets[newFactor]
	hashing    chan struct{}
	setupCode  atomic.Pointer[string] // nil if there is a user, see setup.go
	now        func() time.Time
}

// New needs the secret key for the second factor. Without one, box is nil and nobody can turn it on.
func New(db *sql.DB, box *secrets.Box) *Service {
	return &Service{
		db:         db,
		q:          queries.New(db),
		box:        box,
		limiter:    newLimiter(),
		challenges: newChallenges(),
		halfway:    newTickets[halfway](halfwayTime),
		newFactors: newTickets[newFactor](setupTime),
		hashing:    make(chan struct{}, maxParallelHashes),
		now:        time.Now,
	}
}

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)

// ValidateName checks a new user name. Names are ASCII because SQLite's
// NOCASE, which makes them case-insensitive, only knows ASCII.
func ValidateName(name string) error {
	if !validName.MatchString(name) {
		return invalid.New(phrase.BadUserName.Say())
	}
	return nil
}

// ValidatePassword checks a new password.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordChars {
		return invalid.New(phrase.PasswordTooShort.Say(strconv.Itoa(minPasswordChars)))
	}
	if len(password) > maxPasswordBytes {
		return invalid.New(phrase.PasswordTooLong.Say(strconv.Itoa(maxPasswordBytes)))
	}
	return nil
}

// HasUsers reports whether anyone can log in at all.
func (s *Service) HasUsers(ctx context.Context) (bool, error) {
	return s.q.HasUsers(ctx)
}

// unknownUserHash is checked when the user does not exist or has no password yet, so
// that the answer takes as long as for a wrong password. No password matches it in
// practice.
var unknownUserHash = formatHash(make([]byte, saltLen), make([]byte, keyLen))

// inTurn does something with a password when it is its turn, see maxParallelHashes.
func (s *Service) inTurn(ctx context.Context, work func()) error {
	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-s.hashing }()
	work()
	return nil
}

// checkPassword returns the user with a name and password, and the hash that was
// compared. It counts as a failure until the limiter hears of a success.
func (s *Service) checkPassword(ctx context.Context, name, password string, ip netip.Addr) (user User, hash string, err error) {
	// Such input can never match, and must not fill the limiter or the CPU.
	if ValidateName(name) != nil || len(password) > maxPasswordBytes {
		name, password = "", ""
	}
	if wait := s.limiter.begin(name, ip); wait > 0 {
		return User{}, "", &RateLimitedError{RetryAfter: wait}
	}

	hash = unknownUserHash
	found, err := s.q.UserByName(ctx, name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, "", err
	}
	if found.PasswordHash != "" {
		user, hash = User{ID: found.ID, Name: found.Name, Admin: found.Admin}, found.PasswordHash
	}

	var ok bool
	if waiting := s.inTurn(ctx, func() { ok, err = verifyPassword(hash, password) }); waiting != nil {
		return User{}, "", waiting
	}
	if err != nil {
		return User{}, "", err
	}
	if !ok || user.ID == 0 {
		return User{}, "", ErrInvalidLogin
	}
	return user, hash, nil
}

// Login checks a password and creates a session. With a second factor, it returns a ticket instead, see LoginCode.
// ErrLocked is only for those who have proven who they are.
func (s *Service) Login(ctx context.Context, name, password string, c Client) (out Session, err error) {
	user, hash, err := s.checkPassword(ctx, name, password, c.IP)
	if err != nil {
		return Session{}, err
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		// The password may have changed since the check.
		same, err := q.PasswordIsStill(ctx, queries.PasswordIsStillParams{ID: user.ID, PasswordHash: hash})
		if err != nil {
			return err
		}
		if !same {
			return ErrInvalidLogin
		}
		out, err = s.startOrAsk(ctx, q, user, proof{method: ByPassword}, hash, c)
		return err
	})
	if err == nil || errors.Is(err, ErrLocked) { // the password was right
		s.limiter.succeeded(name, c.IP)
	}
	if err != nil {
		return Session{}, err
	}
	return out, nil
}

// Authenticate returns the user a session token belongs to, or ErrNoSession.
// refreshed is true when the expiry was extended; the cookie must then be
// sent again.
func (s *Service) Authenticate(ctx context.Context, token string) (user User, refreshed bool, err error) {
	now := s.now().UTC()
	hash := hashToken(token)
	found, err := s.q.SessionUser(ctx, queries.SessionUserParams{TokenHash: hash, Now: db.At(now)})
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, ErrNoSession
	}
	if err != nil {
		return User{}, false, err
	}
	user = User{ID: found.ID, Name: found.Name, Admin: found.Admin}
	if found.LastSeenAt > db.At(now.Add(-refreshInterval)) {
		return user, false, nil
	}
	err = s.q.ExtendSession(ctx, queries.ExtendSessionParams{
		LastSeenAt: db.At(now), ExpiresAt: db.At(now.Add(SessionLifetime)), TokenHash: hash,
	})
	if err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

// SessionID returns the id of a session, for what belongs to it.
func (s *Service) SessionID(ctx context.Context, token string) (id int64, err error) {
	id, err = s.q.SessionID(ctx, hashToken(token))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoSession
	}
	return id, err
}

// Logout ends the session. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.q.Logout(ctx, hashToken(token))
}

// ContactOrder is the name that counts when contacts are sorted.
type ContactOrder string

const (
	ByLastName  ContactOrder = "last"
	ByFirstName ContactOrder = "first"
)

// NotifyDetail is how much a notification says. Others may see the screen.
type NotifyDetail string

const (
	NotifySubject NotifyDetail = "subject" // sender and subject
	NotifySender  NotifyDetail = "sender"  // only the sender
	NotifyNothing NotifyDetail = "none"    // only that there is something new
)

// ColorMode says whether the interface is light or dark.
type ColorMode string

const (
	ModeSystem ColorMode = "system" // as the device
	ModeLight  ColorMode = "light"
	ModeDark   ColorMode = "dark"
)

// themeID is how the files in web/src/themes are named.
var themeID = regexp.MustCompile(`^[a-z0-9-]{0,40}$`)

// Preferences are what users can choose for themselves.
type Preferences struct {
	MarkSeenOnOpen bool `json:"markSeenOnOpen"`
	// Language is the code of one, or empty for that of the browser.
	Language     string       `json:"language"`
	ContactOrder ContactOrder `json:"contactOrder"`
	NotifyDetail NotifyDetail `json:"notifyDetail"`
	// Formatting is on in new messages.
	Formatting bool `json:"formatting"`
	// Conversations are one entry in the lists of messages.
	Conversations bool `json:"conversations"`
	// Reminders of events are shown as notifications.
	Reminders bool `json:"reminders"`
	// UnreadBadge shows the number of unread messages on the app's icon.
	UnreadBadge bool `json:"unreadBadge"`
	// UndoSeconds is how long a message can be taken back after sending: 0, 5, 10,
	// 20 or 30.
	UndoSeconds int `json:"undoSeconds"`
	// Theme is the id of one, or empty for the default. The browser knows which there
	// are, and takes the default for others.
	Theme     string    `json:"theme"`
	ColorMode ColorMode `json:"colorMode"`
	// TasksInCalendar shows tasks in the calendar on the day they are due.
	TasksInCalendar bool `json:"tasksInCalendar"`
	// SyncFoldersMinutes is how often Scrinium looks into the folders of the mail, but the inbox, and
	// SyncDAVMinutes the same for calendars, contacts and tasks. Both are one of pace.Choices, and
	// each account can have its own.
	SyncFoldersMinutes int `json:"syncFoldersMinutes"`
	SyncDAVMinutes     int `json:"syncDavMinutes"`
	// SyncFeedsMinutes is for calendars from an address: 60, 360 or 1440, or 0 for as often as their
	// file says.
	SyncFeedsMinutes int `json:"syncFeedsMinutes"`
}

// Preferences returns what a user has chosen.
func (s *Service) Preferences(ctx context.Context, userID int64) (Preferences, error) {
	p, err := s.q.Preferences(ctx, userID)
	return Preferences{
		MarkSeenOnOpen: p.MarkSeenOnOpen, Language: p.Language, ContactOrder: ContactOrder(p.ContactOrder),
		NotifyDetail: NotifyDetail(p.NotifyDetail), Formatting: p.Formatting, Conversations: p.Conversations,
		Reminders: p.Reminders, UnreadBadge: p.UnreadBadge, UndoSeconds: p.UndoSeconds,
		Theme: p.Theme, ColorMode: ColorMode(p.ColorMode), TasksInCalendar: p.TasksInCalendar,
		SyncFoldersMinutes: p.SyncFoldersMinutes, SyncDAVMinutes: p.SyncDavMinutes, SyncFeedsMinutes: p.SyncFeedsMinutes,
	}, err
}

// SetPreferences replaces what a user has chosen.
func (s *Service) SetPreferences(ctx context.Context, userID int64, p Preferences) error {
	if p.Language != "" && !locale.Known(p.Language) {
		return invalid.New(phrase.BadRequest.Say())
	}
	switch p.NotifyDetail {
	case NotifySubject, NotifySender, NotifyNothing:
	default:
		return invalid.New(phrase.BadRequest.Say())
	}
	if p.ContactOrder != ByLastName && p.ContactOrder != ByFirstName {
		return invalid.New(phrase.BadRequest.Say())
	}
	if !slices.Contains([]int{0, 5, 10, 20, 30}, p.UndoSeconds) {
		return invalid.New(phrase.BadRequest.Say())
	}
	if !themeID.MatchString(p.Theme) || !slices.Contains([]ColorMode{ModeSystem, ModeLight, ModeDark}, p.ColorMode) {
		return invalid.New(phrase.BadRequest.Say())
	}
	if !pace.Known(p.SyncFoldersMinutes) || !pace.Known(p.SyncDAVMinutes) || !slices.Contains([]int{0, 60, 360, 1440}, p.SyncFeedsMinutes) {
		return invalid.New(phrase.BadRequest.Say())
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if p.Reminders {
			if err := q.BeginReminders(ctx, queries.BeginRemindersParams{Now: db.At(s.now()).Some(), UserID: userID}); err != nil {
				return err
			}
		}
		return q.SetPreferences(ctx, queries.SetPreferencesParams{
			MarkSeenOnOpen: p.MarkSeenOnOpen, Language: p.Language, ContactOrder: string(p.ContactOrder),
			NotifyDetail: string(p.NotifyDetail), Formatting: p.Formatting, Conversations: p.Conversations,
			Reminders: p.Reminders, UnreadBadge: p.UnreadBadge, UndoSeconds: p.UndoSeconds,
			Theme: p.Theme, ColorMode: string(p.ColorMode), TasksInCalendar: p.TasksInCalendar,
			SyncFoldersMinutes: p.SyncFoldersMinutes, SyncDavMinutes: p.SyncDAVMinutes, SyncFeedsMinutes: p.SyncFeedsMinutes,
			UserID: userID,
		})
	})
}

// Cleanup deletes expired sessions and forgotten login failures.
func (s *Service) Cleanup(ctx context.Context) error {
	s.limiter.prune()
	if err := s.q.DeleteOldBrowsers(ctx, db.At(s.now().Add(-BrowserLifetime))); err != nil {
		return err
	}
	return s.q.DeleteExpiredSessions(ctx, db.At(s.now()))
}

// RunCleanup calls Cleanup now and then once per hour until ctx ends.
func (s *Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := s.Cleanup(ctx); err != nil && ctx.Err() == nil {
			slog.Error("session cleanup failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func truncate(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(s, "")
}

// expectRow returns missing if a statement changed nothing.
func expectRow(missing error, changed int64, err error) error {
	if err == nil && changed == 0 {
		return missing
	}
	return err
}
