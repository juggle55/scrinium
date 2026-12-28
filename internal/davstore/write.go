package davstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"hash/fnv"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
)

var (
	// ErrReadOnly means that a collection can only be read, because the server or the
	// user wants it so.
	ErrReadOnly = errors.New("the collection is read-only")
	// ErrWrongUse means that a calendar is only for tasks, or only for events. Servers may
	// accept them all the same.
	ErrWrongUse = errors.New("the calendar cannot hold such an object")
	// ErrNoVersions means that the server sends no ETag, so that a change could
	// overwrite that of someone else.
	ErrNoVersions = errors.New("the server has no ETag for the object")
	// ErrStale means that the object is no longer as the user saw it. The copy
	// has the current version, or nothing if it was deleted.
	ErrStale = errors.New("the object was changed elsewhere")
	// ErrUnclear means that nobody knows whether a change of an object was
	// stored.
	ErrUnclear = errors.New("no answer to a change of an object")
	// ErrCollectionUnclear means the same for a collection.
	ErrCollectionUnclear = errors.New("no answer to a change of a collection")
	// ErrWrongName means that the user has not confirmed deleting a collection.
	ErrWrongName = errors.New("not the name of the collection")
	// ErrUndoTooLate means that a deleted object cannot be brought back.
	ErrUndoTooLate = errors.New("too late to undo")
)

// Editor changes objects and collections: first on the server, then in the
// copy.
type Editor struct {
	store *Store
	sync  *Syncer
	kind  *Kind // the one that is synced
	view  *Kind // the objects that it changes, usually the same
	trash *trash
	// by is who works with what belongs to someone else, or 0. See By.
	by int64
}

// NewEditor returns an Editor. It starts a sync after each change.
func NewEditor(store *Store, sync *Syncer, kind *Kind) *Editor {
	view := kind
	if kind.Of != nil {
		kind = kind.Of
	}
	return &Editor{store: store, sync: sync, kind: kind, view: view, trash: &trash{deleted: map[string]deletedObject{}}}
}

// By returns an Editor for someone who changes what others share with them. The methods still
// take the owner, but what is deleted can only be taken back by the one who has done it.
func (d *Editor) By(userID int64) *Editor {
	other := *d
	other.by = userID
	return &other
}

const (
	writeTimeout = 20 * time.Second
	lookTimeout  = 10 * time.Second // for looking at the result
)

// Session is the work for one request.
type Session struct {
	*Editor
	// Ctx does not end with the request: a change that has begun goes on even if
	// the browser leaves.
	Ctx    context.Context
	Client *dav.Client
	login
}

// Session logs in to the server of an account for a change. The account is that of a collection or an
// object, which the store has found for the user.
func (d *Editor) Session(ctx context.Context, accountID int64) (*Session, error) {
	l, err := d.store.login(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return &Session{d, context.WithoutCancel(ctx), l.server.Client(d.kind.Content), l}, nil
}

// changed tells the browsers, and looks for what else is new.
func (s *Session) changed() {
	s.sync.changed(s.userID, s.kind)
	s.sync.now(s.accountID, s.kind)
}

// Refresh starts a sync, if the copy is known to be behind.
func (d *Editor) Refresh(userID int64) { d.sync.Now(userID, d.kind) }

// Target returns a collection to write objects into.
func (d *Editor) Target(ctx context.Context, userID, id int64) (c Collection, err error) {
	c, err = d.collection(ctx, userID, id)
	if err == nil && d.view.Fits != nil && !d.view.Fits(c) {
		err = ErrWrongUse
	}
	return c, err
}

func (d *Editor) collection(ctx context.Context, userID, id int64) (c Collection, err error) {
	found, err := d.store.q.Collection(ctx, queries.CollectionParams{ID: id, UserID: userID, Kind: d.kind.Name})
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNoCollection
	}
	c = Collection{ID: found.ID, AccountID: found.AccountID, Path: found.Path, Name: found.Name, Writable: found.Writable, Events: found.Events, Tasks: found.Tasks}
	if err == nil && !c.Writable {
		return c, ErrReadOnly
	}
	return c, err
}

// --- objects ---------------------------------------------------------------------

// Open loads an object for a change and makes sure that it is the version which
// the user saw. If not, the error is ErrStale.
func (d *Editor) Open(ctx context.Context, userID, id int64, etag string) (*Session, Object, error) {
	o, err := d.store.Object(ctx, userID, d.view, id)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, o, ErrStale
	case err != nil:
		return nil, o, err
	case !o.Writable:
		return nil, o, ErrReadOnly
	case o.ETag == "":
		return nil, o, ErrNoVersions
	case !dav.SameETag(etag, o.ETag):
		return nil, o, ErrStale
	}
	s, err := d.Session(ctx, o.AccountID)
	return s, o, err
}

