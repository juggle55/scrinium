// Package davstore keeps each user's login to the calendar and contacts server,
// and a copy of what is there. It syncs the copy and changes objects on the
// server. What the objects mean is up to the packages for events and contacts,
// see Kind.
package davstore

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"unicode"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

var (
	// ErrNotConfigured means that Scrinium has no server to log in to.
	ErrNotConfigured = errors.New("no server is configured")
	// ErrNoLogin means that the user has not entered a login.
	ErrNoLogin = errors.New("no login for the server")
	// ErrPasswordNeeded means that the current key cannot read the password.
	ErrPasswordNeeded = errors.New("the password must be entered again")
	// ErrChanged means that the login was changed or removed meanwhile.
	ErrChanged = errors.New("the login has changed")
	// ErrNotFound means that the object does not exist, or belongs to someone
	// else.
	ErrNotFound = errors.New("object not found")
	// ErrNoCollection means the same for a calendar or an address book.
	ErrNoCollection = errors.New("collection not found")
)

// Kind is what a collection holds, and how to deal with it.
type Kind struct {
	// Name is the one in dav_collections.
	Name string
	// Content is the same for the DAV client.
	Content *dav.Content
	// Read understands the text of an object. index stores what lists need to
	// know about it, in Table and in tables that depend on it. It is nil if no
	// list shows the object. With an error, the object counts as unreadable.
	Read func(data string) (uid string, index Index, err error)
	// Table has a row with the object_id of each object that lists show.
	Table string
	// Others are tables like that for something else in the same collections, which have a Kind
	// of their own with Of.
	Others []string
	// Of is the kind that is synced, if this one is only another view of the same collections.
	Of *Kind
	// Fits says whether a collection can hold such objects. Nil means that all can.
	Fits func(Collection) bool
	// Indexed is a query that returns something if the row i of Table is in the
	// index for searching.
	Indexed string
	// Unread is a query for the objects that have to be read once more, besides those. It can be
	// empty.
	Unread string
	// Stamp differs between two versions of an object that Scrinium has written.
	Stamp func(data string) string
	// ContentType and Ending are those of an object on the server.
	ContentType, Ending string
	// BatchSize is how many objects to load at once.
	BatchSize int
	// Changed tells the browsers that the copy has changed, StatusChanged that
	// the state of the sync has.
	Changed, StatusChanged events.Type
	// NotLoaded is what the user reads if there is no better explanation.
	NotLoaded phrase.Text
}

// Index stores what lists need to know about an object.
type Index func(ctx context.Context, tx *sql.Tx, collectionID, objectID int64) error

// Account is a user's login. The password is never part of it.
type Account struct {
	// Configured is false if the administrator has not set up a server.
	Configured bool   `json:"configured"`
	Username   string `json:"username"` // empty without a login
	// NeedsPassword means that the stored password cannot be read.
	NeedsPassword bool `json:"needsPassword"`
}

// Store reads and writes logins, collections and objects. Every method is
// limited to one user.
type Store struct {
	db    *sql.DB
	q     *queries.Queries
	box   *secrets.Box
	url   *url.URL
	kinds []*Kind
	// writing lets one change of an object follow the other, see oneAtATime.
	writing [64]sync.Mutex
}

// NewStore returns a Store. url is nil without a server.
func NewStore(db *sql.DB, box *secrets.Box, url *url.URL, kinds ...*Kind) *Store {
	return &Store{db: db, q: queries.New(db), box: box, url: url, kinds: kinds}
}

// DB is for the packages that know what the objects mean.
func (s *Store) DB() *sql.DB { return s.db }

// sealContext binds a sealed password to its user and purpose.
func sealContext(userID int64) string { return fmt.Sprintf("dav:%d:password", userID) }

func (s *Store) login(ctx context.Context, userID int64) (username string, sealed []byte, err error) {
	login, err := s.q.Login(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoLogin
	}
	return login.Username, login.PasswordEnc, err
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

// Save logs in and stores the login together with the collections. Nothing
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
	found, err := s.find(ctx, dav.New(s.url, username, password))
	if err != nil {
		return err
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		// Another user on the server has other calendars, even at the same path.
		if err := q.DeleteOfOtherLogin(ctx, queries.DeleteOfOtherLoginParams{UserID: userID, Username: username}); err != nil {
			return err
		}
		if err := q.SaveLogin(ctx, queries.SaveLoginParams{UserID: userID, Username: username, PasswordEnc: sealed}); err != nil {
			return err
		}
		for kind, list := range found {
			if _, err := replaceCollections(ctx, tx, userID, kind, list); err != nil {
				return err
			}
		}
		return nil
	})
}

// find loads the collections of all kinds. One is enough: the server may have
// no others, and the sync says what is wrong with them.
func (s *Store) find(ctx context.Context, client *dav.Client) (map[*Kind][]dav.Collection, error) {
	found, any := map[*Kind][]dav.Collection{}, false
	var first error
	for _, kind := range s.kinds {
		homes, err := client.Homes(ctx, kind.Content)
		var list []dav.Collection
		if err == nil {
			list, err = client.Collections(ctx, kind.Content, homes)
		}
		var failed *dav.Error
		if errors.As(err, &failed) && failed.Kind == dav.Login {
			return nil, err
		}
		if err != nil {
			first = cmp.Or(first, err)
			continue
		}
		found[kind], any = list, any || len(homes) > 0
	}
	switch {
	case any:
		return found, nil
	case first != nil:
		return nil, first
	}
	return nil, &dav.Error{Kind: dav.NotDAV, Err: errors.New("no home set"), Message: phrase.NothingForUser.Say()}
}

func validate(username, password string) error {
	control := func(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }
	switch {
	case username == "" || password == "":
		return invalid.New(phrase.EnterCalendarLogin.Say())
	case len(username) > 255 || len(password) > 1024:
		return invalid.New(phrase.CalendarLoginTooLong.Say())
	case control(username) || control(password):
		return invalid.New(phrase.CalendarLoginCharacters.Say())
	case strings.Contains(username, ":"):
		// HTTP separates user name and password with it.
		return invalid.New(phrase.CalendarLoginColon.Say())
	}
	return nil
}

// Delete forgets the login and everything loaded with it. The server is not
// asked and keeps everything. Calendars from other addresses stay.
func (s *Store) Delete(ctx context.Context, userID int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		return errors.Join(q.DeleteFromServer(ctx, userID), q.ForgetLogin(ctx, userID), q.DeleteUnused(ctx, userID))
	})
}

// users returns everyone with a login.
func (s *Store) users(ctx context.Context) ([]int64, error) { return s.q.UsersWithLogin(ctx) }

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
		same, err := s.q.WithTx(tx).LoginIsStill(ctx, queries.LoginIsStillParams{UserID: userID, PasswordEnc: sealed})
		if err != nil {
			return err
		}
		if !same {
			return ErrChanged
		}
		return change(tx)
	})
}
