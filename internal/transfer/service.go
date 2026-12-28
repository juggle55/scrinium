package transfer

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// keep is how long a file waits, and how long an import can be undone. All of
// it is only in memory.
const keep = time.Hour

// State says what is going on with an import.
type State string

const (
	Ready   State = "ready"   // read, waits for the user
	Running State = "running" // storing
	Stopped State = "stopped" // ended before it was complete, can go on
	Done    State = "done"
	Undoing State = "undoing"
	Undone  State = "undone"
)

// SourceKind says what a file has.
type SourceKind string

const (
	Events   SourceKind = "events"
	Contacts SourceKind = "contacts"
	Tasks    SourceKind = "tasks"
)

// Source is what goes into one calendar or address book.
type Source struct {
	Name     string     `json:"name"` // may be empty
	Color    string     `json:"color"`
	Kind     SourceKind `json:"kind"`
	Entries  int        `json:"entries"`
	Problems int        `json:"problems"`
	Others   int        `json:"others"` // tasks and the like, which are left out
	// Columns of a table that Scrinium does not know, and leaves out.
	Columns []string `json:"columns"`
}

// Import is what the user sees of one.
type Import struct {
	ID      string   `json:"id"`
	State   State    `json:"state"`
	Sources []Source `json:"sources"`
	// Problems are the first ones of all files, ProblemCount is how many there
	// are.
	Problems     []contentline.Problem `json:"problems"`
	ProblemCount int                   `json:"problemCount"`
	Total        int                   `json:"total"` // to store, or to undo
	Finished     int                   `json:"finished"`
	Added        int                   `json:"added"`
	Replaced     int                   `json:"replaced"`
	// Refused are the first entries that could not be stored.
	Refused      []contentline.Problem `json:"refused"`
	RefusedCount int                   `json:"refusedCount"`
	// Kept could not be undone, because they have changed since.
	Kept int `json:"kept"`
	// Error is why it ended early. It is missing if the user has stopped it.
	Error   phrase.Text `json:"error,omitempty"`
	CanUndo bool        `json:"canUndo"`
}

// Start is what to import.
type Start struct {
	Targets []Target `json:"targets"` // in the order of the sources
	// Replace is for those that are different from what is there.
	Replace bool `json:"replace"`
}

type kindTools struct {
	editor *davstore.Editor
	create func(ctx context.Context, t Target) (int64, error)
}

// Service has at most one import for each user.
type Service struct {
	store *davstore.Store
	hub   *events.Hub
	kinds map[*davstore.Kind]kindTools
	// Waits are the pauses before trying again if the server does not answer. A
	// field for the tests.
	Waits []time.Duration
	// SyncEvery is how long the sync has to wait at most. Radicale needs longer
	// for each entry the more a calendar has: thousands take many minutes.
	SyncEvery time.Duration

	ctx  context.Context
	stop context.CancelFunc
	done sync.WaitGroup

	mu   sync.Mutex
	jobs map[int64]*job
}

// NewService returns a Service. It has to be closed before the sync and the
// database.
func NewService(store *davstore.Store, syncer *davstore.Syncer, hub *events.Hub, cals *calendar.Editor, tasks *calendar.TaskEditor, books *contacts.Editor) *Service {
	ctx, stop := context.WithCancel(context.Background())
	return &Service{store: store, hub: hub, ctx: ctx, stop: stop, jobs: map[int64]*job{}, Waits: []time.Duration{time.Second, 5 * time.Second, 15 * time.Second}, SyncEvery: 3 * time.Minute,
		kinds: map[*davstore.Kind]kindTools{
			calendar.Kind: {davstore.NewEditor(store, syncer, calendar.Kind), func(ctx context.Context, t Target) (int64, error) {
				return cals.CreateCalendar(ctx, calendar.NewCalendar{AccountID: t.AccountID, Name: t.NewName, Color: t.Color})
			}},
			calendar.TaskKind: {davstore.NewEditor(store, syncer, calendar.TaskKind), func(ctx context.Context, t Target) (int64, error) {
				return tasks.CreateList(ctx, calendar.NewCalendar{AccountID: t.AccountID, Name: t.NewName, Color: t.Color})
			}},
			contacts.Kind: {davstore.NewEditor(store, syncer, contacts.Kind), func(ctx context.Context, t Target) (int64, error) {
				return books.CreateAddressBook(ctx, t.AccountID, t.NewName)
			}},
		}}
}

