// Package davstore keeps a copy of the calendars and contacts of each account that
// has some, see package accounts. It syncs the copy and changes objects on the
// server. What the objects mean is up to the packages for events and contacts,
// see Kind.
package davstore

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"sync"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

var (
	// ErrNoLogin means that an account does not exist, or has no calendars and contacts.
	ErrNoLogin = errors.New("no login for the server")
	// ErrPasswordNeeded means that the current key cannot read the password.
	ErrPasswordNeeded = errors.New("the password must be entered again")
	// ErrOtherAccount means that something would have to go from one account to another.
	ErrOtherAccount = errors.New("the objects are in different accounts")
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

// Store reads and writes collections and objects. Every method is limited to one user, or
// to one account.
type Store struct {
	db       *sql.DB
	q        *queries.Queries
	accounts *accounts.Store
	kinds    []*Kind
	// writing lets one change of an object follow the other, see oneAtATime.
	writing [64]sync.Mutex
}

// NewStore returns a Store. accounts has the logins, and can be nil for only reading the copy.
func NewStore(db *sql.DB, accounts *accounts.Store, kinds ...*Kind) *Store {
	return &Store{db: db, q: queries.New(db), accounts: accounts, kinds: kinds}
}

// DB is for the packages that know what the objects mean.
func (s *Store) DB() *sql.DB { return s.db }

// Found are the collections on a server.
type Found map[*Kind][]dav.Collection

// Find logs in and loads the collections of all kinds, without storing anything. One kind is enough: the
// server may have no others, and the sync says what is wrong with them. If there is something that the user can
// do about it, though, that is the error: see dav.Error.Origin.
func (s *Store) Find(ctx context.Context, server accounts.DAVServer) (Found, error) {
	found, any := Found{}, false
	var first error
	for _, kind := range s.kinds {
		client := server.Client(kind.Content)
		homes, err := client.Homes(ctx, kind.Content)
		var list []dav.Collection
		if err == nil {
			list, err = client.Collections(ctx, kind.Content, homes)
		}
		var failed *dav.Error
		if errors.As(err, &failed) && (failed.Kind == dav.Login || failed.Origin != "") {
			return nil, err
		}
		if err != nil && kind.Content == dav.AddressBooks && server.Contacts != server.Address {
			return nil, err // the user has entered an address just for them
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

// SaveFound stores what Find has found for an account that has this server now, so that nobody has
// to wait for the first sync to see it.
func (s *Store) SaveFound(ctx context.Context, accountID int64, found Found) error {
	l, err := s.login(ctx, accountID)
	if err != nil {
		return err
	}
	return s.write(ctx, l, func(tx *sql.Tx) error {
		for kind, list := range found {
			if _, err := replaceCollections(ctx, tx, l, kind, list); err != nil {
				return err
			}
		}
		return nil
	})
}

// login is how to reach the server of an account, as it was when something has begun.
type login struct {
	accountID, userID int64
	enabled, builtin  bool
	server            accounts.DAVServer
}

func (s *Store) login(ctx context.Context, accountID int64) (login, error) {
	a, err := s.accounts.ForDAV(ctx, accountID)
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		err = ErrNoLogin
	case errors.Is(err, accounts.ErrPasswordNeeded), errors.Is(err, secrets.ErrNoKey):
		err = ErrPasswordNeeded
	}
	return login{accountID, a.UserID, a.Enabled, a.Builtin, a.Server}, err
}

// write stores what was loaded with a login, unless the user has changed or
// removed that meanwhile.
func (s *Store) write(ctx context.Context, l login, change func(tx *sql.Tx) error) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		m := l.server.Mark()
		same, err := s.q.WithTx(tx).LoginIsStill(ctx, queries.LoginIsStillParams{AccountID: l.accountID, Username: m.Username, SecretEnc: m.Sealed, Address: m.Address, ContactsAddress: m.ContactsAddress})
		if err != nil {
			return err
		}
		if !same {
			return ErrChanged
		}
		return change(tx)
	})
}
