package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/search"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

// maxKeep is enough for all messages a text search finds, and as many opened
// ones.
const maxKeep = 2 * mailsync.MaxTextHits

type searchRequest struct {
	Query     string  `json:"query"`
	MailboxID int64   `json:"mailboxId"` // 0 searches everywhere
	TimeZone  string  `json:"timeZone"`  // like Europe/Berlin
	Before    string  `json:"before"`
	Limit     int     `json:"limit"`
	Keep      []int64 `json:"keep"` // messages that stay in the results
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
	zone, err := time.LoadLocation(body.TimeZone)
	if err != nil {
		return body, nil, &search.InvalidError{Reason: "unknown time zone"}
	}
	q, err = search.Parse(body.Query, zone)
	return body, q, err
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	body, query, err := readSearch(w, r)
	var page cache.Page
	if err == nil {
		if body.Limit == 0 {
			body.Limit = defaultPageSize
		}
		scope := cache.Scope{MailboxID: body.MailboxID, Keep: body.Keep}
		page, err = s.opts.Mail.Search(r.Context(), currentUser(r.Context()).ID, query, scope, body.Before, min(body.Limit, maxPageSize))
	}
	writeSearch(w, r, page, err)
}

func writeSearch(w http.ResponseWriter, r *http.Request, page cache.Page, err error) {
	var invalid *search.InvalidError
	switch {
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, invalid.Reason)
	case err != nil && errors.Is(r.Context().Err(), context.Canceled):
		// The user typed on, so nobody waits for the answer.
	default:
		writePage(w, page, err)
	}
}

// textLine is a line in the answer of searchTexts. Only the fields that say
// something are sent.
type textLine struct {
	Accounts   []int64 `json:"accounts,omitempty"` // first line: where it searches
	AccountID  int64   `json:"accountId,omitempty"`
	IDs        []int64 `json:"ids,omitempty"`
	Done       bool    `json:"done,omitempty"`
	Error      string  `json:"error,omitempty"`
	Incomplete bool    `json:"incomplete,omitempty"`
	Stopped    string  `json:"stopped,omitempty"` // last line: "replaced" or "limit"
}

// searchTexts lets the mail servers search message texts, and streams what they
// find as one JSON object per line. Closing the request ends the search.
func (s *server) searchTexts(w http.ResponseWriter, r *http.Request) {
	body, query, err := readSearch(w, r)
	var texts *mailsync.TextSearch
	if err == nil {
		texts, err = s.opts.Sync.SearchTexts(r.Context(), currentUser(r.Context()).ID, query, body.MailboxID)
	}
	if err != nil {
		writeSearch(w, r, cache.Page{}, err)
		return
	}
	defer texts.Cancel()

	h := w.Header()
	h.Set("Content-Type", "application/x-ndjson")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would hold lines back
	stream := http.NewResponseController(w)
	lines := json.NewEncoder(w)
	send := func(l textLine) bool { return lines.Encode(l) == nil && stream.Flush() == nil }

	if !send(textLine{Accounts: texts.Accounts}) {
		return
	}
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	for {
		select {
		case e, open := <-texts.Events:
			if !open {
				switch err := texts.Err(); {
				case errors.Is(err, mailsync.ErrReplaced):
					send(textLine{Stopped: "replaced"})
				case errors.Is(err, mailsync.ErrLimit):
					send(textLine{Stopped: "limit"})
				}
				return
			}
			if !send(textLine{AccountID: e.AccountID, IDs: e.IDs, Done: e.Done, Error: e.Error, Incomplete: e.Incomplete}) {
				return
			}
		case <-ticker.C:
			if !s.sessionValid(r) || !send(textLine{}) {
				return
			}
		}
	}
}
