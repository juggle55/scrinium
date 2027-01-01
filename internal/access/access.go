// Package access decides who may see or change what. It is asked about every id
// that comes from the browser, before anything else is done with it. The answer
// names the owner, and what follows works on their behalf: with their accounts,
// and with queries for what is theirs.
//
// Users may do everything with what is their own, unless it is on a server and the
// connection to it is only for reading. With what someone shares with them, they may do
// what the share says, but never more than its owner. With anything else, they may do
// nothing. Shares are only about what is on a server: never about settings, addresses,
// drafts or logins.
package access

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/juggle55/scrinium/internal/access/queries"
)

var (
	// ErrNothing means that something does not exist, or that the user must not
	// know that it does.
	ErrNothing = errors.New("it does not exist, or belongs to someone else")
	// ErrReadOnly means that the user may see something, but not change it.
	ErrReadOnly = errors.New("it can only be read")
	// ErrSharedToRead is the same for what someone else shares: it is not up to the user.
	ErrSharedToRead = fmt.Errorf("someone else shares it: %w", ErrReadOnly)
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
	// Shared means that it belongs to someone else. Then a handler must show no more than
	// was shared, and do nothing in the owner's name but change it.
	Shared bool
}

// Kind is what an id belongs to: they are only unique among the same kind.
type Kind struct {
	name string
	// owners and shares are pointers so that kinds can be compared. shares is nil for what
	// cannot be shared.
	owners *finder
	shares *shareFinder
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

// shareFinder returns those of the ids that others share with a user, and whether to
// write. The same one can be there twice.
type shareFinder func(ctx context.Context, q *queries.Queries, userID int64, ids string) (map[int64]bool, error)

type (
	sharesParams = struct {
		UserID int64
		IDs    string
	}
	sharesRow = struct {
		ID       int64
		Writable bool
	}
)

// shareable is a kind that others can get to see or change.
func shareable[P ~sharesParams, R ~sharesRow](kind Kind, find func(*queries.Queries, context.Context, P) ([]R, error)) Kind {
	var shares shareFinder = func(ctx context.Context, q *queries.Queries, userID int64, ids string) (map[int64]bool, error) {
		rows, err := find(q, ctx, P(sharesParams{userID, ids}))
		found := map[int64]bool{}
		for _, r := range rows {
			row := sharesRow(r)
			found[row.ID] = found[row.ID] || row.Writable
		}
		return found, err
	}
	kind.shares = &shares
	return kind
}

func newKind[R any](name string, find func(*queries.Queries, context.Context, string) ([]R, error), see func(R) owned) Kind {
	var owners finder = func(ctx context.Context, q *queries.Queries, ids string) (list []owned, err error) {
		rows, err := find(q, ctx, ids)
		for _, r := range rows {
			list = append(list, see(r))
		}
		return list, err
	}
	return Kind{name: name, owners: &owners}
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
	// Account is the connection to an account, with its settings.
	Account = here("account", (*queries.Queries).AccountOwners)
	// Mail is everything in an account on its server, with the id of the account. It
	// is for what concerns no folder that exists, such as creating one.
	Mail = shareable(onServer("mail", (*queries.Queries).MailOwners), (*queries.Queries).MailShares)
	// CalendarServer is where an account has its calendars and contacts, with the id of the account. It
	// is for creating some there. What is there already is a Collection.
	CalendarServer = onServer("calendar server", (*queries.Queries).CalendarServerOwners)
	// Mailbox is a folder of an account, and what is in it.
	Mailbox = shareable(onServer("mailbox", (*queries.Queries).MailboxOwners), (*queries.Queries).MailboxShares)
	Message = shareable(onServer("message", (*queries.Queries).MessageOwners), (*queries.Queries).MessageShares)
	// Sender is an address of an account. Sending from it needs Write, and nobody else gets that.
	Sender = onServer("sender", (*queries.Queries).SenderOwners)

	Draft = here("draft", (*queries.Queries).DraftOwners)
	// Template is a text for messages.
	Template = here("template", (*queries.Queries).TemplateOwners)
	// Tag is the name and the colour of a keyword.
	Tag = here("tag", (*queries.Queries).TagOwners)
	// OwnKey is a key of the user for encrypted mail, and OtherKey that of someone they write to.
	OwnKey   = here("own key", (*queries.Queries).OwnKeyOwners)
	OtherKey = here("key of someone else", (*queries.Queries).OtherKeyOwners)
	// Upload is a file that is attached to a draft.
	Upload = here("upload", (*queries.Queries).UploadOwners)
	// Outgoing is a message in the outbox. Whether its account may send is asked
	// there, because it can still be edited or discarded.
	Outgoing = here("outgoing message", (*queries.Queries).OutgoingOwners)

	// Calendar is a calendar with its name and colour, and what is in it.
	Calendar = shareable(onServer("calendar", (*queries.Queries).CalendarOwners), (*queries.Queries).CollectionShares)
	Event    = shareable(onServer("event", (*queries.Queries).EventOwners), (*queries.Queries).ObjectShares)

	Task = shareable(onServer("task", (*queries.Queries).TaskOwners), (*queries.Queries).ObjectShares)

	AddressBook = shareable(onServer("address book", (*queries.Queries).AddressBookOwners), (*queries.Queries).CollectionShares)
	Contact     = shareable(onServer("contact", (*queries.Queries).ContactOwners), (*queries.Queries).ObjectShares)

	// ContactGroup is a list of contacts, which is an object of its own.
	ContactGroup = shareable(onServer("group of contacts", (*queries.Queries).ContactGroupOwners), (*queries.Queries).ObjectShares)

	// Collection is a calendar or an address book, if it does not matter which.
	Collection = shareable(onServer("collection", (*queries.Queries).CollectionOwners), (*queries.Queries).CollectionShares)
	// CollectionSettings is what only Scrinium knows of one: whether it is shown,
	// and whether the user wants it to be read-only.
	CollectionSettings = here("settings of a collection", (*queries.Queries).CollectionSettingsOwners)

	// Received is a share, with what its grantee has chosen for it. It is theirs. Its
	// owner names it by what is shared, and with whom.
	Received = here("received share", (*queries.Queries).ShareGrantees)

	// EndedShare is the note for an owner that a share has ended without them.
	EndedShare = here("ended share", (*queries.Queries).EndedShareOwners)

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

// share is what others let a user do with something.
type share int

const (
	notShared share = iota
	toRead
	toWrite
)

// decide is the rule for everything. A share never allows more than the connection of
// the owner, so a share to write is one to read while that is read-only.
func decide(userID int64, x owned, others share) Grant {
	g := Grant{Owner: x.userID, Level: Write, Shared: x.userID != userID}
	switch {
	case userID == 0 || g.Shared && others == notShared:
		return Grant{}
	case !x.writable || g.Shared && others == toRead:
		g.Level = Read
	}
	return g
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
	shares := map[int64]bool{}
	if kind.shares != nil && slices.ContainsFunc(owners, func(x owned) bool { return x.userID != userID }) {
		if shares, err = (*kind.shares)(ctx, c.q, userID, string(list)); err != nil {
			return nil, err
		}
	}
	for _, x := range owners {
		others := notShared
		if write, ok := shares[x.id]; ok {
			others = toRead
			if write {
				others = toWrite
			}
		}
		if g := decide(userID, x, others); g.Level > Nothing {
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
	return decide(userID, owned{userID: owner, writable: true}, notShared).enough(need)
}

func (g Grant) enough(need Level) (Grant, error) {
	switch {
	case g.Level == Nothing:
		return Grant{}, ErrNothing
	case g.Level < need && g.Shared:
		return Grant{}, ErrSharedToRead
	case g.Level < need:
		return Grant{}, ErrReadOnly
	}
	return g, nil
}