// NewUID returns the UID of a new object.
func NewUID() string { return strings.ToLower(rand.Text()) + "@scrinium" }

// Create stores a new object and returns its id.
func (s *Session) Create(to Collection, text string) (id int64, err error) {
	uid, _, _ := s.kind.Read(text)
	return s.CreateAgain(to, uid, text)
}

// CreateAgain does the same for an object with a UID from elsewhere, which may
// have been here before.
func (s *Session) CreateAgain(to Collection, uid, text string) (id int64, err error) {
	path, err := s.putNew(to, uid, text)
	if err != nil {
		return 0, err
	}
	return s.saved(to.ID, path, text)
}

// putNew stores a new object at a path that depends on its UID: RustiCal 0.20.3
// remembers deleted events, and takes their UID only at the same path again. If
// it was not Scrinium that had stored it, that is usually the UID itself.
func (s *Session) putNew(to Collection, uid, text string) (path string, err error) {
	if uid == "" {
		path = dav.NewPath(to.Path, s.kind.Ending)
		return path, s.put(to.ID, path, text, "")
	}
	collection := strings.TrimSuffix(to.Path, "/") + "/"
	sum := sha256.Sum256([]byte(uid))
	path = collection + hex.EncodeToString(sum[:16]) + s.kind.Ending
	if err = s.put(to.ID, path, text, ""); !dav.HasStatus(err, http.StatusConflict) || len(uid) > 200 || strings.ContainsAny(uid, "/\\") || strings.HasPrefix(uid, ".") {
		return path, err
	}
	usual := collection + url.PathEscape(uid) + s.kind.Ending
	if s.put(to.ID, usual, text, "") != nil {
		return path, err
	}
	return usual, nil
}

// Replace stores another version of an object.
func (s *Session) Replace(o Object, text string) error {
	if err := s.put(o.CollectionID, o.Path, text, o.ETag); err != nil {
		return s.explain(err, o)
	}
	_, err := s.saved(o.CollectionID, o.Path, text)
	return err
}

// Remove deletes an object.
func (s *Session) Remove(o Object) error {
	if err := s.remove(o.CollectionID, o.Path, o.ETag); err != nil {
		return s.explain(err, o)
	}
	defer s.changed()
	return s.forget(o)
}

// Move creates the object in another collection, and then deletes the old one.
// If something breaks in between, it exists twice instead of nowhere. Both are in the same account.
func (s *Session) Move(o Object, to Collection, text string) (id int64, twice bool, err error) {
	if to.AccountID != o.AccountID {
		return 0, false, ErrOtherAccount
	}
	if err := s.isCurrent(o); err != nil {
		return 0, false, err
	}
	uid, _, _ := s.kind.Read(text)
	path, err := s.putNew(to, uid, text)
	if err != nil {
		return 0, false, err
	}
	removed := s.remove(o.CollectionID, o.Path, o.ETag)
	if removed == nil {
		removed = s.forget(o)
	}
	id, err = s.saved(to.ID, path, text)
	return id, removed != nil, err
}

// Split stores a new object, and then another version of the old one, from which
// the new one has a part. Without that version, the old one is deleted. If the
// second step fails, the new object is deleted again. twice means that this did
// not work, or that nobody knows whether the second step did: a part exists
// twice, instead of nowhere.
func (s *Session) Split(o Object, to Collection, added, left string) (id int64, twice bool, err error) {
	if to.AccountID != o.AccountID {
		return 0, false, ErrOtherAccount
	}
	if err := s.isCurrent(o); err != nil {
		return 0, false, err
	}
	path := dav.NewPath(to.Path, s.kind.Ending)
	if err := s.put(to.ID, path, added, ""); err != nil {
		return 0, false, err
	}
	if left == "" {
		err = s.Remove(o)
	} else {
		err = s.Replace(o, left)
	}
	if err != nil && !errors.Is(err, ErrUnclear) && s.takeBack(to.ID, path) == nil {
		return 0, false, err
	}
	id, saved := s.saved(to.ID, path, added)
	return id, err != nil, saved
}

// takeBack deletes an object that was stored a moment ago.
func (s *Session) takeBack(collectionID int64, path string) error {
	ctx, cancel := context.WithTimeout(s.Ctx, lookTimeout)
	defer cancel()
	_, etag, err := s.Client.Get(ctx, path)
	if err == nil {
		err = s.remove(collectionID, path, etag)
	}
	if err != nil && !dav.IsGone(err) {
		return err
	}
	// A sync may have found it meanwhile. If this fails, the next one notices that it is gone.
	defer s.changed()
	if err := s.forget(Object{CollectionID: collectionID, Path: path}); err != nil {
		slog.Warn("cannot remove an object from the copy that was taken back", "err", err)
	}
	return nil
}