// Close stops all imports and waits for them. What is stored stays.
func (s *Service) Close() {
	s.stop()
	s.mu.Lock()
	for _, j := range s.jobs {
		j.expire.Stop()
	}
	s.mu.Unlock()
	s.done.Wait()
}

// job is an import. The lock of the Service guards view, what else changes only
// does so while no goroutine works on it.
type job struct {
	view    Import
	sources []source
	changes []change
	made    []davstore.Collection // new collections, with their kinds
	kinds   []*davstore.Kind
	cancel  context.CancelFunc
	expire  *time.Timer
	told    time.Time
}

// change is what Undo needs.
type change struct {
	kind       *davstore.Kind
	collection davstore.Collection
	path, etag string
	before     string // empty if it is new
	print      contentline.Print
}

func (j *job) busy() bool { return j.view.State == Running || j.view.State == Undoing }

// Owner returns whose import has this id.
func (s *Service) Owner(id string) (userID int64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for userID, j := range s.jobs {
		if j.view.ID == id {
			return userID, true
		}
	}
	return 0, false
}

// Current returns the import of a user, or nil.
func (s *Service) Current(userID int64) *Import {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[userID]
	if j == nil {
		return nil
	}
	view := j.view
	view.CanUndo = !j.busy() && len(j.changes)+len(j.made) > 0
	return &view
}

// Read takes files apart and keeps them for a while. They replace those of an
// earlier import.
func (s *Service) Read(userID int64, files []Upload) (*Import, error) {
	if err := s.idle(userID); err != nil {
		return nil, err
	}
	var sources []source
	if err := contain.Panics(func() (err error) { sources, err = read(files, time.Now()); return err }); err != nil {
		return nil, err
	}
	j := &job{sources: sources, view: Import{ID: rand.Text(), State: Ready, Sources: []Source{}, Problems: []contentline.Problem{}, Refused: []contentline.Problem{}}}
	for _, src := range sources {
		kind := Contacts
		switch src.kind {
		case calendar.Kind:
			kind = Events
		case calendar.TaskKind:
			kind = Tasks
		}
		view := Source{Name: src.Name, Color: src.Color, Kind: kind, Entries: len(src.Entries), Problems: len(src.Problems), Others: src.Others, Columns: src.columns}
		if view.Columns == nil {
			view.Columns = []string{}
		}
		j.view.Sources = append(j.view.Sources, view)
		j.view.ProblemCount += len(src.Problems)
		j.view.Problems = append(j.view.Problems, src.Problems[:min(len(src.Problems), maxProblems-len(j.view.Problems))]...)
	}
	s.mu.Lock()
	old := s.jobs[userID]
	if old != nil && old.busy() {
		s.mu.Unlock()
		return nil, invalid.New(phrase.ImportBusy.Say())
	}
	if old != nil {
		old.expire.Stop()
	}
	j.expire = time.AfterFunc(keep, func() { s.forget(userID, j) })
	s.jobs[userID] = j
	s.mu.Unlock()
	s.tell(userID)
	return s.Current(userID), nil
}

func (s *Service) idle(userID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[userID]; j != nil && j.busy() {
		return invalid.New(phrase.ImportBusy.Say())
	}
	return nil
}

func (s *Service) forget(userID int64, j *job) {
	s.mu.Lock()
	gone := s.jobs[userID] == j && !j.busy()
	if gone {
		delete(s.jobs, userID)
	}
	s.mu.Unlock()
	if gone {
		s.tell(userID)
	}
}

