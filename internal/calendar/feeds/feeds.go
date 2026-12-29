// Package feeds loads calendars from an address, such as school holidays, and keeps them
// current. They are stored with those of the calendar server, but nothing of them goes there.
//
// Users enter the address, so it must not lead into the network Scrinium runs in. It can be a
// secret in itself: it is sealed like a password, and only its host is shown or logged.
package feeds

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds/queries"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/publicnet"
	"github.com/juggle55/scrinium/internal/quote"
	"github.com/juggle55/scrinium/internal/retry"
	"github.com/juggle55/scrinium/internal/secrets"
	"github.com/juggle55/scrinium/internal/transfer"
)

const (
	maxEvents = 10_000
	maxFeeds  = 30 // of a user

	// usually is how often a calendar is loaded, unless its file wants something else.
	usually  = 6 * time.Hour
	shortest = time.Hour
	longest  = 7 * 24 * time.Hour
	// longestWait is between two attempts while it does not work. The first one is after an hour.
	longestWait = 24 * time.Hour

	// tries is how many addresses a user can try in a period, so that nobody uses Scrinium to look
	// around on the servers of others.
	tries  = 30
	period = time.Hour
)

// Options are for tests. Zero values mean the defaults.
type Options struct {
	Allowed func(netip.Addr) bool // publicnet.Contains
	Roots   *x509.CertPool        // those of the system
}

// Service subscribes to calendars, and loads them again and again.
type Service struct {
	store  *davstore.Store
	q      *queries.Queries
	box    *secrets.Box
	hub    *events.Hub
	loader *loader
	now    func() time.Time

	poke chan struct{}
	stop context.CancelFunc
	done sync.WaitGroup

	mu    sync.Mutex
	tried map[int64][]time.Time // by user
}

// New returns a Service that loads nothing by itself before Start.
func New(store *davstore.Store, box *secrets.Box, hub *events.Hub, opts Options) *Service {
	if opts.Allowed == nil {
		opts.Allowed = publicnet.Contains
	}
	return &Service{store: store, q: queries.New(store.DB()), box: box, hub: hub, loader: newLoader(opts.Allowed, opts.Roots),
		now: time.Now, poke: make(chan struct{}, 1), tried: map[int64][]time.Time{}}
}

// Start keeps the calendars current until Close.
func (s *Service) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	s.done.Go(func() { s.run(ctx) })
}

// Close stops the Service and waits for it.
func (s *Service) Close() {
	if s.stop != nil {
		s.stop()
		s.done.Wait()
	}
}

// --- what the user does ------------------------------------------------------------

// Address is what the user has entered.
type Address struct {
	Address string `json:"address"`
}

// Preview is what is at an address.
type Preview struct {
	Name   string `json:"name"`  // from the file, or else the host
	Color  string `json:"color"` // #rrggbb, or empty
	Host   string `json:"host"`
	Events int    `json:"events"`
	// LeftOut counts events that are damaged.
	LeftOut int `json:"leftOut"`
}

// Look loads a calendar without storing it.
func (s *Service) Look(ctx context.Context, userID int64, address string) (Preview, error) {
	u, err := parseAddress(address)
	if err != nil {
		return Preview{}, err
	}
	c, _, err := s.first(ctx, userID, u)
	if err != nil {
		return Preview{}, err
	}
	return Preview{Name: cmp.Or(c.name, u.Hostname()), Color: c.color, Host: u.Hostname(), Events: len(c.items), LeftOut: c.leftOut}, nil
}

// first loads an address that the user has just entered.
func (s *Service) first(ctx context.Context, userID int64, u *url.URL) (contents, file, error) {
	if !s.count(userID) {
		return contents{}, file{}, &Error{phrase.FeedTooOften.Say()}
	}
	f, err := s.loader.load(ctx, u, "", "")
	if err != nil {
		slog.Info("cannot load a calendar from an address", "host", u.Hostname(), "err", err)
		return contents{}, f, err
	}
	c, err := read(f.data, s.now())
	return c, f, err
}

// NewSubscription is a calendar to subscribe to.
type NewSubscription struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	Color   string `json:"color"` // #rrggbb
}

