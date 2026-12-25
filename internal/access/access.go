// Package access decides who may see or change what. It is asked about every id
// that comes from the browser, before anything else is done with it. The answer
// names the owner, and what follows works on their behalf: with their accounts,
// and with queries for what is theirs.
//
// Users may do everything with what is their own, unless it is on a server and the
// connection to it is only for reading. With anything else, they may do nothing.
// Shares only have to change this package.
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

// owned is something that exists.
type owned struct {
	id, userID int64
	// writable is false if its owner may only read it, too.
	writable bool
}

// finder returns those of the ids in a JSON array that exist.
type finder func(ctx context.Context, q *queries.Queries, ids string) ([]owned, error)

func newKind[R any](name string, find func(*queries.Queries, context.Context, string) ([]R, error), see func(R) owned) Kind {
	var owners finder = func(ctx context.Context, q *queries.Queries, ids string) (list []owned, err error) {
		rows, err := find(q, ctx, ids)
		for _, r := range rows {
			list = append(list, see(r))
		}
		return list, err
	}
	return Kind{name, &owners}
}

// here is a kind that only Scrinium knows, so its owner may always change it.
func here[R ~struct{ ID, UserID int64 }](name string, find func(*queries.Queries, context.Context, string) ([]R, error)) Kind {
	return newKind(name, find, func(r R) owned {
		row := struct{ ID, UserID int64 }(r)
		return owned{row.ID, row.UserID, true}
	})
}

type onServerRow = struct {
	ID, UserID int64
	Writable   bool
}

// onServer is a kind that is on a server, where the connection may be read-only.
func onServer[R ~onServerRow](name string, find func(*queries.Queries, context.Context, string) ([]R, error)) Kind {
	return newKind(name, find, func(r R) owned {
		row := onServerRow(r)
		return owned{row.ID, row.UserID, row.Writable}
	})
}

var (
	// Account is the connection to a mail account, with its settings.
	Account = here("account", (*queries.Queries).AccountOwners)
	// Mail is everything in an account on its server, with the id of the account. It
	// is for what concerns no folder that exists, such as creating one.
	Mail = onServer("mail", (*queries.Queries).MailOwners)
	// Mailbox is a folder of an account, and what is in it.
	Mailbox = onServer("mailbox", (*queries.Queries).MailboxOwners)
	Message = onServer("message", (*queries.Queries).MessageOwners)
	// Sender is an address of an account. Sending from it needs Write.
	Sender = onServer("sender", (*queries.Queries).SenderOwners)

	Draft = here("draft", (*queries.Queries).DraftOwners)
	// Upload is a file that is attached to a draft.
	Upload = here("upload", (*queries.Queries).UploadOwners)
	// Outgoing is a message in the outbox. Whether its account may send is asked
	// there, because it can still be edited or discarded.
	Outgoing = here("outgoing message", (*queries.Queries).OutgoingOwners)

	// Calendar is a calendar with its name and colour, and what is in it.
	Calendar = onServer("calendar", (*queries.Queries).CalendarOwners)
	Event    = onServer("event", (*queries.Queries).EventOwners)

	AddressBook = onServer("address book", (*queries.Queries).AddressBookOwners)
	Contact     = onServer("contact", (*queries.Queries).ContactOwners)

	// Collection is a calendar or an address book, if it does not matter which.
	Collection = onServer("collection", (*queries.Queries).CollectionOwners)
	// CollectionSettings is what only Scrinium knows of one: whether it is shown,
	// and whether the user wants it to be read-only.
	CollectionSettings = here("settings of a collection", (*queries.Queries).CollectionSettingsOwners)

	// Device is a browser that gets notifications.
	Device = here("device", (*queries.Queries).DeviceOwners)
	// Session is a login.
	Session = here("session", (*queries.Queries).SessionOwners)
	// Passkey is a key that its user can log in with.
	Passkey = here("passkey", (*queries.Queries).PasskeyOwners)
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
func decide(userID int64, x owned) Grant {
	switch {
	case userID == 0 || x.userID != userID:
		return Grant{}
	case !x.writable:
		return Grant{Owner: x.userID, Level: Read}
	}
	return Grant{Owner: x.userID, Level: Write}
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
	for _, x := range owners {
		if g := decide(userID, x); g.Level > Nothing {
			grants[x.id] = g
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
	return decide(userID, owned{userID: owner, writable: true}).enough(need)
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
