package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/search"
)

// maxKeep is enough for all messages a text search finds, and as many opened
// ones.
const maxKeep = 2 * mailsync.MaxTextHits

// searchRequest is a search in the cache. Searching texts only needs the query, the
// folder and the time zone.
type searchRequest struct {
	Query string `json:"query"`
	// MailboxID 0 searches everywhere except in the trash and junk.
	MailboxID int64 `json:"mailboxId,omitempty"`
	// View searches what a view across accounts shows instead, and AccountID one
	// account in it.
	View      cache.View `json:"view,omitempty"`
	AccountID int64      `json:"accountId,omitempty"`
	TimeZone  string     `json:"timeZone"` // like Europe/Berlin
	Before    string     `json:"before"`
	Until     string     `json:"until,omitempty"` // where another page begins that is there already
	Limit     int        `json:"limit"`
	Keep      []int64    `json:"keep"` // up to 2000 that are in the results even if they do not match
}

// maxSearch is the size of a request with a search. Keep is the largest part.
const maxSearch = 64 << 10

// parse reads the query. Searches are POST requests so that search terms do not
// end up in the logs of proxies. Never log them here either.
func (body searchRequest) parse() (search.Query, error) {
	if body.Limit < 0 || len(body.Keep) > maxKeep {
		return nil, errBadRequest
	}
	zone, err := timeZone(cmp.Or(body.TimeZone, "UTC"))
	if err != nil {
		return nil, err
	}
	return search.Parse(body.Query, zone)
}

// searched returns whose mail to search: that of the user, or the owner's of the
// folder that they have chosen.
func (s *server) searched(ctx context.Context, mailboxID int64) (owner int64, err error) {
	if mailboxID == 0 {
		return userID(ctx), nil
	}
	g, err := s.mayShared(ctx, access.Read, access.Mailbox, mailboxID)
	return g.Owner, err
}

// search finds messages in the cache. Status 400 means that the query is wrong, and
// says why.
func (s *server) search(ctx context.Context, in with[searchRequest]) (page cache.Page, err error) {
	query, err := in.Body.parse()
	if err != nil {
		return page, err
	}
	owner, err := s.searched(ctx, in.Body.MailboxID)
	if in.Body.View != "" {
		owner, err = s.viewOwner(ctx, in.Body.AccountID)
	}
	if err != nil {
		return page, err
	}
	kept, err := s.access.Each(ctx, userID(ctx), access.Message, in.Body.Keep)
	if err != nil {
		return page, err
	}
	scope := cache.Scope{MailboxID: in.Body.MailboxID, View: in.Body.View, AccountID: in.Body.AccountID, Keep: slices.Collect(maps.Keys(kept))}
	page, err = s.mail(ctx).Search(ctx, owner, query, scope, cache.Part{Before: in.Body.Before, Until: in.Body.Until, Limit: min(cmp.Or(in.Body.Limit, defaultPageSize), maxPageSize)})
	s.opts.Sync.ShowPreviews(page.Messages)
	return page, err
}

// gone reports whether nobody waits for the answer, because the user typed on.
func gone(ctx context.Context) bool { return errors.Is(ctx.Err(), context.Canceled) }

// textLine is a line in the answer of searchTexts. Only the fields that say
// something are sent, and lines without any only keep the connection open.
type textLine struct {
	Accounts  []int64     `json:"accounts,omitempty"` // first line: where it searches
	AccountID int64       `json:"accountId,omitempty"`
	IDs       []int64     `json:"ids,omitempty"`  // found, to be passed to search as keep
	Done      bool        `json:"done,omitempty"` // the account is finished
	Error     phrase.Text `json:"error,omitempty"`
	// Incomplete means that the server found messages that are not loaded yet.
	Incomplete bool        `json:"incomplete,omitempty"`
	Stopped    textStopped `json:"stopped,omitempty"` // last line, if the search ended early
}

type textStopped string

const (
	textReplaced textStopped = "replaced" // by a newer search
	textLimit    textStopped = "limit"    // too many results
)

// searchTexts lets the mail servers search message texts, and streams what they
// find as one JSON object per line. Closing the request ends the search.
func (s *server) searchTexts(w http.ResponseWriter, r *http.Request, in with[searchRequest]) {
	query, err := in.Body.parse()
	var texts *mailsync.TextSearch
	var owner int64
	if err == nil {
		owner, err = s.searched(r.Context(), in.Body.MailboxID)
	}
	if err == nil {
		texts, err = s.opts.Sync.SearchTexts(r.Context(), userID(r.Context()), owner, query, in.Body.MailboxID)
	}
	if err != nil {
		if !gone(r.Context()) {
			fail(w, err)
		}
		return
	}
	defer texts.Cancel()

	lines := json.NewEncoder(w)
	first := func() error { return lines.Encode(textLine{Accounts: texts.Accounts}) }
	quiet := func() error { return lines.Encode(textLine{}) }
	finished := stream(s, w, r, "application/x-ndjson", first, texts.Events, func(e mailsync.TextEvent) error {
		return lines.Encode(textLine{AccountID: e.AccountID, IDs: e.IDs, Done: e.Done, Error: e.Error, Incomplete: e.Incomplete})
	}, quiet)
	if !finished {
		return
	}
	switch err := texts.Err(); {
	case errors.Is(err, mailsync.ErrReplaced):
		lines.Encode(textLine{Stopped: textReplaced}) //nolint:errcheck // the last line
	case errors.Is(err, mailsync.ErrLimit):
		lines.Encode(textLine{Stopped: textLimit}) //nolint:errcheck // the last line
	}
}

// maxFound is how many contacts or events a search returns.
const maxFound = 200

// elsewhereRequest is a search for contacts or events.
type elsewhereRequest struct {
	Query    string `json:"query"`
	TimeZone string `json:"timeZone"` // like Europe/Berlin
}

// parse reads the query, which has the same language as that of a searchRequest.
func (body elsewhereRequest) parse() (q search.Query, zone *time.Location, err error) {
	if zone, err = timeZone(body.TimeZone); err == nil {
		q, err = search.Parse(body.Query, zone)
	}
	return q, zone, err
}

// foundContacts are the contacts that a search has found, the best first.
type foundContacts struct {
	Contacts []contacts.Contact `json:"contacts"`
	More     bool               `json:"more"` // there are too many to return all
	// Skipped means that the query has filters that only make sense for messages.
	Skipped bool `json:"skipped"`
}

// searchContacts finds up to 200 contacts, without those that are hidden.
func (s *server) searchContacts(ctx context.Context, in with[elsewhereRequest]) (foundContacts, error) {
	q, _, err := in.Body.parse()
	out := foundContacts{Skipped: q.Words(false) == nil}
	if err == nil {
		out.Contacts, out.More, err = s.opts.Contacts.Search(ctx, userID(ctx), q, maxFound)
	}
	return out, err
}

// foundEvents are the events that a search has found: from today on, and then
// what is over.
type foundEvents struct {
	Events  []calendar.Occurrence `json:"events"`
	More    bool                  `json:"more"`    // there are too many to return all
	Skipped bool                  `json:"skipped"` // see foundContacts
}

// searchCalendar finds up to 200 events, without those that are hidden.
func (s *server) searchCalendar(ctx context.Context, in with[elsewhereRequest]) (foundEvents, error) {
	q, zone, err := in.Body.parse()
	out := foundEvents{Skipped: q.Words(true) == nil}
	if err == nil {
		out.Events, out.More, err = s.opts.Calendar.Search(ctx, userID(ctx), q, time.Now(), zone, maxFound)
	}
	return out, err
}
