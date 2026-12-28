// Package contacts knows what the address books and contacts are that package
// davstore keeps a copy of, and changes them.
package contacts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/juggle55/scrinium/internal/contacts/queries"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Kind describes address books and contacts for the sync.
var Kind = &davstore.Kind{
	Name:    "addressbook",
	Content: dav.AddressBooks,
	Read:    read,
	Table:   "contacts",
	Indexed: `SELECT 1 FROM contact_search WHERE rowid = i.object_id AND i.birthday IS NOT NULL AND i.uid IS NOT NULL`,
	Others:  []string{"contact_groups"},
	// Groups were only kept before 0039.
	Unread: `SELECT o.id AS object_id FROM dav_objects AS o JOIN dav_collections AS c ON c.id = o.collection_id WHERE c.kind = 'addressbook' AND NOT o.unreadable
		AND NOT EXISTS (SELECT 1 FROM contacts WHERE object_id = o.id) AND NOT EXISTS (SELECT 1 FROM contact_groups WHERE object_id = o.id)`,
	Stamp:       vcard.Stamp,
	ContentType: "text/vcard; charset=utf-8",
	Ending:      ".vcf",
	// Photos make contacts large. With 1 MB each, this many still fit into one
	// answer. If not, the sync asks for fewer.
	BatchSize:     20,
	Changed:       events.TypeContactsChanged,
	StatusChanged: events.TypeContactsStatus,
	NotLoaded:     phrase.ContactsNotLoaded.Say(),
}