// Forget drops the import of a user who was deleted. One that is running ends after
// the current entry.
func (s *Service) Forget(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[userID]; j != nil {
		if j.busy() {
			j.cancel()
		}
		j.expire.Stop()
		delete(s.jobs, userID)
	}
}

func (s *Service) tell(userID int64) {
	s.hub.Publish(userID, events.Event{Type: events.TypeImportChanged})
}

// find returns the job with this id if nothing is running.
func (s *Service) find(userID int64, id string, states ...State) (*job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[userID]
	if j == nil || j.view.ID != id {
		return nil, invalid.New(phrase.ImportGone.Say())
	}
	if j.busy() {
		return nil, invalid.New(phrase.ImportBusy.Say())
	}
	for _, state := range states {
		if j.view.State == state {
			return j, nil
		}
	}
	return nil, invalid.New(phrase.ImportGone.Say())
}

// Preview says what an import would do, for each source.
func (s *Service) Preview(ctx context.Context, userID int64, id string, targets []Target) ([]Preview, error) {
	j, err := s.find(userID, id, Ready, Stopped)
	if err != nil {
		return nil, err
	}
	previews, _, err := s.plan(ctx, userID, j.sources, targets)
	return previews, err
}

// Start stores the entries in the background.
func (s *Service) Start(ctx context.Context, userID int64, id string, start Start) (*Import, error) {
	j, err := s.find(userID, id, Ready, Stopped)
	if err != nil {
		return nil, err
	}
	somewhere := false
	for _, t := range start.Targets {
		somewhere = somewhere || !t.nowhere()
	}
	if !somewhere {
		return nil, invalid.New(phrase.ImportNoTarget.Say())
	}
	if _, _, err := s.plan(ctx, userID, j.sources, start.Targets); err != nil {
		return nil, err // before anything is created
	}
	return s.run(userID, j, Running, func(ctx context.Context) error { return s.save(ctx, userID, j, start) })
}

// Undo deletes what an import has added, and brings back what it has replaced.
func (s *Service) Undo(userID int64, id string) (*Import, error) {
	j, err := s.find(userID, id, Stopped, Done, Undone)
	if err != nil {
		return nil, err
	}
	if len(j.changes)+len(j.made) == 0 {
		return nil, invalid.New(phrase.ImportGone.Say())
	}
	return s.run(userID, j, Undoing, func(ctx context.Context) error { return s.undo(ctx, userID, j) })
}

// Stop ends what is running after the current entry. An import that does not run
// is forgotten.
func (s *Service) Stop(userID int64, id string) error {
	s.mu.Lock()
	j := s.jobs[userID]
	if j == nil || j.view.ID != id {
		s.mu.Unlock()
		return nil
	}
	if j.busy() {
		j.cancel()
		s.mu.Unlock()
		return nil
	}
	j.expire.Stop()
	delete(s.jobs, userID)
	s.mu.Unlock()
	s.tell(userID)
	return nil
}

// run works in the background. state is the one while it does.
func (s *Service) run(userID int64, j *job, state State, work func(ctx context.Context) error) (*Import, error) {
	s.mu.Lock()
	if s.jobs[userID] != j || j.busy() || s.ctx.Err() != nil {
		s.mu.Unlock()
		return nil, invalid.New(phrase.ImportBusy.Say())
	}
	ctx, cancel := context.WithCancel(s.ctx)
	j.cancel = cancel
	j.view.State, j.view.Error, j.view.Total, j.view.Finished, j.view.Kept = state, nil, 0, 0, 0
	j.view.Refused, j.view.RefusedCount = []contentline.Problem{}, 0
	if state == Running {
		j.view.Added, j.view.Replaced = 0, 0
	}
	j.expire.Stop()
	s.done.Go(func() {
		defer cancel()
		err := contain.Panics(func() error { return work(ctx) })
		s.update(userID, j, true, func(v *Import) {
			end := Done
			if state == Undoing {
				end = Undone
			}
			if err != nil {
				if state == Running {
					end = Stopped
				} else {
					end = Done // the rest can still be undone
				}
				if !errors.Is(err, errStopped) {
					v.Error = reason(err, phrase.InternalError)
				}
			}
			v.State = end
		})
		if err == nil {
			j.sources = nil // it can be large
		}
		s.mu.Lock()
		j.expire.Reset(keep)
		s.mu.Unlock()
	})
	s.mu.Unlock()
	s.tell(userID)
	return s.Current(userID), nil
}

