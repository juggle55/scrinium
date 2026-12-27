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
	"github.com/juggle55/scrinium/internal/push/queries"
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
	accounts map[audience]*waiting

	poked     chan struct{} // something about reminders has changed
	changedMu sync.Mutex
	changed   map[int64]bool // for these users
}

// audience is who hears of an account. For a shared one, that is not only its owner.
type audience struct {
	userID, accountID int64
	shared            bool
}

// waiting is what is not sent yet to an audience.
type waiting struct {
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
		opts: opts, slots: make(chan struct{}, maxParallel), accounts: map[audience]*waiting{},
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
		// Shares also change when the user wants to be reminded.
		// Contacts have birthdays.
		if e.Type == events.TypeCalendarChanged || e.Type == events.TypeContactsChanged || e.Type == events.TypeSharesChanged {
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

// Arrived announces new messages in an inbox to its owner, and to those who have asked for
// that. It does not block.
func (s *Service) Arrived(userID, accountID int64, messages []mailsync.Arrival) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collect(audience{userID: userID, accountID: accountID}, messages)
	s.start("shares", func() error {
		others, err := s.store.others(s.ctx, accountID)
		if err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, id := range others {
			s.collect(audience{id, accountID, true}, messages)
		}
		return nil
	})
}

// collect waits for more messages for an audience. The caller holds the lock.
func (s *Service) collect(a audience, messages []mailsync.Arrival) {
	w := s.accounts[a]
	if w == nil {
		w = &waiting{}
		s.accounts[a] = w
	}
	w.messages = append(w.messages, messages...)
	if w.timer == nil {
		s.wait(a, w, max(s.opts.Gather, s.opts.Interval-time.Since(w.last)))
	}
}

func (s *Service) wait(a audience, w *waiting, d time.Duration) {
	if s.closed {
		return
	}
	w.timer = time.AfterFunc(d, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !w.delayed && s.hub.Visible(a.userID) {
			w.delayed = true
			s.wait(a, w, s.opts.Patience)
			return
		}
		messages := w.messages
		w.messages, w.timer, w.delayed, w.last = nil, nil, false, time.Now()
		s.start("collecting", func() error { return s.announce(a, messages) })
	})
}

