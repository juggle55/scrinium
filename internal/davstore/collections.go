package davstore

import (
	"context"
	"database/sql"
	"errors"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
	"github.com/juggle55/scrinium/internal/db"
)

// Collection is a stored calendar or address book.
type Collection struct {
	ID, AccountID        int64
	Path                 string
	Name                 string
	Writable             bool // the server, the user and the account want it so
	Events, Tasks        bool // what it can hold, see dav.Collection
	syncToken, seenToken string
}

func (s *Store) collections(ctx context.Context, accountID int64, kind *Kind) ([]Collection, error) {
	rows, err := s.q.Collections(ctx, queries.CollectionsParams{AccountID: accountID, Kind: kind.Name})
	var out []Collection
	for _, c := range rows {
		out = append(out, Collection{ID: c.ID, AccountID: accountID, Path: c.Path, Name: c.Name, syncToken: c.SyncToken, seenToken: c.SeenToken})
	}
	return out, err
}

// replaceCollections makes the stored collections of an account equal to list. Those that stay
// keep their id and their objects.
func replaceCollections(ctx context.Context, tx *sql.Tx, l login, kind *Kind, list []dav.Collection) (changed bool, err error) {
	q := queries.New(tx)
	rows, err := q.CollectionsAsListed(ctx, queries.CollectionsAsListedParams{AccountID: l.accountID, Kind: kind.Name})
	if err != nil {
		return false, err
	}
	stored := map[string]dav.Collection{}
	for _, c := range rows {
		stored[c.Path] = dav.Collection{Path: c.Path, Name: c.Name, Color: c.Color, ReadOnly: c.ReadOnly, Events: c.Events, Tasks: c.Tasks}
	}
	for _, c := range list {
		c.SyncToken = "" // belongs to the objects, see Syncer
		old, exists := stored[c.Path]
		delete(stored, c.Path)
		if exists && old == c {
			continue
		}
		changed = true
		if err := q.PutCollection(ctx, queries.PutCollectionParams{
			UserID: l.userID, AccountID: l.accountID, Kind: kind.Name, Path: c.Path, Name: c.Name, Color: c.Color, ReadOnly: c.ReadOnly, Events: c.Events, Tasks: c.Tasks,
		}); err != nil {
			return false, err
		}
	}
	for path := range stored {
		changed = true
		if err := q.DeleteCollection(ctx, queries.DeleteCollectionParams{AccountID: l.accountID, Kind: kind.Name, Path: path}); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// Searchable is the condition for what a search looks through in the collection c. Its parameters
// are the user, twice.
const Searchable = `((c.user_id = ? AND NOT c.hidden) OR ` + shown + `)`

// Listed is the same for lists, where the browser leaves out one's own hidden collections.
const Listed = `(c.user_id = ? OR ` + shown + `)`

const shown = `EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = ? AND w.collection_id = c.id AND NOT w.hidden)`

// Of returns the id of an account as the browser gets it: null for what belongs to none.
func Of(accountID int64) *int64 {
	if accountID == 0 {
		return nil
	}
	return &accountID
}

// Owner says whose a collection is that is shared with the user, and by which share.
type Owner struct {
	Name    string `json:"name"`
	ShareID int64  `json:"shareId"`
	// Stopped means that they have to connect it again. Until then, nothing new arrives.
	Stopped   bool  `json:"stopped,omitempty"`
	UserID    int64 `json:"-"`
	AccountID int64 `json:"-"`
}

// SetHidden stores whether the user wants to see a collection. Only Scrinium
// knows this, not the server.
func (s *Store) SetHidden(ctx context.Context, userID int64, kind *Kind, id int64, hidden bool) error {
	found, err := s.q.SetHidden(ctx, queries.SetHiddenParams{Hidden: hidden, ID: id, UserID: userID, Kind: kind.Name})
	if err == nil && found == 0 {
		return ErrNoCollection
	}
	return err
}

// SetReadOnly stores whether the user wants to only read a collection. Only Scrinium
// knows this, too, and the sync never changes it. A calendar that is only read cannot
// be the one for invitations any more.
func (s *Store) SetReadOnly(ctx context.Context, userID int64, kind *Kind, id int64, readOnly bool) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		found, err := q.SetReadOnly(ctx, queries.SetReadOnlyParams{UserReadOnly: readOnly, ID: id, UserID: userID, Kind: kind.Name})
		if err == nil && found == 0 {
			err = ErrNoCollection
		}
		if err != nil || !readOnly {
			return err
		}
		return q.ForgetInvitationCalendar(ctx, queries.ForgetInvitationCalendarParams{UserID: userID, InvitationCalendar: sql.NullInt64{Int64: id, Valid: true}})
	})
}

