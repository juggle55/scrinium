package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/publicnet"
	"github.com/juggle55/scrinium/internal/quote"
)

const (
	maxParallel = 8
	// Later, a notification would only surprise.
	maxRetryAfter = 15 * time.Minute
	// Of what strangers write. Together with maxText this always fits.
	maxTitle, maxBody = 80, 180
)

// Options tune the timing. Zero values mean the defaults.
type Options struct {
	Gather   time.Duration   // collects messages that arrive together
	Interval time.Duration   // between two notifications of an account
	Patience time.Duration   // while the user has Scrinium in front of them
	Retries  []time.Duration // waits after a failure
	Settle   time.Duration   // collects changes of the calendar
	Startup  time.Duration   // for the calendar to be loaded before the first reminders
	Lifetime time.Duration   // how long a push service keeps a message for a device that is off
	// Allowed decides where to connect to, for tests.
	Allowed func(netip.Addr) bool
	// Transport changes the connection, for tests.
	Transport func(*http.Transport)
}

// Loader reads the calendar object in a message, see mailsync.Manager.
type Loader interface {
	LoadInvitation(ctx context.Context, userID, messageID int64, part []int) (data, method string, err error)
}

// Service notifies users of new mail and of events.
type Service struct {
	store    *Store
	mail     *cache.Store
	calendar *calendar.Store
	loader   Loader // nil before Start
	hub      *events.Hub
	opts     Options
	client   *http.Client
	slots    chan struct{}

	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	closed   bool
	running  sync.WaitGroup
	accounts map[int64]*waiting

	poked     chan struct{} // something about reminders has changed
	changedMu sync.Mutex
	changed   map[int64]bool // for these users
}

// waiting is what is not sent yet about an account.
type waiting struct {
	userID   int64
	messages []mailsync.Arrival
	timer    *time.Timer // nil if nothing waits
	delayed  bool        // the user had Scrinium in front of them
	last     time.Time   // the last notification
}

// NewService returns a Service. It has to be closed.
func NewService(store *Store, mail *cache.Store, calendars *calendar.Store, hub *events.Hub, opts Options) *Service {
	set := func(d *time.Duration, standard time.Duration) {
		if *d == 0 {
			*d = standard
		}
	}
	set(&opts.Gather, 2*time.Second)
	set(&opts.Interval, 30*time.Second)
	set(&opts.Patience, time.Minute)
	set(&opts.Settle, time.Second)
	set(&opts.Startup, 15*time.Second)
	set(&opts.Lifetime, 24*time.Hour)
	if opts.Retries == nil {
		opts.Retries = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute}
	}
	if opts.Allowed == nil {
		opts.Allowed = publicnet.Contains
	}
	transport := publicnet.Transport(opts.Allowed)
	if opts.Transport != nil {
		opts.Transport(transport)
	}
	s := &Service{store: store, mail: mail, calendar: calendars, hub: hub, poked: make(chan struct{}, 1), changed: map[int64]bool{},
		opts: opts, slots: make(chan struct{}, maxParallel), accounts: map[int64]*waiting{},
		client: &http.Client{
			Timeout:       30 * time.Second,
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	return s
}

// Start begins with the reminders. The loader has to work as long as mail
// arrives.
func (s *Service) Start(loader Loader) {
	s.loader = loader
	s.hub.Listen(func(userID int64, e events.Event) {
		if e.Type == events.TypeCalendarChanged {
			s.RemindersChanged(userID)
		}
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.running.Go(func() {
		// Events may have moved while Scrinium was not running.
		select {
		case <-s.ctx.Done():
		case <-time.After(s.opts.Startup):
		}
		// A bug in one event must not end the reminders for good.
		for s.ctx.Err() == nil {
			if err := contain.Panics(s.remind); err != nil {
				s.sleepUntil(time.Now().Add(longestSleep))
			}
		}
	})
}

// Close stops sending. What was not sent is lost: the mail is still there.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.cancel()
	for _, w := range s.accounts {
		if w.timer != nil {
			w.timer.Stop()
		}
	}
	s.mu.Unlock()
	s.running.Wait()
}

// start runs f unless the service is closed. The caller holds the lock.
func (s *Service) start(what string, f func() error) {
	if s.closed {
		return
	}
	s.running.Go(func() {
		if err := contain.Panics(f); err != nil && s.ctx.Err() == nil {
			slog.Warn("notification failed", "at", what, "err", err)
		}
	})
}

// Arrived announces new messages in an inbox. It does not block.
func (s *Service) Arrived(userID, accountID int64, messages []mailsync.Arrival) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.accounts[accountID]
	if w == nil {
		w = &waiting{}
		s.accounts[accountID] = w
	}
	w.userID = userID
	w.messages = append(w.messages, messages...)
	if w.timer == nil {
		s.wait(accountID, w, max(s.opts.Gather, s.opts.Interval-time.Since(w.last)))
	}
}

func (s *Service) wait(accountID int64, w *waiting, d time.Duration) {
	if s.closed {
		return
	}
	w.timer = time.AfterFunc(d, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !w.delayed && s.hub.Visible(w.userID) {
			w.delayed = true
			s.wait(accountID, w, s.opts.Patience)
			return
		}
		messages := w.messages
		w.messages, w.timer, w.delayed, w.last = nil, nil, false, time.Now()
		s.start("collecting", func() error { return s.announce(w.userID, accountID, messages) })
	})
}

