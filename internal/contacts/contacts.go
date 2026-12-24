// Package contacts knows what the address books and contacts are that package
// davstore keeps a copy of.
package contacts

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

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
