package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

func (s *server) listMailboxes(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Mail.Mailboxes(r.Context(), userID(r.Context()))
	respond(w, http.StatusOK, list, err)
}

func (s *server) listMessages(w http.ResponseWriter, r *http.Request) {
	mailboxID, err := strconv.ParseInt(r.URL.Query().Get("mailbox"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, phrase.Untranslated("mailbox must be a number"))
		return
	}
	var page cache.Page
	var g access.Grant
	limit, err := pageSize(r)
	if err == nil {
		g, err = s.may(r.Context(), access.Read, access.Mailbox, mailboxID)
	}
	if err == nil {
		page, err = s.opts.Mail.Messages(r.Context(), g.Owner, mailboxID, isGrouped(r), r.URL.Query().Get("before"), limit)
	}
	respond(w, http.StatusOK, page, err)
}

func (s *server) unifiedInbox(w http.ResponseWriter, r *http.Request) {
	var page cache.Page
	limit, err := pageSize(r)
	if err == nil {
		page, err = s.opts.Mail.UnifiedInbox(r.Context(), userID(r.Context()), isGrouped(r), r.URL.Query().Get("before"), limit)
	}
	respond(w, http.StatusOK, page, err)
}

// isGrouped tells whether a list should have one entry per conversation.
func isGrouped(r *http.Request) bool { return r.URL.Query().Get("grouped") == "1" }

// getConversation lists the messages that belong together with one.
func (s *server) getConversation(w http.ResponseWriter, r *http.Request) {
	g, err := s.may(r.Context(), access.Read, access.Message, pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	list, err := s.opts.Mail.Conversation(r.Context(), g.Owner, pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func pageSize(r *http.Request) (int, error) {
	text := r.URL.Query().Get("limit")
	if text == "" {
		return defaultPageSize, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return 0, errBadRequest
	}
	return min(n, maxPageSize), nil
}

func (s *server) accountStatus(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	_, err := s.may(r.Context(), access.Read, access.Account, id)
	respond(w, http.StatusOK, s.opts.Sync.Status(id), err)
}

type liveEvents struct {
	// Page is a name that the window gives itself, see pageVisibility.
	Page string `query:"page,omitempty"`
}

// events streams changes to the browser as server-sent events. Whatever
// happened before the stream opened is not repeated, so the browser reloads
// its data on every (re)connect.
func (s *server) events(w http.ResponseWriter, r *http.Request, in liveEvents) {
	session, owner, err := s.session(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	ch, cancel := s.opts.Events.SubscribeSession(owner, session)
	defer cancel()
	if !s.sessionValid(r.Context()) { // it has ended in this very moment
		fail(w, auth.ErrNoSession)
		return
	}
	if in.Page != "" && len(in.Page) <= maxPageName {
		defer s.opts.Events.OpenPage(userID(r.Context()), in.Page)()
	}
	comment := func(text string) func() error {
		return func() error {
			_, err := io.WriteString(w, ": "+text+"\n\n")
			return err
		}
	}
	stream(s, w, r, "text/event-stream", comment("connected"), ch, func(e events.Event) error {
		data, err := json.Marshal(e.Data)
		if err != nil {
			slog.Error("cannot send an event", "type", e.Type, "err", err)
			return err
		}
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data)
		return err
	}, comment("still here"))
}

// sessionValid tells whether a long-lived request may go on, since its user
// may have logged out meanwhile.
func (s *server) sessionValid(ctx context.Context) bool {
	_, _, err := s.opts.Auth.Authenticate(ctx, s.sessionToken(ctx))
	return !errors.Is(err, auth.ErrNoSession)
}