// announce tells all devices about those messages that nobody has read yet.
func (s *Service) announce(userID, accountID int64, messages []mailsync.Arrival) error {
	devices, err := s.store.targetIDs(s.ctx, userID, accountID)
	if err != nil || len(devices) == 0 {
		return err
	}
	ids := make([]int64, len(messages))
	for i, m := range messages {
		ids[i] = m.ID
	}
	list, err := s.mail.StillNew(s.ctx, accountID, ids)
	if err != nil || len(list) == 0 {
		return err
	}
	var event *mailEvent
	if len(list) == 1 {
		event = s.readInvitation(userID, accountID, list[0], messages)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range devices {
		s.start("sending", func() error {
			return s.deliver(id, time.Time{}, func(t target) notification { return about(list, event, t) })
		})
	}
	return nil
}

// notification is read by web/public/sw.js.
type notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Path  string `json:"path"` // what a click opens
	// Tag names it: one with the same name replaces it, so that nothing is there
	// twice if a push service got a message twice.
	Tag      string `json:"tag"`
	Language string `json:"lang"`
	// Unread is the number for the icon. It is missing if the user wants none.
	Unread *int `json:"unread,omitempty"`
}

func words(language string) phrase.NotificationWords {
	if auth.Language(language) == auth.German {
		return phrase.GermanNotification
	}
	return phrase.EnglishNotification
}

func about(list []cache.Arrival, event *mailEvent, t target) notification {
	detail := auth.NotifyDetail(t.detail)
	n := notification{Path: "/", Tag: fmt.Sprintf("mail-%d", list[0].ID), Language: t.language}
	senders := make([]string, len(list))
	if detail != auth.NotifyNothing {
		for i, m := range list {
			senders[i] = shorten(m.Sender, maxTitle)
		}
	}
	if len(list) == 1 {
		n.Path = fmt.Sprintf("/m/%d", list[0].ID)
		n.Title, n.Body = words(t.language).One(senders[0], shorten(list[0].Subject, maxBody), detail == auth.NotifySubject)
		if text := event.text(t.language, time.Now()); text != "" && detail == auth.NotifySubject {
			n.Body = shorten(text, maxBody)
		}
	} else {
		n.Title, n.Body = words(t.language).Many(len(list), senders)
		n.Body = shorten(n.Body, maxBody)
	}
	return n
}

// shorten makes one line of what a stranger has written.
func shorten(text string, length int) string {
	r := []rune(quote.Line(text))
	if len(r) > length {
		return string(r[:length-1]) + "…"
	}
	return string(r)
}

// result is what a push service says.
type result struct {
	status int
	after  time.Duration // how long it wants to be left alone
}

func (r result) ok() bool   { return r.status >= 200 && r.status < 300 }
func (r result) gone() bool { return r.status == http.StatusNotFound || r.status == http.StatusGone }
func (r result) again() bool {
	return r.status == http.StatusTooManyRequests || r.status == http.StatusRequestTimeout || r.status >= 500
}