// update changes what the user sees, and tells the browsers now and then.
func (s *Service) update(userID int64, j *job, tell bool, change func(v *Import)) {
	s.mu.Lock()
	change(&j.view)
	if tell = tell || time.Since(j.told) > 500*time.Millisecond; tell {
		j.told = time.Now()
	}
	s.mu.Unlock()
	if tell {
		s.tell(userID)
	}
}

// --- storing -------------------------------------------------------------------------

const (
	flushEvery = 100
	// maxFailures errors of the server in a row are not the fault of single
	// entries.
	maxFailures = 25
)

func (s *Service) save(ctx context.Context, userID int64, j *job, start Start) error {
	targets := append([]Target(nil), start.Targets...)
	for i, t := range targets {
		if t.CollectionID != 0 || t.nowhere() || len(j.sources[i].Entries) == 0 {
			continue
		}
		if ctx.Err() != nil {
			return errStopped
		}
		tools := s.kinds[j.sources[i].kind]
		id, err := tools.create(ctx, t)
		if err != nil {
			return err
		}
		collection, err := tools.editor.Target(ctx, userID, id)
		if err != nil {
			return err
		}
		// Two sources can go into the same new one.
		for k := i; k < len(targets); k++ {
			if targets[k].NewName == t.NewName && targets[k].AccountID == t.AccountID && targets[k].CollectionID == 0 && j.sources[k].kind == j.sources[i].kind {
				targets[k].CollectionID = id
			}
		}
		s.mu.Lock()
		j.made, j.kinds = append(j.made, collection), append(j.kinds, j.sources[i].kind)
		s.mu.Unlock()
	}
	// Again, because things may have changed since the user has looked.
	_, steps, err := s.plan(ctx, userID, j.sources, targets)
	if err != nil {
		return err
	}
	total := 0
	for i := range steps {
		if !start.Replace {
			n := 0
			for _, st := range steps[i] {
				if st.known == nil {
					steps[i][n] = st
					n++
				}
			}
			steps[i] = steps[i][:n]
		}
		total += len(steps[i])
	}
	s.update(userID, j, true, func(v *Import) { v.Total = total })
	for i := range steps {
		if len(steps[i]) == 0 {
			continue
		}
		if err := s.storeInto(ctx, userID, j, j.sources[i].kind, targets[i].CollectionID, steps[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) storeInto(ctx context.Context, userID int64, j *job, kind *davstore.Kind, id int64, steps []step) (err error) {
	editor := s.kinds[kind].editor
	to, err := editor.Target(ctx, userID, id)
	if err != nil {
		return named(err, kind)
	}
	bulk, err := editor.Bulk(ctx, to.AccountID)
	if err != nil {
		return err
	}
	defer bulk.Close()
	flushed, failures, synced := len(j.changes), 0, time.Now()
	flush := func() error {
		var paths []string
		for _, c := range j.changes[flushed:] {
			paths = append(paths, c.path)
		}
		etags, err := bulk.Flush(to, paths)
		s.mu.Lock()
		for i := flushed; i < len(j.changes); i++ {
			j.changes[i].etag = etags[j.changes[i].path]
		}
		s.mu.Unlock()
		if len(paths) > 0 {
			bulk.Changed()
		}
		flushed = len(j.changes)
		return err
	}
	defer func() {
		if flushErr := flush(); err == nil {
			err = flushErr
		}
	}()
	for _, st := range steps {
		if len(j.changes)-flushed >= flushEvery {
			if err := flush(); err != nil {
				return err
			}
			if time.Since(synced) > s.SyncEvery {
				bulk.LetSync(ctx, time.Minute)
				synced = time.Now()
			}
		}
		c := change{kind: kind, collection: to, print: st.entry.Print}
		present := false
		err := s.patiently(ctx, func() (err error) {
			if st.known != nil {
				if c.before, err = s.store.Data(ctx, userID, st.known.ID); err != nil {
					return err
				}
				if c.before == "" || st.known.ETag == "" {
					return davstore.ErrStale
				}
				c.path = st.known.Path
				c.print, _ = printOf(kind, st.text)
				return bulk.Replace(to, c.path, st.known.ETag, st.text)
			}
			c.path, err = bulk.Add(to, st.entry.UID, st.text)
			if davstore.IsTaken(err) {
				// It may be from a moment ago, and the copy does not know it yet.
				if data, _, lookErr := bulk.Get(c.path); lookErr == nil {
					is, ok := printOf(kind, data)
					present = ok && is == st.entry.Print
				}
				if present {
					return nil
				}
			}
			return err
		})
		if errors.Is(err, errStopped) || ends(err) {
			return named(err, kind)
		}
		if err == nil {
			failures = 0
			if !present {
				s.mu.Lock()
				j.changes = append(j.changes, c)
				s.mu.Unlock()
			}
		} else if broken(err) {
			if failures++; failures >= maxFailures {
				return invalid.New(phrase.ImportManyFails.Say())
			}
		}
		s.update(userID, j, false, func(v *Import) {
			v.Finished++
			switch {
			case err != nil:
				if v.RefusedCount++; len(v.Refused) < maxProblems {
					// A new list: Current has given away the old one.
					v.Refused = append(v.Refused[:len(v.Refused):len(v.Refused)], contentline.Problem{Title: st.entry.Title, Reason: reason(err, phrase.InternalError)})
				}
			case present:
			case st.known != nil:
				v.Replaced++
			default:
				v.Added++
			}
		})
	}
	return nil
}

// patiently tries again while the server cannot be reached.
func (s *Service) patiently(ctx context.Context, try func() error) error {
	for n := 0; ; n++ {
		if ctx.Err() != nil {
			return errStopped
		}
		err := try()
		if !unreachable(err) || n == len(s.Waits) {
			return err
		}
		select {
		case <-ctx.Done():
			return errStopped
		case <-time.After(s.Waits[n]):
		}
	}
}

func unreachable(err error) bool {
	var failed *dav.Error
	return errors.Is(err, davstore.ErrUnclear) || errors.As(err, &failed) && failed.Kind == dav.Unreachable
}

// broken reports whether the server has failed, instead of refusing something.
func broken(err error) bool {
	var failed *dav.Error
	return errors.As(err, &failed) && failed.Status >= 500
}

// ends reports whether an error concerns all entries, not only one.
func ends(err error) bool {
	var failed *dav.Error
	if errors.As(err, &failed) {
		return failed.Kind != dav.Status && failed.Kind != dav.TooLarge
	}
	for _, all := range []error{davstore.ErrChanged, davstore.ErrNoLogin, davstore.ErrPasswordNeeded, accounts.ErrNoBuiltin, davstore.ErrUnclear, davstore.ErrReadOnly, context.Canceled} {
		if errors.Is(err, all) {
			return true
		}
	}
	return false
}

// ReadOnly says that a collection can only be read.
func ReadOnly(kind *davstore.Kind) phrase.Text {
	if kind == contacts.Kind {
		return phrase.AddressBookReadOnly.Say()
	}
	return phrase.CalendarReadOnly.Say()
}

// named puts the right word for a read-only collection into err.
func named(err error, kind *davstore.Kind) error {
	if errors.Is(err, davstore.ErrReadOnly) {
		return invalid.New(ReadOnly(kind))
	}
	return err
}

// reason says why something failed.
func reason(err error, otherwise phrase.Phrase) phrase.Text {
	var wrong *invalid.Error
	var failed *dav.Error
	switch {
	case err == nil:
		return otherwise.Say()
	case errors.As(err, &wrong):
		return wrong.Reason
	case davstore.IsTaken(err), davstore.IsOutdated(err), errors.Is(err, davstore.ErrStale):
		return phrase.ImportChanged.Say()
	case errors.As(err, &failed) && failed.Kind == dav.Status:
		return phrase.ImportRefused.Say(strconv.Itoa(failed.Status))
	case errors.As(err, &failed):
		return failed.Message
	case errors.Is(err, davstore.ErrUnclear):
		return phrase.ImportNoAnswer.Say()
	case errors.Is(err, davstore.ErrNoCollection):
		return phrase.ImportNoTarget.Say()
	case errors.Is(err, davstore.ErrChanged), errors.Is(err, davstore.ErrNoLogin), errors.Is(err, davstore.ErrPasswordNeeded):
		return phrase.EnterCalendarLogin.Say()
	}
	slog.Error("import failed", "err", err)
	return phrase.InternalError.Say()
}

// --- undoing -------------------------------------------------------------------------

func (s *Service) undo(ctx context.Context, userID int64, j *job) error {
	s.update(userID, j, true, func(v *Import) { v.Total = len(j.changes) })
	type place struct {
		kind    *davstore.Kind
		account int64
	}
	bulks := map[place]*davstore.Bulk{}
	open := func(kind *davstore.Kind, in davstore.Collection) (*davstore.Bulk, error) {
		at := place{kind, in.AccountID}
		if bulks[at] == nil {
			b, err := s.kinds[kind].editor.Bulk(ctx, in.AccountID)
			if err != nil {
				return nil, err
			}
			bulks[at] = b
		}
		return bulks[at], nil
	}
	defer func() {
		for _, b := range bulks {
			b.Changed()
			b.Close()
		}
	}()
	// The last ones first, and each of them is forgotten when it is done: what is
	// left can be tried again.
	for len(j.changes) > 0 {
		c := j.changes[len(j.changes)-1]
		bulk, err := open(c.kind, c.collection)
		if err != nil {
			return err
		}
		err = s.patiently(ctx, func() error { return s.takeBack(bulk, c) })
		if errors.Is(err, errStopped) || ends(err) {
			return named(err, c.kind)
		}
		s.mu.Lock()
		j.changes = j.changes[:len(j.changes)-1]
		s.mu.Unlock()
		s.update(userID, j, false, func(v *Import) {
			if v.Finished++; err != nil {
				v.Kept++
			}
		})
	}
	for len(j.made) > 0 {
		last := len(j.made) - 1
		bulk, err := open(j.kinds[last], j.made[last])
		if err != nil {
			return err
		}
		if err := bulk.RemoveIfEmpty(ctx, j.made[last]); err != nil && !errors.Is(err, davstore.ErrNoCollection) && !errors.Is(err, davstore.ErrWrongName) {
			return named(err, j.kinds[last])
		}
		s.mu.Lock()
		j.made = j.made[:last]
		s.mu.Unlock()
	}
	return nil
}

func (s *Service) takeBack(bulk *davstore.Bulk, c change) error {
	if c.etag == "" { // it was stored, but the connection broke before it was loaded
		data, etag, err := bulk.Get(c.path)
		if dav.IsGone(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if is, ok := printOf(c.kind, data); !ok || is != c.print || etag == "" {
			return davstore.ErrStale
		}
		c.etag = etag
	}
	if c.before != "" {
		if err := bulk.Replace(c.collection, c.path, c.etag, c.before); err != nil {
			return err
		}
		_, err := bulk.Flush(c.collection, []string{c.path})
		return err
	}
	if err := bulk.Remove(c.collection, c.path, c.etag); err != nil {
		return err
	}
	return bulk.Forget(c.collection.ID, []string{c.path})
}