// isCurrent returns ErrStale if the server has another version of an object.
func (s *Session) isCurrent(o Object) error {
	ctx, cancel := context.WithTimeout(s.Ctx, lookTimeout)
	defer cancel()
	_, etag, err := s.Client.Get(ctx, o.Path)
	if dav.IsGone(err) || err == nil && !dav.SameETag(etag, o.ETag) {
		if err := s.reload(o); err != nil {
			return err
		}
		return ErrStale
	}
	return err
}

// explain brings the copy up to date after a refused precondition.
func (s *Session) explain(err error, o Object) error {
	if !dav.HasStatus(err, http.StatusPreconditionFailed) {
		return err
	}
	if err := s.reload(o); err != nil {
		return err
	}
	return ErrStale
}

// reload brings the copy of one object up to date.
func (s *Session) reload(o Object) error {
	ctx, cancel := context.WithTimeout(s.Ctx, lookTimeout)
	defer cancel()
	data, etag, err := s.Client.Get(ctx, o.Path)
	if err != nil && !dav.IsGone(err) {
		return err
	}
	wasGone := err != nil
	err = s.store.write(ctx, s.login, func(tx *sql.Tx) error {
		if wasGone {
			return deleteObject(ctx, tx, o.CollectionID, o.Path)
		}
		return putObject(ctx, tx, s.kind, o.CollectionID, dav.Item{Path: o.Path, ETag: etag, Data: string(data)})
	})
	s.changed()
	return err
}

// forget removes an object from the copy.
func (s *Session) forget(o Object) error {
	return s.store.write(s.Ctx, s.login, func(tx *sql.Tx) error { return deleteObject(s.Ctx, tx, o.CollectionID, o.Path) })
}

// oneAtATime waits until no other request changes an object, or one of the few others with the same
// lock. RustiCal 0.20.3 compares the version and stores the object in two steps, so that it accepts
// two changes of the same version if they arrive together, and one of them would be lost.
func (s *Session) oneAtATime(path string) (done func()) {
	h := fnv.New32a()
	h.Write([]byte(path)) //nolint:errcheck // a hash has no errors
	lock := &s.store.writing[h.Sum32()%uint32(len(s.store.writing))]
	lock.Lock()
	return lock.Unlock
}

