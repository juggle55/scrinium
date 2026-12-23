package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/search"
)

const maxKeep = 1000

// search is a POST request so that search terms do not end up in the logs of
// proxies. Never log them here either.
func (s *server) search(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Query     string  `json:"query"`
		MailboxID int64   `json:"mailboxId"` // 0 searches everywhere
		TimeZone  string  `json:"timeZone"`  // like Europe/Berlin
		Before    string  `json:"before"`
		Limit     int     `json:"limit"`
		Keep      []int64 `json:"keep"` // messages that stay in the results
	}
	if readJSON(w, r, &body) != nil || body.Limit < 0 || len(body.Keep) > maxKeep {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	zone, err := time.LoadLocation(body.TimeZone)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unknown time zone")
		return
	}
	if body.Limit == 0 {
		body.Limit = defaultPageSize
	}
	var page cache.Page
	query, err := search.Parse(body.Query, zone)
	if err == nil {
		scope := cache.Scope{MailboxID: body.MailboxID, Keep: body.Keep}
		page, err = s.opts.Mail.Search(r.Context(), currentUser(r.Context()).ID, query, scope, body.Before, min(body.Limit, maxPageSize))
	}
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
