// Package events passes notifications from background workers to the browsers
// of the user they concern.
package events

import "sync"

// Event tells a browser that something changed. Data is sent as JSON.
type Event struct {
	Type Type
	Data any
	// PassedOn is set for what happens to someone else's things that are shared with the user.
	// It keeps two who share with each other from passing it back and forth. Browsers do not get it.
	PassedOn bool
}

// MailboxChanged means messages, flags or unread counts of a mailbox changed,
// or that the mailbox appeared or disappeared.
type MailboxChanged struct {
	AccountID int64 `json:"accountId"`
	MailboxID int64 `json:"mailboxId"`
}

// Type says what changed.
type Type string

const (
	TypeMailboxChanged     Type = "mailbox.changed"     // with MailboxChanged
	TypePreviewsLoaded     Type = "mailbox.previews"    // the starts of texts in a list, with MailboxChanged
	TypeAccountStatus      Type = "account.status"      // with the Status of package mailsync
	TypeOutboxChanged      Type = "outbox.changed"      // without data
	TypeRulesChanged       Type = "rules.changed"       // whether an account has rules or a holiday reply, without data
	TypeLaterChanged       Type = "later.changed"       // what was put away, or waits for an answer, without data
	TypeDraftsChanged      Type = "drafts.changed"      // by another program or window, without data
	TypeCalendarChanged    Type = "calendar.changed"    // calendars or events, without data
	TypeCalendarStatus     Type = "calendar.status"     // the state of the sync, without data
	TypeContactsChanged    Type = "contacts.changed"    // address books or contacts, without data
	TypeContactsStatus     Type = "contacts.status"     // the state of the sync, without data
	TypeImportChanged      Type = "import.changed"      // the progress of an import, without data
	TypeLoginsChanged      Type = "logins.changed"      // logins or passkeys, without data
	TypePreferencesChanged Type = "preferences.changed" // in another window, without data
	TypeTagsChanged        Type = "tags.changed"        // names, colours or the order, without data
	TypeKeysChanged        Type = "keys.changed"        // for encrypted mail, or whether they are unlocked, without data
	TypeSharesChanged      Type = "shares.changed"      // of the owner or the grantee, without data
	TypeShareLogged        Type = "shares.logged"       // someone has changed something of the user, without data
	TypeSessionEnded       Type = "session.ended"       // the last one: nobody is logged in here any more
)

// bufferSize is how many events may wait for a slow browser.
const bufferSize = 64

// Hub distributes events. The zero value is not usable, call NewHub.
type Hub struct {
	mu     sync.Mutex
	closed bool
	subs   map[int64]map[chan Event]int64 // by user id, with the session or 0
	pages  map[page]*pageState
	listen []func(userID int64, e Event)
}

func NewHub() *Hub {
	return &Hub{subs: map[int64]map[chan Event]int64{}, pages: map[page]*pageState{}}
}

// Subscribe returns a channel with the user's events. It is closed by cancel,
// by Close, and when the reader is too slow. In the last case events are lost,
// so the reader has to load everything again after subscribing anew.
func (h *Hub) Subscribe(userID int64) (ch <-chan Event, cancel func()) {
	return h.SubscribeSession(userID, 0)
}

// SubscribeSession does the same for a browser, until EndSession.
func (h *Hub) SubscribeSession(userID, sessionID int64) (ch <-chan Event, cancel func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := make(chan Event, bufferSize)
	if h.closed {
		close(c)
		return c, func() {}
	}
	if h.subs[userID] == nil {
		h.subs[userID] = map[chan Event]int64{}
	}
	h.subs[userID][c] = sessionID
	return c, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.drop(userID, c)
	}
}

// Listen calls f for every event of all users. f must neither block nor use the
// hub.
func (h *Hub) Listen(f func(userID int64, e Event)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.listen = append(h.listen, f)
}

// Publish sends an event to all browsers of a user. It never blocks.
func (h *Hub) Publish(userID int64, e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, f := range h.listen {
		f(userID, e)
	}
	for c := range h.subs[userID] {
		select {
		case c <- e:
		default:
			h.drop(userID, c)
		}
	}
}

// EndSession tells the pages of a session that it is over, and ends their
// subscriptions.
func (h *Hub) EndSession(userID, sessionID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c, id := range h.subs[userID] {
		if id != sessionID || id == 0 {
			continue
		}
		select {
		case c <- Event{Type: TypeSessionEnded, Data: struct{}{}}:
		default: // it finds out when it connects again
		}
		h.drop(userID, c)
	}
}

// Close ends all subscriptions, so that open streams do not hold up shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for userID, subs := range h.subs {
		for c := range subs {
			h.drop(userID, c)
		}
	}
}

func (h *Hub) drop(userID int64, c chan Event) {
	if _, ok := h.subs[userID][c]; !ok {
		return // already closed
	}
	delete(h.subs[userID], c)
	if len(h.subs[userID]) == 0 {
		delete(h.subs, userID)
	}
	close(c)
}