// announce tells all devices of a user about those messages that they have not read yet. A
// share may have ended meanwhile; then there is no device any more.
func (s *Service) announce(a audience, messages []mailsync.Arrival) error {
	devices, err := s.store.targetIDs(s.ctx, a.userID, a.accountID)
	if err != nil || len(devices) == 0 {
		return err
	}
	ids := make([]int64, len(messages))
	for i, m := range messages {
		ids[i] = m.ID
	}
	list, err := s.mail.StillNew(s.ctx, a.userID, a.accountID, ids)
	if err != nil || len(list) == 0 {
		return err
	}
	mayArchive, err := s.store.q.MayArchive(s.ctx, queries.MayArchiveParams{AccountID: a.accountID, UserID: a.userID})
	if err != nil {
		return err
	}
	var event *mailEvent
	if len(list) == 1 && !a.shared { // an invitation of someone else has nothing to do with one's calendar
		event = s.readInvitation(a.userID, a.accountID, list[0], messages)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range devices {
		s.start("sending", func() error {
			return s.deliver(id, time.Time{}, func(t target) notification {
				n := about(list, event, t)
				n.offer(list, mayArchive)
				if a.shared { // it may not be among all inboxes
					n.Path = fmt.Sprintf("/mailbox/%d", list[0].MailboxID)
					if len(list) == 1 {
						n.Path += fmt.Sprintf("/m/%d", list[0].ID)
					}
				}
				return n
			})
		})
	}
	return nil
}

// Returned tells a user about messages that were put away and are back. It does not block.
func (s *Service) Returned(userID, accountID int64, messages []int64) {
	s.aboutLater(userID, accountID, messages, "back", func(list []cache.Arrival, detail auth.NotifyDetail, w phrase.Notification) (title, body, path string) {
		var sender, subject string
		if len(list) == 1 && detail != auth.NotifyNothing {
			sender = shorten(list[0].Sender, maxTitle-20) // a word is in front
		}
		if detail == auth.NotifySubject {
			subject = shorten(list[0].Subject, maxBody)
		}
		title, body = w.Back(len(list), sender, subject)
		if len(list) > 1 {
			return title, body, "/"
		}
		return title, body, fmt.Sprintf("/mailbox/%d/m/%d", list[0].MailboxID, list[0].ID)
	})
}

// Unanswered tells a user about their own messages that nobody has answered.
func (s *Service) Unanswered(userID, accountID int64, messages []int64) {
	s.aboutLater(userID, accountID, messages, "unanswered", func(list []cache.Arrival, detail auth.NotifyDetail, w phrase.Notification) (title, body, path string) {
		var subject string
		if len(list) == 1 && detail == auth.NotifySubject {
			subject = shorten(list[0].Subject, maxBody)
		}
		title, body = w.Unanswered(len(list), subject)
		if len(list) > 1 {
			return title, body, "/later"
		}
		return title, body, fmt.Sprintf("/mailbox/%d/m/%d", list[0].MailboxID, list[0].ID)
	})
}

// aboutLater sends one notification to all devices of a user that want to hear of an account.
func (s *Service) aboutLater(userID, accountID int64, messages []int64, tag string,
	say func(list []cache.Arrival, detail auth.NotifyDetail, w phrase.Notification) (title, body, path string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.start("later", func() error {
		devices, err := s.store.targetIDs(s.ctx, userID, accountID)
		if err != nil || len(devices) == 0 {
			return err
		}
		list, err := s.mail.Arrivals(s.ctx, userID, messages)
		if err != nil || len(list) == 0 {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, id := range devices {
			s.start("sending", func() error {
				return s.deliver(id, time.Time{}, func(t target) notification {
					n := notification{Tag: fmt.Sprintf("%s-%d", tag, list[0].ID), Language: t.language}
					n.Title, n.Body, n.Path = say(list, auth.NotifyDetail(t.detail), phrase.NotificationIn(t.language))
					return n
				})
			})
		}
		return nil
	})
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
	// Again means that it takes the place of one with the same tag as if it were new.
	Again bool `json:"again,omitempty"`

	// Actions are the buttons, as far as the browser has any. What they need are ids, and nothing that
	// logs in: the service worker has the session of the browser.
	Actions []button `json:"actions,omitempty"`
	// Messages are the ids that the buttons are for, in the folder Mailbox.
	Messages []int64 `json:"messages,omitempty"`
	Mailbox  int64   `json:"mailbox,omitempty"`
	// Mark is the reminder that they are for, see RemindAgain.
	Mark string `json:"mark,omitempty"`
	// Failed is the text for when a button did not work, and no page can be opened to say so.
	Failed string `json:"failed,omitempty"`
}

// button is one in a notification. Browsers show two at most.
type button struct {
	Action string `json:"action"` // one of the constants below, which web/public/sw.js knows
	Title  string `json:"title"`
}

const (
	archive     = "archive"
	markSeen    = "seen"
	remindLater = "later"
	// maxMarked is how many messages one notification can mark as read. With more ids, it could get too long.
	maxMarked = 50
)

// offer adds the buttons for messages in an inbox.
func (n *notification) offer(list []cache.Arrival, mayArchive bool) {
	if len(list) > maxMarked {
		return
	}
	w := phrase.NotificationIn(n.Language)
	n.Failed, n.Mailbox = w.Failed(), list[0].MailboxID
	for _, m := range list {
		n.Messages = append(n.Messages, m.ID)
	}
	if len(list) == 1 && mayArchive {
		n.Actions = append(n.Actions, button{archive, w.Archive()})
	}
	n.Actions = append(n.Actions, button{markSeen, w.MarkRead()})
}

// text is what is sent. If it gets too long, it goes without the buttons.
func (n notification) text() ([]byte, error) {
	text, err := marshal(n)
	if err == nil && len(text) > maxText {
		n.Actions, n.Messages, n.Mailbox, n.Mark, n.Failed = nil, nil, 0, "", ""
		return marshal(n)
	}
	return text, err
}

// marshal is json.Marshal without "\u003c" for "<", which nobody needs here and which takes room.
func marshal(n notification) ([]byte, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	err := e.Encode(n)
	return bytes.TrimSpace(out.Bytes()), err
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
		n.Title, n.Body = phrase.NotificationIn(t.language).One(senders[0], shorten(list[0].Subject, maxBody), detail == auth.NotifySubject)
		if text := event.text(t.language, time.Now()); text != "" && detail == auth.NotifySubject {
			n.Body = shorten(text, maxBody)
		}
	} else {
		n.Title, n.Body = phrase.NotificationIn(t.language).Many(len(list), senders)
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
	content, err := n.text()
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
		n := notification{Path: "/settings/notifications", Tag: "test", Language: t.language}
		n.Title, n.Body = phrase.NotificationIn(t.language).Test()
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
