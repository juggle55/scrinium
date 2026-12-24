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

// searchRequest is a search in the cache. Searching texts only needs the first
// three fields.
type searchRequest struct {
	Query string `json:"query"`
	// MailboxID 0 searches everywhere except in the trash and junk.
	MailboxID int64   `json:"mailboxId,omitempty"`
	TimeZone  string  `json:"timeZone"` // like Europe/Berlin
	Before    string  `json:"before"`
	Limit     int     `json:"limit"`
	Keep      []int64 `json:"keep"` // up to 2000 that are in the results even if they do not match
}

// readSearch reads a search. Searches are POST requests so that search terms
// do not end up in the logs of proxies. Never log them here either.
func readSearch(w http.ResponseWriter, r *http.Request) (body searchRequest, q search.Query, err error) {
	if err := readLargeJSON(w, r, &body, 64<<10); err != nil {
		return body, nil, err
	}
	if body.Limit < 0 || len(body.Keep) > maxKeep {
		return body, nil, errBadRequest
	}
	zone, err := timeZone(cmp.Or(body.TimeZone, "UTC"))
	if err != nil {
		return body, nil, err
	}
	q, err = search.Parse(body.Query, zone)
	return body, q, err
}

// searched returns whose mail to search: that of the user, or the owner's of the
// folder that they have chosen.
func (s *server) searched(r *http.Request, mailboxID int64) (owner int64, err error) {
	if mailboxID == 0 {
		return userID(r.Context()), nil
	}
	g, err := s.may(r.Context(), access.Read, access.Mailbox, mailboxID)
	return g.Owner, err
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	body, query, err := readSearch(w, r)
	var page cache.Page
	var owner int64
	var kept map[int64]access.Grant
	if err == nil {
		owner, err = s.searched(r, body.MailboxID)
	}
	if err == nil {
		kept, err = s.access.Each(r.Context(), userID(r.Context()), access.Message, body.Keep)
	}
	if err == nil {
		if body.Limit == 0 {
			body.Limit = defaultPageSize
		}
		scope := cache.Scope{MailboxID: body.MailboxID, Keep: slices.Collect(maps.Keys(kept))}
		page, err = s.opts.Mail.Search(r.Context(), owner, query, scope, body.Before, min(body.Limit, maxPageSize))
	}
	if gone(r.Context()) {
		return
	}
	respond(w, http.StatusOK, page, err)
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
func (s *server) searchTexts(w http.ResponseWriter, r *http.Request) {
	body, query, err := readSearch(w, r)
	var texts *mailsync.TextSearch
	var owner int64
	if err == nil {
		owner, err = s.searched(r, body.MailboxID)
	}
	if err == nil {
		texts, err = s.opts.Sync.SearchTexts(r.Context(), owner, query, body.MailboxID)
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

// readElsewhere reads such a search. It has the same language as readSearch.
func readElsewhere(w http.ResponseWriter, r *http.Request) (q search.Query, zone *time.Location, err error) {
	var body elsewhereRequest
	if err := readJSON(w, r, &body); err != nil {
		return nil, nil, err
	}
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

func (s *server) searchContacts(w http.ResponseWriter, r *http.Request) {
	q, _, err := readElsewhere(w, r)
	out := foundContacts{Skipped: q.Words(false) == nil}
	if err == nil {
		out.Contacts, out.More, err = s.opts.Contacts.Search(r.Context(), userID(r.Context()), q, maxFound)
	}
	if !gone(r.Context()) {
		respond(w, http.StatusOK, out, err)
	}
}

// foundEvents are the events that a search has found: from today on, and then
// what is over.
type foundEvents struct {
	Events  []calendar.Occurrence `json:"events"`
	More    bool                  `json:"more"`    // there are too many to return all
	Skipped bool                  `json:"skipped"` // see foundContacts
}

func (s *server) searchCalendar(w http.ResponseWriter, r *http.Request) {
	q, zone, err := readElsewhere(w, r)
	out := foundEvents{Skipped: q.Words(true) == nil}
	if err == nil {
		out.Events, out.More, err = s.opts.Calendar.Search(r.Context(), userID(r.Context()), q, time.Now(), zone, maxFound)
	}
	if !gone(r.Context()) {
		respond(w, http.StatusOK, out, err)
	}
}
