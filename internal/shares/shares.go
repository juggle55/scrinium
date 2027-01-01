// Package shares is what users share with each other: who has started which share, and
// what others have changed. Who may do what with it is up to internal/access.
package shares

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/shares/queries"
)

var (
	// ErrNoTarget means that there is nothing to share, or that it belongs to someone else.
	ErrNoTarget = errors.New("there is nothing to share")
	// ErrNoGrantee is for someone who does not exist or is locked, and for oneself.
	ErrNoGrantee = errors.New("nothing can be shared with this user")
	// ErrNoShare means that a share has ended.
	ErrNoShare = errors.New("there is no such share")
	// ErrOnlyToRead means that the owner's connection is only for reading.
	ErrOnlyToRead = errors.New("the connection is only for reading, so it can only be shared to read")
)

// Kind is what is shared.
type Kind string

const (
	Account     Kind = "account" // with all folders, also later ones
	Mailbox     Kind = "mailbox"
	Calendar    Kind = "calendar"
	AddressBook Kind = "addressbook"
)

// Permission is what someone else may do.
type Permission string

const (
	Read  Permission = "read"
	Write Permission = "write"
)

// Target is something that can be shared.
type Target struct {
	Kind Kind
	ID   int64
}

// Person is another user of this Scrinium.
type Person struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Share is what its owner sees of one.
type Share struct {
	Person
	Permission Permission `json:"permission"`
	// Locked users keep their shares, but reach nothing.
	Locked bool `json:"locked"`
}

// Received is what someone sees of a share that they have got.
type Received struct {
	ID    int64  `json:"id"`
	Kind  Kind   `json:"kind"`
	Owner string `json:"owner"`
	Name  string `json:"name"`
	// Account is where a folder is.
	Account string `json:"account,omitempty"`
	// Permission is what is possible now: never more than the owner's connection allows.
	Permission Permission `json:"permission"`
	Choice
	// AccountID is the account that is shared, or that the folder is in. MailboxID is the
	// folder, if only that is shared.
	AccountID int64 `json:"accountId,omitempty"`
	MailboxID int64 `json:"mailboxId,omitempty"`
	// CollectionID is a calendar or an address book.
	CollectionID int64  `json:"collectionId,omitempty"`
	OwnerID      int64  `json:"-"`
	DAVAccount   int64  `json:"-"` // that of the collection
	Color        string `json:"color"`
	// Icon is that of a shared account, if its owner has chosen one.
	Icon accounts.Icon `json:"icon,omitempty"`
	// Picture is the version of its picture, which goes before the icon.
	Picture string `json:"picture,omitempty"`
	// HasInbox means that InInbox and Notify are about something.
	HasInbox bool  `json:"hasInbox"`
	State    State `json:"state,omitempty"`
}

// Choice is what the grantee can choose for a share.
type Choice struct {
	Hidden bool `json:"hidden"`
	// InInbox adds the inbox to all inboxes, and Notify tells about new mail in it.
	InInbox bool `json:"inInbox"`
	Notify  bool `json:"notify"`
	// Remind is about the events of a calendar.
	Remind bool `json:"remind"`
}

// State is what keeps a shared account from being current. The reason is not for others.
type State string

const (
	Working State = ""
	Paused  State = "paused"  // by the owner
	Stopped State = "stopped" // the owner has to connect it again
)

// Store reads and changes shares.
type Store struct {
	db  *sql.DB
	q   *queries.Queries
	now func() time.Time
}

func NewStore(database *sql.DB) *Store {
	return &Store{db: database, q: queries.New(database), now: time.Now}
}

// Others returns the users with whom someone can share something.
func (s *Store) Others(ctx context.Context, userID int64) ([]Person, error) {
	rows, err := s.q.Others(ctx, userID)
	list := []Person{}
	for _, r := range rows {
		list = append(list, Person(r))
	}
	return list, err
}

// target returns the name of a target, and whether it can only be read.
func target(ctx context.Context, q *queries.Queries, owner int64, t Target) (name string, readOnly bool, err error) {
	switch t.Kind {
	case Account:
		var r queries.AccountTargetRow
		r, err = q.AccountTarget(ctx, queries.AccountTargetParams{ID: t.ID, OwnerID: owner})
		name, readOnly = r.Name, r.ReadOnly
	case Mailbox:
		var r queries.MailboxTargetRow
		r, err = q.MailboxTarget(ctx, queries.MailboxTargetParams{ID: t.ID, OwnerID: owner})
		name, readOnly = r.Name, r.ReadOnly
	case Calendar, AddressBook:
		var r queries.CollectionTargetRow
		r, err = q.CollectionTarget(ctx, queries.CollectionTargetParams{ID: t.ID, OwnerID: owner, Kind: string(t.Kind)})
		name, readOnly = r.Name, r.ReadOnly
	default:
		err = ErrNoTarget
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoTarget
	}
	return name, readOnly, err
}