// read finds what lists and suggestions need.
func read(data string) (uid string, index davstore.Index, err error) {
	c, err := vcard.Parse(data)
	if err != nil {
		return "", nil, err
	}
	if c.Group {
		return c.UID, func(ctx context.Context, tx *sql.Tx, collectionID, objectID int64) error {
			return indexGroup(ctx, queries.New(tx), collectionID, objectID, c)
		}, nil
	}
	return c.UID, func(ctx context.Context, tx *sql.Tx, collectionID, objectID int64) error {
		numbers := []string{}
		for _, p := range c.Phones {
			numbers = append(numbers, p.Value)
		}
		phones, err := json.Marshal(numbers)
		if err != nil {
			return err
		}
		q := queries.New(tx)
		if err := q.AddContact(ctx, queries.AddContactParams{
			ObjectID: objectID, CollectionID: collectionID, Name: c.Name, FirstName: c.First, LastName: c.Last, Nickname: c.Nickname,
			Organization: c.Affiliation(), Phones: string(phones), HasPhoto: c.HasPhoto(),
			Birthday: sql.NullString{String: c.Birthday, Valid: true}, UID: sql.NullString{String: vcard.Ref(c.UID), Valid: true},
		}); err != nil {
			return err
		}
		for _, name := range c.Categories {
			if err := q.AddCategory(ctx, queries.AddCategoryParams{ObjectID: objectID, Name: name}); err != nil {
				return err
			}
		}
		words := strings.Join([]string{c.Name, c.First, c.Last, c.Nickname, c.Affiliation()}, " ")
		if err := q.IndexContactWords(ctx, queries.IndexContactWordsParams{ObjectID: objectID, Words: words}); err != nil {
			return err
		}
		name := strings.Join([]string{c.Name, c.First, c.Middle, c.Last, c.Nickname}, "\n")
		other := []string{c.Affiliation(), c.Note}
		for _, list := range [][]vcard.Entry{c.Emails, c.Phones} {
			for _, e := range list {
				other = append(other, e.Value)
			}
		}
		if err := q.IndexContact(ctx, queries.IndexContactParams{ObjectID: objectID, Name: name, Other: strings.Join(other, "\n"), Numbers: digitsOf(numbers)}); err != nil {
			return err
		}
		for i, e := range c.Emails {
			at := strings.LastIndexByte(e.Value, '@')
			if at <= 0 || at == len(e.Value)-1 || strings.ContainsAny(e.Value, " <>,;") {
				continue // nobody can write to it
			}
			if err := q.AddContactEmail(ctx, queries.AddContactEmailParams{ObjectID: objectID, Position: int64(i), Addr: e.Value, Domain: e.Value[at+1:]}); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// AddressBook is an address book on the server.
type AddressBook struct {
	ID        int64  `json:"id"`
	AccountID *int64 `json:"accountId"` // null for what others share
	Name      string `json:"name"`
	ReadOnly  bool   `json:"readOnly"`
	// ServerReadOnly means that the server allows nothing else. Without it, the user
	// has chosen that, for this address book or for its whole account, or has paused the account.
	ServerReadOnly bool `json:"serverReadOnly"`
	// Hidden address books are left out by the browser, not by the API.
	Hidden   bool `json:"hidden"`
	Contacts int  `json:"contacts"`
	// Unreadable counts contacts that Scrinium cannot read and does not show.
	Unreadable int `json:"unreadable"`
	// Owner is only set for one that someone else shares. Hidden is then the choice for the
	// share, and ReadOnly is about what the user may do.
	Owner *davstore.Owner `json:"owner,omitempty"`
}

// Store reads address books and contacts. Every method is limited to one user.
type Store struct {
	dav *davstore.Store
	db  *sql.DB
	q   *queries.Queries
}

// NewStore returns a Store for the contacts in the copy.
func NewStore(copy *davstore.Store) *Store {
	return &Store{dav: copy, db: copy.DB(), q: queries.New(copy.DB())}
}

// AddressBooks returns the address books as they were loaded last, and then those that others
// share.
func (s *Store) AddressBooks(ctx context.Context, userID int64) ([]AddressBook, error) {
	rows, err := s.q.AddressBooks(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []AddressBook{}
	for _, b := range rows {
		out = append(out, AddressBook{ID: b.ID, AccountID: davstore.Of(b.AccountID), Name: b.Name, ReadOnly: !b.Writable, ServerReadOnly: b.ReadOnly, Hidden: b.Hidden, Contacts: int(b.Contacts), Unreadable: int(b.Unreadable)})
	}
	shared, err := s.q.SharedAddressBooks(ctx, userID)
	for _, b := range shared {
		out = append(out, AddressBook{ID: b.ID, Name: b.Name, ReadOnly: !b.Writable, ServerReadOnly: !b.Writable, Hidden: b.Hidden, Contacts: int(b.Contacts),
			Owner: &davstore.Owner{Name: b.Owner, ShareID: b.ShareID, UserID: b.OwnerID, AccountID: b.AccountID}})
	}
	return out, err
}

// SetHidden stores whether the user wants to see an address book. Its contacts
// are still suggested.
func (s *Store) SetHidden(ctx context.Context, userID, id int64, hidden bool) error {
	return s.dav.SetHidden(ctx, userID, Kind, id, hidden)
}

// SetReadOnly stores whether the user wants to only read an address book. Its contacts
// are still suggested.
func (s *Store) SetReadOnly(ctx context.Context, userID, id int64, readOnly bool) error {
	return s.dav.SetReadOnly(ctx, userID, Kind, id, readOnly)
}

// Contact is what the list of all contacts shows, and what its filter looks at.
type Contact struct {
	ID            int64    `json:"id"`
	AddressBookID int64    `json:"addressBookId"`
	Name          string   `json:"name"`
	FirstName     string   `json:"firstName"`
	LastName      string   `json:"lastName"`
	Nickname      string   `json:"nickname"`
	Organization  string   `json:"organization"`
	Emails        []string `json:"emails"` // the preferred one first
	Phones        []string `json:"phones"`
	HasPhoto      bool     `json:"hasPhoto"`
}

// Contacts returns all contacts, also those in hidden address books, and what others share
// unless that is hidden. It never
// reads the vCards, because photos make them large.
func (s *Store) Contacts(ctx context.Context, userID int64) ([]Contact, error) {
	return s.contacts(ctx, davstore.Listed, ` ORDER BY k.object_id`, userID)
}

// contacts loads those in some collections, which is davstore.Listed or Searchable. rest is the end of the query. It is not in a .sql
// file, because the conditions of a search depend on what the user looks for. CROSS JOIN keeps SQLite from
// reading the contacts of all users, see EventsBetween in the calendar.
func (s *Store) contacts(ctx context.Context, where, rest string, userID int64, args ...any) ([]Contact, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT k.object_id, k.collection_id, k.name, k.first_name, k.last_name, k.nickname, k.organization, k.phones, k.has_photo,
		(SELECT json_group_array(addr) FROM (SELECT addr FROM contact_emails WHERE object_id = k.object_id ORDER BY position))
		FROM collections c CROSS JOIN contacts k ON k.collection_id = c.id WHERE `+where+rest, append([]any{userID, userID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		var phones, emails []byte
		if err := rows.Scan(&c.ID, &c.AddressBookID, &c.Name, &c.FirstName, &c.LastName, &c.Nickname, &c.Organization, &phones, &c.HasPhoto, &emails); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal(phones, &c.Phones), json.Unmarshal(emails, &c.Emails)); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Details is everything about one contact that Scrinium understands.
type Details struct {
	ID            int64  `json:"id"`
	AddressBookID int64  `json:"addressBookId"`
	ETag          string `json:"etag"` // for changing it, may be empty
	HasPhoto      bool   `json:"hasPhoto"`
	vcard.Card
}

// Contact returns one contact, or davstore.ErrNotFound.
func (s *Store) Contact(ctx context.Context, userID, id int64) (Details, error) {
	o, err := s.dav.Object(ctx, userID, Kind, id)
	if err != nil {
		return Details{}, err
	}
	c, err := vcard.Parse(o.Data)
	if err != nil {
		return Details{}, err
	}
	return details(o, c), nil
}

func details(o davstore.Object, c *vcard.Card) Details {
	for _, list := range []*[]vcard.Entry{&c.Emails, &c.Phones, &c.Websites} {
		if *list == nil {
			*list = []vcard.Entry{} // [] in JSON
		}
	}
	if c.Addresses == nil {
		c.Addresses = []vcard.Address{}
	}
	return Details{o.ID, o.CollectionID, o.ETag, c.HasPhoto(), *c}
}

// Addresses returns the mail addresses of a contact that someone can write to, the
// preferred one first. It does not read the vCard, see Contacts.
func (s *Store) Addresses(ctx context.Context, userID, id int64) ([]string, error) {
	return s.q.ContactAddresses(ctx, queries.ContactAddressesParams{UserID: userID, ObjectID: id})
}

// Photo returns the photo of a contact and its type. Without one, the error is
// davstore.ErrNotFound.
func (s *Store) Photo(ctx context.Context, userID, id int64) (contentType string, data []byte, err error) {
	o, err := s.dav.Object(ctx, userID, Kind, id)
	if err != nil {
		return "", nil, err
	}
	c, err := vcard.Parse(o.Data)
	if err != nil {
		return "", nil, err
	}
	if contentType, data = c.Photo(); contentType == "" {
		return "", nil, davstore.ErrNotFound
	}
	return contentType, data, nil
}