// Subscribe loads a calendar and stores it.
func (s *Service) Subscribe(ctx context.Context, userID int64, in NewSubscription) (id int64, err error) {
	if err := calendar.CheckLook(&in.Name, &in.Color); err != nil {
		return 0, err
	}
	u, err := parseAddress(in.Address)
	if err != nil {
		return 0, err
	}
	if n, err := s.q.CountSubscriptions(ctx, userID); err != nil {
		return 0, err
	} else if n >= maxFeeds {
		return 0, invalid.New(phrase.FeedTooMany.Say(strconv.Itoa(maxFeeds)))
	}
	c, f, err := s.first(ctx, userID, u)
	if err != nil {
		return 0, err
	}
	ctx = context.WithoutCancel(ctx) // all of it, or nothing
	if id, err = s.store.AddSubscribed(ctx, userID, calendar.Kind, in.Name, in.Color, func(tx *sql.Tx, id int64) error {
		sealed, err := s.box.Seal([]byte(u.String()), sealContext(id))
		if err != nil {
			return err
		}
		return s.q.WithTx(tx).AddSubscription(ctx, queries.AddSubscriptionParams{CollectionID: id, AddressEnc: sealed, Host: u.Hostname(), NextAt: s.now().Add(c.every).Unix()})
	}); err != nil {
		return 0, err
	}
	if err := s.keep(ctx, userID, id, c, f); err != nil {
		return 0, errors.Join(err, s.store.RemoveSubscribed(ctx, userID, id))
	}
	s.look()
	return id, nil
}

// Change leaves out what stays.
type Change struct {
	Name   *string `json:"name"`
	Color  *string `json:"color"` // #rrggbb
	Remind *bool   `json:"remind"`
}

// Change changes the name, the colour, or whether the events remind.
func (s *Service) Change(ctx context.Context, userID, id int64, c Change) error {
	if err := calendar.CheckLook(c.Name, c.Color); err != nil {
		return err
	}
	if err := s.store.ChangeSubscribed(ctx, userID, id, c.Name, c.Color); err != nil {
		return err
	}
	if c.Remind != nil {
		if err := s.q.SetRemind(ctx, queries.SetRemindParams{Remind: *c.Remind, CollectionID: id}); err != nil {
			return err
		}
	}
	s.publish(userID, events.TypeCalendarChanged)
	return nil
}

// Remove ends a subscription.
func (s *Service) Remove(ctx context.Context, userID, id int64) error {
	err := s.store.RemoveSubscribed(ctx, userID, id)
	if err == nil {
		s.publish(userID, events.TypeCalendarChanged)
	}
	return err
}

// Forget drops what is known about a user who was deleted.
func (s *Service) Forget(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tried, userID)
}

// count notes an attempt, unless there were too many.
func (s *Service) count(userID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	recent := slices.DeleteFunc(s.tried[userID], func(t time.Time) bool { return now.Sub(t) >= period })
	if len(recent) >= tries {
		s.tried[userID] = recent
		return false
	}
	s.tried[userID] = append(recent, now)
	return true
}

func sealContext(id int64) string { return fmt.Sprintf("calendar:%d:address", id) }

func (s *Service) publish(userID int64, what events.Type) {
	s.hub.Publish(userID, events.Event{Type: what})
}

// --- what is in a file ---------------------------------------------------------------

// contents is a calendar that was read.
type contents struct {
	name, color string
	items       []dav.Item
	leftOut     int
	every       time.Duration // how often to load it
}

var fullColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}`)

func read(data []byte, now time.Time) (out contents, err error) {
	text := transfer.Decode(data)
	if !ics.IsFile(text) {
		return out, &Error{phrase.FeedNoCalendar.Say()}
	}
	// It is what a stranger has written.
	err = contain.Panics(func() error {
		found := ics.ReadFile(text, now)
		if len(found.Entries) > maxEvents {
			return &Error{phrase.FeedTooLarge.Say()}
		}
		out.color, out.leftOut = fullColor.FindString(found.Color), len(found.Problems)
		out.name, _ = davstore.CleanName(quote.Cut(found.Name, davstore.MaxCollectionName))
		seen := map[string]int{}
		for _, e := range found.Entries {
			// The UID can be anything, also something that is no path.
			path := fmt.Sprintf("%x", sha256.Sum256([]byte(e.UID)))
			if seen[path]++; seen[path] > 1 {
				path += "-" + strconv.Itoa(seen[path])
			}
			out.items = append(out.items, dav.Item{Path: path, ETag: fmt.Sprintf("%x", e.Print), Data: e.Text})
		}
		out.every = usually
		if wanted := ics.RefreshInterval(text); wanted > 0 {
			out.every = min(longest, max(shortest, wanted))
		}
		return nil
	})
	return out, err
}

// --- keeping them current --------------------------------------------------------------

func (s *Service) run(ctx context.Context) {
	for ctx.Err() == nil {
		wait, err := s.next(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("cannot look for calendars to load", "err", err)
			wait = time.Minute
		}
		// Not longer: a sleeping computer or a changed clock would make a long wait wrong.
		timer := time.NewTimer(min(wait, time.Minute))
		select {
		case <-ctx.Done():
		case <-s.poke:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (s *Service) look() {
	select {
	case s.poke <- struct{}{}:
	default:
	}
}

// next loads the calendar that is due, or returns how long none is.
func (s *Service) next(ctx context.Context) (wait time.Duration, err error) {
	row, err := s.q.NextSubscription(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Hour, nil
	}
	if err != nil {
		return 0, err
	}
	now := s.now()
	due := time.Unix(row.NextAt, 0)
	// The second case is a clock that was set back.
	if now.Before(due) && due.Sub(now) <= longest {
		return due.Sub(now), nil
	}
	if err = contain.Panics(func() error { return s.again(ctx, row) }); err == nil {
		return 0, nil
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	// The old events stay.
	reason := phrase.InternalError.Say()
	var known *Error
	if errors.As(err, &known) {
		reason = known.Reason
	}
	pause := retry.Delay(shortest, longestWait, row.Failures)
	slog.Warn("cannot load a calendar from its address, will retry", "user", row.UserID, "host", row.Host, "err", err, "wait", pause)
	text, err := json.Marshal(reason)
	if err != nil {
		return 0, err
	}
	err = s.q.SetFailed(ctx, queries.SetFailedParams{NextAt: now.Add(pause).Unix(), ErrorText: string(text), CollectionID: row.CollectionID})
	s.publish(row.UserID, events.TypeCalendarStatus)
	return 0, err
}

// again loads a calendar that was loaded before.
func (s *Service) again(ctx context.Context, row queries.NextSubscriptionRow) error {
	address, err := s.box.Open(row.AddressEnc, sealContext(row.CollectionID))
	if errors.Is(err, secrets.ErrOtherKey) || errors.Is(err, secrets.ErrMalformed) || errors.Is(err, secrets.ErrNoKey) {
		return &Error{phrase.FeedUnreadable.Say()}
	}
	if err != nil {
		return err
	}
	u, err := parseAddress(string(address))
	if err != nil {
		return &Error{phrase.FeedUnreadable.Say()}
	}
	f, err := s.loader.load(ctx, u, row.Etag, row.LastModified)
	if err != nil {
		return err
	}
	if f.unchanged {
		// How often is in the file, which nobody has sent.
		every := chosen(row.SyncFeedsMinutes, time.Duration(row.EverySeconds)*time.Second)
		err := s.q.SetUnchanged(ctx, queries.SetUnchangedParams{NextAt: s.now().Add(every).Unix(), LastSuccess: s.stamp(), CollectionID: row.CollectionID})
		s.publish(row.UserID, events.TypeCalendarStatus)
		return err
	}
	c, err := read(f.data, s.now())
	if err != nil {
		return err
	}
	return s.keep(ctx, row.UserID, row.CollectionID, c, f)
}

// keep stores the events, and then that they are current.
func (s *Service) keep(ctx context.Context, userID, id int64, c contents, f file) error {
	changed, err := s.store.StoreSubscribed(ctx, calendar.Kind, id, c.items)
	var minutes int
	if err == nil {
		minutes, err = s.q.FeedsMinutes(ctx, userID)
	}
	if err == nil {
		err = s.q.SetLoaded(ctx, queries.SetLoadedParams{Etag: f.etag, LastModified: f.lastModified, EverySeconds: int64(c.every / time.Second), NextAt: s.now().Add(chosen(minutes, c.every)).Unix(),
			LastSuccess: s.stamp(), LeftOut: int64(c.leftOut), CollectionID: id})
	}
	if changed {
		s.publish(userID, events.TypeCalendarChanged)
	} else {
		s.publish(userID, events.TypeCalendarStatus)
	}
	return err
}

// chosen is how often to load a calendar: as often as the user wants, or else as its file does.
func chosen(minutes int, file time.Duration) time.Duration {
	if minutes != 0 {
		return time.Duration(minutes) * time.Minute
	}
	return file
}

// PaceChanged counts from when each calendar was loaded last, so that changing it back and forth does not
// ask anyone more often.
func (s *Service) PaceChanged(ctx context.Context, userID int64, minutes int) error {
	err := s.q.Reschedule(ctx, queries.RescheduleParams{Minutes: int64(minutes), UserID: userID})
	s.look()
	return err
}

func (s *Service) stamp() string { return s.now().UTC().Format(time.RFC3339) }