// deliver sends to a device, and tries again if that may help. After until, the
// notification is of no use; zero means the usual time.
func (s *Service) deliver(id int64, until time.Time, text func(target) notification) error {
	for attempt := 0; ; attempt++ {
		lifetime := s.opts.Lifetime
		if !until.IsZero() {
			lifetime = min(lifetime, time.Until(until))
		}
		if lifetime < time.Second {
			return fmt.Errorf("device %d: too late", id)
		}
		r, err := s.send(s.ctx, id, lifetime, text)
		if errors.Is(err, ErrNoDevice) {
			return nil
		}
		if err == nil && !r.again() {
			if !r.ok() && !r.gone() {
				slog.Warn("push service refuses a notification", "device", id, "status", r.status)
			}
			return nil
		}
		if attempt == len(s.opts.Retries) || r.after > maxRetryAfter || errors.Is(err, publicnet.ErrNotPublic) {
			if err == nil {
				err = fmt.Errorf("status %d", r.status)
			}
			return fmt.Errorf("device %d: %w", id, err)
		}
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-time.After(max(s.opts.Retries[attempt], r.after)):
		}
	}
}

// send makes one attempt. A device that does not exist any more is forgotten.
func (s *Service) send(ctx context.Context, id int64, lifetime time.Duration, text func(target) notification) (r result, err error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return r, ctx.Err()
	}
	t, err := s.store.target(ctx, id)
	if err != nil {
		return r, err
	}
	signer, err := s.store.getSigner(ctx)
	if err != nil {
		return r, err
	}
	n := text(t)
	if t.unread >= 0 {
		n.Unread = &t.unread
	}
	content, err := json.Marshal(n)
	if err != nil {
		return r, err
	}
	body, err := encrypt(content, t.key, t.auth)
	if err != nil {
		return r, err
	}
	authorization, err := signer.header(t.endpoint, t.contact, time.Now())
	if err != nil {
		return r, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return r, errors.New("invalid endpoint") // the error would contain it
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(int(lifetime.Seconds())))
	// Otherwise phones that lie on the table may wait for hours. Each message
	// becomes visible, so this is what it is meant for.
	req.Header.Set("Urgency", "high")
	req.Header.Set("User-Agent", "Scrinium")
	res, err := s.client.Do(req)
	if err != nil {
		// url.Error contains the address, which is a secret.
		var withAddress *url.Error
		if errors.As(err, &withAddress) {
			err = withAddress.Err
		}
		return r, err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10)) //nolint:errcheck // so that the connection can be used again

	r = result{status: res.StatusCode, after: retryAfter(res.Header.Get("Retry-After"))}
	if r.ok() {
		return r, s.store.sent(ctx, id)
	}
	if r.gone() {
		return r, s.store.forget(ctx, t)
	}
	return r, nil
}

func retryAfter(value string) time.Duration {
	if seconds, err := strconv.ParseInt(value, 10, 32); err == nil {
		return max(0, time.Duration(seconds)*time.Second)
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(0, time.Until(at))
	}
	return 0
}

// TestError says why a test did not work.
type TestError struct{ Reason phrase.Text }

func (e *TestError) Error() string { return e.Reason.String() }

// Test sends a notification to the browser with this session, and waits for
// what the push service says.
func (s *Service) Test(ctx context.Context, userID, sessionID int64) error {
	id, err := s.store.deviceOf(ctx, userID, sessionID)
	if err != nil {
		return err
	}
	r, err := s.send(ctx, id, s.opts.Lifetime, func(t target) notification {
		n := notification{Path: "/settings", Tag: "test", Language: t.language}
		n.Title, n.Body = words(t.language).Test()
		return n
	})
	switch {
	case errors.Is(err, ErrNoDevice):
		return err
	case err != nil:
		slog.Warn("notification failed", "at", "testing", "device", id, "err", err)
		return &TestError{phrase.PushUnreachable.Say()}
	case r.gone():
		return &TestError{phrase.PushGone.Say()}
	case !r.ok():
		return &TestError{phrase.PushRefused.Say(strconv.Itoa(r.status))}
	}
	return nil
}
