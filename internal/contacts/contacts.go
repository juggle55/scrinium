// Package contacts knows what the address books and contacts are that package
// davstore keeps a copy of, and changes them.
package contacts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Kind describes address books and contacts for the sync.
var Kind = &davstore.Kind{
	Name:        "addressbook",
	Content:     dav.AddressBooks,
	Read:        read,
	Table:       "contacts",
	Indexed:     `SELECT 1 FROM contact_search WHERE rowid = i.object_id`,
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

// read finds what lists and suggestions need. Lists of contacts are only kept.
func read(data string) (uid string, index davstore.Index, err error) {
	c, err := vcard.Parse(data)
	if err != nil {
		return "", nil, err
	}
	if c.Group {
		return c.UID, nil, nil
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
		if _, err := tx.ExecContext(ctx, `INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, objectID, collectionID, c.Name, c.First, c.Last, c.Nickname, c.Affiliation(), string(phones), c.HasPhoto()); err != nil {
			return err
		}
		words := strings.Join([]string{c.Name, c.First, c.Last, c.Nickname, c.Affiliation()}, " ")
		if _, err := tx.ExecContext(ctx, `INSERT INTO contact_words (rowid, words) VALUES (?, ?)`, objectID, words); err != nil {
			return err
		}
		name := strings.Join([]string{c.Name, c.First, c.Middle, c.Last, c.Nickname}, "\n")
		other := []string{c.Affiliation(), c.Note}
		for _, list := range [][]vcard.Entry{c.Emails, c.Phones} {
			for _, e := range list {
				other = append(other, e.Value)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO contact_search (rowid, name, other, numbers) VALUES (?, ?, ?, ?)`,
			objectID, name, strings.Join(other, "\n"), digitsOf(numbers)); err != nil {
			return err
		}
		for i, e := range c.Emails {
			at := strings.LastIndexByte(e.Value, '@')
			if at <= 0 || at == len(e.Value)-1 || strings.ContainsAny(e.Value, " <>,;") {
				continue // nobody can write to it
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO contact_emails (object_id, position, addr, domain) VALUES (?, ?, ?, ?)`,
				objectID, i, e.Value, e.Value[at+1:]); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// AddressBook is an address book on the server.
type AddressBook struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ReadOnly bool   `json:"readOnly"`
	// Hidden address books are left out by the browser, not by the API.
	Hidden   bool `json:"hidden"`
	Contacts int  `json:"contacts"`
	// Unreadable counts contacts that Scrinium cannot read and does not show.
	Unreadable int `json:"unreadable"`
}

// Store reads address books and contacts. Every method is limited to one user.
type Store struct {
	dav *davstore.Store
	db  *sql.DB
}

// NewStore returns a Store for the contacts in the copy.
func NewStore(copy *davstore.Store) *Store { return &Store{copy, copy.DB()} }

// AddressBooks returns the address books as they were loaded last.
func (s *Store) AddressBooks(ctx context.Context, userID int64) ([]AddressBook, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, read_only, hidden,
		(SELECT COUNT(*) FROM contacts WHERE collection_id = c.id),
		(SELECT COUNT(*) FROM dav_objects WHERE collection_id = c.id AND unreadable)
		FROM dav_collections c WHERE user_id = ? AND kind = ? ORDER BY name COLLATE NOCASE, id`, userID, Kind.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AddressBook{}
	for rows.Next() {
		var b AddressBook
		if err := rows.Scan(&b.ID, &b.Name, &b.ReadOnly, &b.Hidden, &b.Contacts, &b.Unreadable); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SetHidden stores whether the user wants to see an address book. Its contacts
// are still suggested.
func (s *Store) SetHidden(ctx context.Context, userID, id int64, hidden bool) error {
	return s.dav.SetHidden(ctx, userID, Kind, id, hidden)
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

// Contacts returns all contacts, also those in hidden address books. It never
// reads the vCards, because photos make them large.
func (s *Store) Contacts(ctx context.Context, userID int64) ([]Contact, error) {
	return s.contacts(ctx, ` ORDER BY k.object_id`, userID)
}

// contacts loads those of a user. rest is the end of the query.
func (s *Store) contacts(ctx context.Context, rest string, userID int64, args ...any) ([]Contact, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT k.object_id, k.collection_id, k.name, k.first_name, k.last_name, k.nickname, k.organization, k.phones, k.has_photo,
		(SELECT json_group_array(addr) FROM (SELECT addr FROM contact_emails WHERE object_id = k.object_id ORDER BY position))
		FROM contacts k JOIN dav_collections c ON c.id = k.collection_id WHERE c.user_id = ?`+rest, append([]any{userID}, args...)...)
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
	for _, list := range []*[]vcard.Entry{&c.Emails, &c.Phones, &c.Websites} {
		if *list == nil {
			*list = []vcard.Entry{} // [] in JSON
		}
	}
	if c.Addresses == nil {
		c.Addresses = []vcard.Address{}
	}
	return Details{o.ID, o.CollectionID, o.ETag, c.HasPhoto(), *c}, nil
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