// checkWritable returns ErrReadOnly if a collection can only be read.
func (s *Store) checkWritable(ctx context.Context, userID int64, kind *Kind, id int64) error {
	c, err := s.q.Collection(ctx, queries.CollectionParams{ID: id, UserID: userID, Kind: kind.Name})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNoCollection
	case err == nil && !c.Writable:
		return ErrReadOnly
	}
	return err
}

// Object is a stored object with everything that a change needs.
type Object struct {
	ID, CollectionID int64
	AccountID        int64 // 0 if it is from an address
	Path, ETag, Data string
	Writable         bool // see Collection
	Subscribed       bool // it is from an address, and not from the server
}

// Object returns one that lists show.
func (s *Store) Object(ctx context.Context, userID int64, kind *Kind, id int64) (o Object, err error) {
	// Not in a .sql file, see notIndexed.
	err = s.db.QueryRowContext(ctx, `SELECT o.id, o.collection_id, COALESCE(c.account_id, 0), o.path, o.etag, o.data, c.writable, c.subscribed FROM `+kind.Table+` i JOIN dav_objects o ON o.id = i.object_id
		JOIN collections c ON c.id = o.collection_id WHERE o.id = ? AND c.user_id = ?`, id, userID).
		Scan(&o.ID, &o.CollectionID, &o.AccountID, &o.Path, &o.ETag, &o.Data, &o.Writable, &o.Subscribed)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return o, err
}

// ObjectsByUID returns the ones with this UID that lists show, wherever they
// are on the server. Those that can be changed come first.
func (s *Store) ObjectsByUID(ctx context.Context, userID int64, kind *Kind, uid string) (out []Object, err error) {
	// Not in a .sql file, see notIndexed.
	rows, err := s.db.QueryContext(ctx, `SELECT o.id, o.collection_id, COALESCE(c.account_id, 0), o.path, o.etag, o.data, c.writable FROM dav_objects o
		JOIN `+kind.Table+` i ON i.object_id = o.id JOIN collections c ON c.id = o.collection_id
		WHERE o.uid = ? AND c.user_id = ? AND c.kind = ? AND NOT c.subscribed ORDER BY c.writable DESC, o.id`, uid, userID, kind.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o Object
		if err := rows.Scan(&o.ID, &o.CollectionID, &o.AccountID, &o.Path, &o.ETag, &o.Data, &o.Writable); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

type storedObject struct{ path, etag string }

// objects returns the paths and ETags in a collection by dav.PathKey.
func (s *Store) objects(ctx context.Context, collectionID int64) (map[string]storedObject, error) {
	rows, err := s.q.ObjectVersions(ctx, collectionID)
	if err != nil {
		return nil, err
	}
	out := map[string]storedObject{}
	for _, o := range rows {
		out[dav.PathKey(o.Path)] = storedObject{path: o.Path, etag: o.Etag}
	}
	return out, nil
}

// putObject stores what the server sent, readable or not. An unreadable object
// is not loaded again until its ETag changes.
func putObject(ctx context.Context, tx *sql.Tx, kind *Kind, collectionID int64, item dav.Item) error {
	uid, index, unreadable := kind.Read(item.Data)
	id, err := queries.New(tx).PutObject(ctx, queries.PutObjectParams{
		CollectionID: collectionID, Path: item.Path, Etag: item.ETag, UID: uid, Data: item.Data, Unreadable: unreadable != nil,
	})
	if err != nil {
		return err
	}
	if err := unlist(ctx, tx, kind, id); err != nil {
		return err
	}
	if unreadable != nil || index == nil {
		return nil
	}
	return index(ctx, tx, collectionID, id)
}

// unlist deletes what lists and searches know about an object.
func unlist(ctx context.Context, tx *sql.Tx, kind *Kind, id int64) error {
	for _, table := range append([]string{kind.Table}, kind.Others...) {
		// Not in a .sql file, see notIndexed.
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE object_id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

func deleteObject(ctx context.Context, tx *sql.Tx, collectionID int64, path string) error {
	return queries.New(tx).DeleteObject(ctx, queries.DeleteObjectParams{CollectionID: collectionID, Path: path})
}