// Of returns the shares of something that belongs to the owner, and whether their
// connection to it is only for reading.
func (s *Store) Of(ctx context.Context, owner int64, t Target) (list []Share, readOnly bool, err error) {
	if _, readOnly, err = target(ctx, s.q, owner, t); err != nil {
		return nil, false, err
	}
	rows, err := s.q.SharesOf(ctx, queries.SharesOfParams{OwnerID: owner, Kind: string(t.Kind), TargetID: t.ID})
	list = []Share{}
	for _, r := range rows {
		list = append(list, Share{Person{r.GranteeID, r.Name}, Permission(r.Permission), r.Locked})
	}
	return list, readOnly, err
}

// Put shares something with someone, or changes what they may do with it.
func (s *Store) Put(ctx context.Context, owner int64, t Target, grantee int64, p Permission) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		_, readOnly, err := target(ctx, q, owner, t)
		if err != nil {
			return err
		}
		if p != Read && readOnly {
			return ErrOnlyToRead
		}
		// Whoever has it already can be locked meanwhile.
		n, err := q.ChangeShare(ctx, queries.ChangeShareParams{Permission: string(p), OwnerID: owner, GranteeID: grantee, Kind: string(t.Kind), TargetID: t.ID})
		if err != nil || n > 0 {
			return err
		}
		if ok, err := q.CanBeGiven(ctx, queries.CanBeGivenParams{GranteeID: grantee, OwnerID: owner}); err != nil {
			return err
		} else if !ok {
			return ErrNoGrantee
		}
		id := sql.NullInt64{Int64: t.ID, Valid: true}
		add := queries.AddShareParams{OwnerID: owner, GranteeID: grantee, Kind: string(t.Kind), Permission: string(p), CreatedAt: db.Timestamp(s.now())}
		switch t.Kind {
		case Account:
			add.AccountID = id
		case Mailbox:
			add.MailboxID = id
		default:
			add.CollectionID = id
		}
		return q.AddShare(ctx, add)
	})
}

// End takes something back from someone.
func (s *Store) End(ctx context.Context, owner int64, t Target, grantee int64) error {
	n, err := s.q.EndShare(ctx, queries.EndShareParams{OwnerID: owner, GranteeID: grantee, Kind: string(t.Kind), TargetID: t.ID})
	if err == nil && n == 0 {
		return ErrNoShare
	}
	return err
}

