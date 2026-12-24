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
	// owners finds the ids in a JSON array, and the owner of each.
	owners string
}

func (k Kind) String() string { return k.name }

const wanted = ` IN (SELECT value FROM json_each(?))`

var (
	// Account is a mail account with its settings.
	Account = Kind{"account", `SELECT id, user_id FROM accounts WHERE id` + wanted}
	// Mailbox is a folder of an account, and what is in it.
	Mailbox = Kind{"mailbox", `SELECT b.id, a.user_id FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id WHERE b.id` + wanted}
	Message = Kind{"message", `SELECT m.id, a.user_id FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		JOIN accounts AS a ON a.id = b.account_id WHERE m.id` + wanted}
	// Sender is an address of an account. Sending from it needs Write.
	Sender = Kind{"sender", `SELECT s.id, a.user_id FROM senders AS s JOIN accounts AS a ON a.id = s.account_id WHERE s.id` + wanted}

	Draft = Kind{"draft", `SELECT id, user_id FROM drafts WHERE id` + wanted}
	// Upload is a file that is attached to a draft.
	Upload = Kind{"upload", `SELECT u.id, d.user_id FROM uploads AS u JOIN drafts AS d ON d.id = u.draft_id WHERE u.id` + wanted}
	// Outgoing is a message in the outbox.
	Outgoing = Kind{"outgoing message", `SELECT id, user_id FROM outbox WHERE id` + wanted}

	// Calendar is a calendar with its name and colour, and what is in it.
	Calendar = Kind{"calendar", `SELECT id, user_id FROM dav_collections WHERE kind = 'calendar' AND id` + wanted}
	Event    = Kind{"event", `SELECT e.object_id, c.user_id FROM events AS e JOIN dav_collections AS c ON c.id = e.collection_id WHERE e.object_id` + wanted}

	// Collection is a calendar or an address book, if it does not matter which.
	Collection = Kind{"collection", `SELECT id, user_id FROM dav_collections WHERE id` + wanted}

	AddressBook = Kind{"address book", `SELECT id, user_id FROM dav_collections WHERE kind = 'addressbook' AND id` + wanted}
	Contact     = Kind{"contact", `SELECT k.object_id, c.user_id FROM contacts AS k JOIN dav_collections AS c ON c.id = k.collection_id WHERE k.object_id` + wanted}

	// Device is a browser that gets notifications.
	Device = Kind{"device", `SELECT id, user_id FROM push_devices WHERE id` + wanted}
	// Session is a login.
	Session = Kind{"session", `SELECT id, user_id FROM sessions WHERE id` + wanted}
	// Passkey is a key that its user can log in with.
	Passkey = Kind{"passkey", `SELECT id, user_id FROM passkeys WHERE id` + wanted}
)

// Checker answers the questions.
type Checker struct {
	db      *sql.DB
	imports func(id string) (owner int64, ok bool)
}

// New returns a Checker. Imports are only in memory, so imports has to find the
// owner of one.
func New(db *sql.DB, imports func(id string) (owner int64, ok bool)) *Checker {
	return &Checker{db: db, imports: imports}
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
	rows, err := c.db.QueryContext(ctx, kind.owners, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, owner int64
		if err := rows.Scan(&id, &owner); err != nil {
			return nil, err
		}
		if g := decide(userID, owner); g.Level > Nothing {
			grants[id] = g
		}
	}
	return grants, rows.Err()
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
