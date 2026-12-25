// Package access decides who may see or change what. It is asked about every id
// that comes from the browser, before anything else is done with it. The answer
// names the owner, and what follows works on their behalf: with their accounts,
// and with queries for what is theirs.
//
// For now, users may do everything with what is their own, and nothing with
// anything else. Read-only connections and shares only have to change this
// package.
package access

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/juggle55/scrinium/internal/access/queries"
)

var (
	// ErrNothing means that something does not exist, or that the user must not
	// know that it does.
	ErrNothing = errors.New("it does not exist, or belongs to someone else")
	// ErrReadOnly means that the user may see something, but not change it.
	ErrReadOnly = errors.New("it can only be read")
)

// Level is what a user may do. Each one includes those before it.
type Level int

const (
	Nothing Level = iota
	Read
	Write
)

// Grant is what a user may do with something. It is empty for nothing.
type Grant struct {
	Owner int64 // a user
	Level Level
}

// Kind is what an id belongs to: they are only unique among the same kind.
type Kind struct {
	name string
	// owners is a pointer so that kinds can be compared.
	owners *finder
}

func (k Kind) String() string { return k.name }

// finder returns the owners of those ids in a JSON array that exist.
type finder func(ctx context.Context, q *queries.Queries, ids string) (map[int64]int64, error)

func newKind[R ~struct{ ID, UserID int64 }](name string, find func(*queries.Queries, context.Context, string) ([]R, error)) Kind {
	var owners finder = func(ctx context.Context, q *queries.Queries, ids string) (map[int64]int64, error) {
		rows, err := find(q, ctx, ids)
		owners := map[int64]int64{}
		for _, r := range rows {
			row := struct{ ID, UserID int64 }(r)
			owners[row.ID] = row.UserID
		}
		return owners, err
	}
	return Kind{name, &owners}
}

var (
	// Account is a mail account with its settings.
	Account = newKind("account", (*queries.Queries).AccountOwners)
	// Mailbox is a folder of an account, and what is in it.
	Mailbox = newKind("mailbox", (*queries.Queries).MailboxOwners)
	Message = newKind("message", (*queries.Queries).MessageOwners)
	// Sender is an address of an account. Sending from it needs Write.
	Sender = newKind("sender", (*queries.Queries).SenderOwners)

	Draft = newKind("draft", (*queries.Queries).DraftOwners)
	// Upload is a file that is attached to a draft.
	Upload = newKind("upload", (*queries.Queries).UploadOwners)
	// Outgoing is a message in the outbox.
	Outgoing = newKind("outgoing message", (*queries.Queries).OutgoingOwners)

	// Calendar is a calendar with its name and colour, and what is in it.
	Calendar = newKind("calendar", (*queries.Queries).CalendarOwners)
	Event    = newKind("event", (*queries.Queries).EventOwners)

	// Collection is a calendar or an address book, if it does not matter which.
	Collection = newKind("collection", (*queries.Queries).CollectionOwners)

	AddressBook = newKind("address book", (*queries.Queries).AddressBookOwners)
	Contact     = newKind("contact", (*queries.Queries).ContactOwners)

	// Device is a browser that gets notifications.
	Device = newKind("device", (*queries.Queries).DeviceOwners)
	// Session is a login.
	Session = newKind("session", (*queries.Queries).SessionOwners)
	// Passkey is a key that its user can log in with.
	Passkey = newKind("passkey", (*queries.Queries).PasskeyOwners)
)

// Checker answers the questions.
type Checker struct {
	q       *queries.Queries
	imports func(id string) (owner int64, ok bool)
}

// New returns a Checker. Imports are only in memory, so imports has to find the
// owner of one.
func New(db *sql.DB, imports func(id string) (owner int64, ok bool)) *Checker {
	return &Checker{q: queries.New(db), imports: imports}
}

// decide is the rule for everything.
func decide(userID, owner int64) Grant {
	if userID == 0 || owner != userID {
		return Grant{}
	}
	return Grant{Owner: owner, Level: Write}
}

// Each returns what a user may do with several things. Those with which they may
// do nothing are left out.
func (c *Checker) Each(ctx context.Context, userID int64, kind Kind, ids []int64) (map[int64]Grant, error) {
	grants := map[int64]Grant{}
	if len(ids) == 0 {
		return grants, nil
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	owners, err := (*kind.owners)(ctx, c.q, string(list))
	if err != nil {
		return nil, err
	}
	for id, owner := range owners {
		if g := decide(userID, owner); g.Level > Nothing {
			grants[id] = g
		}
	}
	return grants, nil
}

// Ask returns what a user may do with something, or an error if that is less than
// they need: ErrNothing or ErrReadOnly.
func (c *Checker) Ask(ctx context.Context, userID int64, need Level, kind Kind, id int64) (Grant, error) {
	grants, err := c.Each(ctx, userID, kind, []int64{id})
	if err != nil {
		return Grant{}, err
	}
	return grants[id].enough(need)
}

// AskImport is Ask for the id of an import, which is a text.
func (c *Checker) AskImport(userID int64, need Level, id string) (Grant, error) {
	owner, ok := c.imports(id)
	if !ok {
		return Grant{}, ErrNothing
	}
	return decide(userID, owner).enough(need)
}

func (g Grant) enough(need Level) (Grant, error) {
	switch {
	case g.Level == Nothing:
		return Grant{}, ErrNothing
	case g.Level < need:
		return Grant{}, ErrReadOnly
	}
	return g, nil
}