// Ended is a share of a folder that has ended without its owner: another program has deleted the
// folder, or put another one in its place.
type Ended struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"accountId"`
	Folder    string `json:"folder"`
	With      string `json:"with"`
	Since     string `json:"since"`
	At        string `json:"at"`
}

// Ended returns those that the owner has not read yet, oldest first.
func (s *Store) Ended(ctx context.Context, owner int64) ([]Ended, error) {
	rows, err := s.q.Ended(ctx, owner)
	list := []Ended{}
	for _, r := range rows {
		list = append(list, Ended{ID: r.ID, AccountID: r.AccountID, Folder: r.Folder, With: r.Name, Since: r.Since, At: r.At})
	}
	return list, err
}

// ForgetEnded is for an owner who has read it.
func (s *Store) ForgetEnded(ctx context.Context, owner, id int64) error {
	n, err := s.q.ForgetEnded(ctx, queries.ForgetEndedParams{ID: id, OwnerID: owner})
	if err == nil && n == 0 {
		return ErrNoShare
	}
	return err
}

// With returns what others share with a user.
func (s *Store) With(ctx context.Context, userID int64) ([]Received, error) {
	rows, err := s.q.SharedWith(ctx, userID)
	list := []Received{}
	for _, r := range rows {
		p := Read
		if r.Writable {
			p = Write
		}
		state := Working
		if !r.Enabled {
			state = Paused
		}
		list = append(list, Received{
			ID: r.ID, Kind: Kind(r.Kind), Owner: r.Owner, Name: r.Title, Account: r.Account, Permission: p, Choice: Choice{r.Hidden, r.InInbox, r.Notify, r.Remind},
			AccountID: r.AccountID, MailboxID: r.MailboxID, Color: r.Color, Icon: accounts.Icon(r.Icon), Picture: r.Picture, HasInbox: r.HasInbox, State: state, CollectionID: r.CollectionID, OwnerID: r.OwnerID, DAVAccount: r.CollectionAccountID,
		})
	}
	return list, err
}

// Choice returns what a grantee has chosen.
func (s *Store) Choice(ctx context.Context, userID, id int64) (Choice, error) {
	c, err := s.q.Choice(ctx, queries.ChoiceParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoShare
	}
	return Choice(c), err
}

// Choose stores it. The share stays as it is.
func (s *Store) Choose(ctx context.Context, userID, id int64, c Choice) error {
	n, err := s.q.SetChoice(ctx, queries.SetChoiceParams{Hidden: c.Hidden, InInbox: c.InInbox, Notify: c.Notify, Remind: c.Remind, ID: id, UserID: userID})
	if err == nil && n == 0 {
		return ErrNoShare
	}
	return err
}

// GranteesOf returns everyone who has something of a user.
func (s *Store) GranteesOf(ctx context.Context, owner int64) ([]int64, error) {
	return s.q.GranteesOf(ctx, owner)
}

// --- the log ---------------------------------------------------------------------------

// OfFolders returns the names of those with whom any of some folders is shared by itself. That
// ends with the folder, unlike the share of a whole account.
func (s *Store) OfFolders(ctx context.Context, owner int64, ids []int64) ([]string, error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	names, err := s.q.MailboxGrantees(ctx, queries.MailboxGranteesParams{OwnerID: owner, IDs: string(list)})
	return append([]string{}, names...), err
}

// Action is what someone has done with things of someone else.
type Action string

const (
	Create  Action = "create"
	Change  Action = "change"
	Delete  Action = "delete"
	Restore Action = "restore" // what was just deleted

	Seen    Action = "seen"
	Unseen  Action = "unseen"
	Flag    Action = "flag"
	Unflag  Action = "unflag"
	Tag     Action = "tag"
	Untag   Action = "untag"
	Move    Action = "move"
	Archive Action = "archive"
	Junk    Action = "junk"
	NotJunk Action = "notJunk"
	Trash   Action = "trash"
)

const (
	// logTime is how long the owner can see what others have changed.
	logTime = 90 * 24 * time.Hour
	// maxEntries is how much of it is shown.
	maxEntries = 100
)

// Entry is one line of the log. It never says what a message, an event or a contact is
// about.
type Entry struct {
	At     string `json:"at"`
	Who    string `json:"who"`
	Action Action `json:"action"`
	Count  int64  `json:"count"`
	// Name is what the target was called at that time, or the folder in a whole account.
	Name string `json:"name"`
}

// Record notes that someone else has changed something of the owner. Without the target,
// which may be gone by now, there is nothing to note it for.
func (s *Store) Record(ctx context.Context, owner, actor int64, t Target, action Action, count int) error {
	if owner == actor || count <= 0 {
		return nil
	}
	name, _, err := target(ctx, s.q, owner, t)
	if errors.Is(err, ErrNoTarget) {
		return nil
	}
	if err != nil {
		return err
	}
	if t.Kind == Mailbox {
		// It is noted where the owner has shared it, with the name of the folder.
		account, err := s.q.AccountShareFor(ctx, queries.AccountShareForParams{MailboxID: t.ID, GranteeID: actor})
		if err == nil {
			t = Target{Account, account}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if err := s.q.ShortenLog(ctx, db.Timestamp(s.now().Add(-logTime))); err != nil {
		return err
	}
	return s.q.AddToLog(ctx, queries.AddToLogParams{
		At: db.Timestamp(s.now()), OwnerID: owner, Kind: string(t.Kind), TargetID: t.ID, TargetName: name, Action: string(action), Count: int64(count), ActorID: actor,
	})
}

// Log returns what others have changed, the newest first.
func (s *Store) Log(ctx context.Context, owner int64, t Target) ([]Entry, error) {
	since := db.Timestamp(s.now().Add(-logTime))
	if err := s.q.ShortenLog(ctx, since); err != nil {
		return nil, err
	}
	rows, err := s.q.LogOf(ctx, queries.LogOfParams{OwnerID: owner, Kind: string(t.Kind), TargetID: t.ID, Since: since, Max: maxEntries})
	list := []Entry{}
	for _, r := range rows {
		list = append(list, Entry{At: r.At, Who: r.ActorName, Action: Action(r.Action), Count: r.Count, Name: r.TargetName})
	}
	return list, err
}