// put stores an object. Without an answer, it looks whether the object has
// arrived. Only here and in remove does something in a collection change, so both
// ask whether that is allowed, right before: the user may have made the collection
// read-only since the change has begun, and an import can take long.
func (s *Session) put(collectionID int64, path, text, ifMatch string) error {
	if err := s.store.checkWritable(s.Ctx, s.userID, s.kind, collectionID); err != nil {
		return err
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n") // XML answers lose it
	defer s.oneAtATime(path)()
	ctx, cancel := context.WithTimeout(s.Ctx, writeTimeout)
	defer cancel()
	_, err := s.Client.Put(ctx, path, s.kind.ContentType, []byte(text), ifMatch)
	s.sync.edited(s.accountID, s.kind)
	if !unclear(err) {
		return err
	}
	return s.look(path, err, func(data string) bool { return s.kind.Stamp(data) == s.kind.Stamp(text) })
}

// remove deletes an object, and treats a missing one as deleted.
func (s *Session) remove(collectionID int64, path, ifMatch string) error {
	if err := s.store.checkWritable(s.Ctx, s.userID, s.kind, collectionID); err != nil {
		return err
	}
	defer s.oneAtATime(path)()
	ctx, cancel := context.WithTimeout(s.Ctx, writeTimeout)
	defer cancel()
	err := s.Client.Delete(ctx, path, ifMatch)
	s.sync.edited(s.accountID, s.kind)
	switch {
	case dav.IsGone(err):
		return nil
	case !unclear(err):
		return err
	}
	if err := s.look(path, err, func(string) bool { return false }); !errors.Is(err, errNothingThere) {
		return err
	}
	return nil
}

// errNothingThere is the failure of a request after which an object does not
// exist.
var errNothingThere = errors.New("the object does not exist")

// look finds out what became of a request that failed with err.
func (s *Session) look(path string, err error, arrived func(data string) bool) error {
	ctx, cancel := context.WithTimeout(s.Ctx, lookTimeout)
	defer cancel()
	data, _, lookErr := s.Client.Get(ctx, path)
	switch {
	case dav.IsGone(lookErr):
		return errors.Join(err, errNothingThere)
	case lookErr != nil:
		return ErrUnclear
	case arrived(string(data)):
		return nil
	}
	return err
}

// unclear reports whether the server may have done what it was asked for,
// although the request failed.
func unclear(err error) bool {
	var failed *dav.Error
	if !errors.As(err, &failed) {
		return false
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return false // it never heard of it
	}
	return failed.Kind == dav.Unreachable || failed.Kind == dav.TooLarge || failed.Status >= 500
}

// saved loads an object after a change, because servers store it in a different
// form than it was sent.
func (s *Session) saved(collectionID int64, path, text string) (id int64, err error) {
	defer s.changed()
	ctx, cancel := context.WithTimeout(s.Ctx, lookTimeout)
	defer cancel()
	item := dav.Item{Path: path, Data: text} // without an ETag, the next sync loads it
	if data, etag, err := s.Client.Get(ctx, path); err == nil {
		item.Data, item.ETag = string(data), etag
	}
	ctx = s.Ctx // what was stored must be known, however long the server took
	err = s.store.write(ctx, s.login, func(tx *sql.Tx) error {
		if err := putObject(ctx, tx, s.kind, collectionID, item); err != nil {
			return err
		}
		id, err = queries.New(tx).ObjectID(ctx, queries.ObjectIDParams{CollectionID: collectionID, Path: path})
		return err
	})
	return id, err
}

// --- collections -------------------------------------------------------------------

// changeCollections runs change and loads the list of collections again. If the
// result is unclear, change has worked if the collection at path exists or not,
// as it says. Without a path, there is no way to know.
func (d *Editor) changeCollections(ctx context.Context, accountID int64, change func(context.Context, *Session, []string) (path string, exists bool, err error)) error {
	s, err := d.Session(ctx, accountID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(s.Ctx, writeTimeout)
	defer cancel()
	homes, err := s.Client.Homes(ctx, s.kind.Content)
	if err != nil {
		return err
	}
	if len(homes) == 0 {
		return ErrNoCollection
	}
	path, wanted, failed := change(ctx, s, homes)
	s.sync.edited(s.accountID, s.kind)
	if failed != nil && !unclear(failed) {
		return failed
	}
	defer s.changed()

	ctx, cancel = context.WithTimeout(s.Ctx, lookTimeout)
	defer cancel()
	list, err := s.Client.Collections(ctx, s.kind.Content, homes)
	if err != nil {
		if failed != nil {
			return ErrCollectionUnclear
		}
		return nil // the next sync tries again
	}
	if failed != nil {
		if path == "" {
			return ErrCollectionUnclear
		}
		exists := false
		for _, c := range list {
			exists = exists || samePath(c.Path, path)
		}
		if exists != wanted {
			return failed
		}
	}
	return s.store.write(ctx, s.login, func(tx *sql.Tx) error {
		_, err := replaceCollections(ctx, tx, s.login, s.kind, list)
		return err
	})
}

// MaxCollectionName is the longest name in characters.
const MaxCollectionName = 100

// CleanName returns the name of a new or renamed collection, if it can have it.
func CleanName(name string) (clean string, ok bool) {
	clean = strings.TrimSpace(name)
	return clean, clean != "" && utf8.RuneCountInString(clean) <= MaxCollectionName && utf8.ValidString(clean) && !strings.ContainsFunc(clean, unicode.IsControl)
}

// CreateCollection runs create with an unused path where the account has its own.
// The id is 0 if the server does not list the new collection yet.
func (d *Editor) CreateCollection(ctx context.Context, accountID int64, create func(ctx context.Context, client *dav.Client, path string) error) (id int64, err error) {
	var path string
	if err := d.changeCollections(ctx, accountID, func(ctx context.Context, s *Session, homes []string) (string, bool, error) {
		path = dav.NewPath(homes[0], "/")
		return path, true, create(ctx, s.Client, path)
	}); err != nil {
		return 0, err
	}
	list, err := d.store.collections(ctx, accountID, d.kind)
	for _, c := range list {
		if samePath(c.Path, path) {
			id = c.ID
		}
	}
	return id, err
}

func samePath(a, b string) bool {
	return strings.TrimSuffix(dav.PathKey(a), "/") == strings.TrimSuffix(dav.PathKey(b), "/")
}

// ChangeCollection changes the name or the colour. Nil stays as it is.
func (d *Editor) ChangeCollection(ctx context.Context, userID, id int64, name, color *string) error {
	t, err := d.collection(ctx, userID, id)
	if err != nil {
		return err
	}
	return d.changeCollections(ctx, t.AccountID, func(ctx context.Context, s *Session, _ []string) (string, bool, error) {
		return "", false, s.Client.SetLook(ctx, t.Path, name, color)
	})
}

// DeleteCollection removes a collection with everything in it. The name has to
// be right, because this cannot be undone. If not, the error is ErrWrongName.
func (d *Editor) DeleteCollection(ctx context.Context, userID, id int64, name string) error {
	t, err := d.collection(ctx, userID, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(name) != t.Name {
		return ErrWrongName
	}
	return d.changeCollections(ctx, t.AccountID, func(ctx context.Context, s *Session, _ []string) (string, bool, error) {
		err := s.Client.DeleteCollection(ctx, t.Path)
		if dav.IsGone(err) {
			err = nil
		}
		return t.Path, false, err
	})
}
