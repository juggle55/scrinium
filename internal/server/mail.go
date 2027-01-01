package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
	// minPlaces keeps the marks of a long list few.
	minPlaces = 50
)

func (s *server) listMailboxes(ctx context.Context, _ none) ([]cache.Mailbox, error) {
	return s.opts.Mail.Mailboxes(ctx, userID(ctx))
}

// pageOfMessages is the part of a list to load. Lists go on where Before says, which is
// in the page that came last.
type pageOfMessages struct {
	Before string `query:"before,omitempty"`
	// Until is where another page begins that is there already.
	Until string `query:"until,omitempty"`
	Limit *int   `query:"limit,omitempty"`
	// Places asks how long the whole list is, with a mark after each so many rows.
	Places *int `query:"places,omitempty"`
	// Grouped lists have one message of each conversation.
	Grouped bool `query:"grouped,omitempty"`
}

func (p pageOfMessages) part() (cache.Part, error) {
	part := cache.Part{Before: p.Before, Until: p.Until, Limit: defaultPageSize}
	if p.Limit != nil {
		part.Limit = min(*p.Limit, maxPageSize)
	}
	if p.Places != nil {
		part.Places = *p.Places
		if part.Places < minPlaces {
			return part, errBadRequest
		}
	}
	if part.Limit < 1 {
		return part, errBadRequest
	}
	return part, nil
}

type messagesOf struct {
	Mailbox int64 `query:"mailbox"`
	pageOfMessages
}

// mail is the cache as the user reads it. The methods take the owner, who can be someone
// else.
func (s *server) mail(ctx context.Context) *cache.Store { return s.opts.Mail.ReadBy(userID(ctx)) }

// listMessages returns a page of a folder, the newest messages first. Grouped lists
// have one message of each conversation.
func (s *server) listMessages(ctx context.Context, in messagesOf) (page cache.Page, err error) {
	part, err := in.part()
	if err != nil {
		return page, err
	}
	g, err := s.mayShared(ctx, access.Read, access.Mailbox, in.Mailbox)
	if err != nil {
		return page, err
	}
	page, err = s.mail(ctx).Messages(ctx, g.Owner, in.Mailbox, in.Grouped, part)
	s.opts.Sync.ShowPreviews(page.Messages)
	return page, err
}

// listViews counts what is unread in each view across accounts. Those that no account
// has are missing.
func (s *server) listViews(ctx context.Context, _ none) ([]cache.ViewSummary, error) {
	return s.opts.Mail.Views(ctx, userID(ctx))
}

type messagesInView struct {
	View cache.View `path:"view"`
	// Account limits the view to one account. 0 stands for all that are in use.
	Account int64 `query:"account"`
	pageOfMessages
}

// viewMessages is listMessages for a view across accounts, such as all inboxes.
func (s *server) viewMessages(ctx context.Context, in messagesInView) (page cache.Page, err error) {
	part, err := in.part()
	if err != nil {
		return page, err
	}
	owner, err := s.viewOwner(ctx, in.Account)
	if err != nil {
		return page, err
	}
	page, err = s.mail(ctx).View(ctx, owner, in.Account, in.View, in.Grouped, part)
	s.opts.Sync.ShowPreviews(page.Messages)
	return page, err
}

// viewOwner returns whose mail a view shows: that of the user, or the owner's of the
// account that they have chosen.
func (s *server) viewOwner(ctx context.Context, accountID int64) (owner int64, err error) {
	if accountID == 0 {
		return userID(ctx), nil
	}
	g, err := s.mayShared(ctx, access.Read, access.Mail, accountID)
	return g.Owner, err
}

// refreshAccounts looks for changes in all accounts now, and does not wait for it.
func (s *server) refreshAccounts(ctx context.Context, _ none) error {
	s.opts.Sync.SyncNow(userID(ctx))
	return nil
}

// getConversation lists the messages that belong together with one.
func (s *server) getConversation(ctx context.Context, in byID) (list []cache.ConversationMessage, err error) {
	g, err := s.mayShared(ctx, access.Read, access.Message, in.ID)
	if err == nil {
		list, err = s.mail(ctx).Conversation(ctx, g.Owner, in.ID)
	}
	messages := make([]cache.Message, 0, len(list))
	for _, m := range slices.Backward(list) { // the newest first
		messages = append(messages, m.Message)
	}
	s.opts.Sync.ShowPreviews(messages)
	return list, messageError(err)
}

// accountStatus says how the sync of an account is going.
func (s *server) accountStatus(ctx context.Context, in byID) (mailsync.Status, error) {
	_, err := s.may(ctx, access.Read, access.Account, in.ID)
	return s.opts.Sync.Status(in.ID), err
}

type liveEvents struct {
	// Page is a name that the window gives itself, see pageVisibility.
	Page string `query:"page,omitempty"`
}

// events streams changes to the browser as server-sent events. Whatever
// happened before the stream opened is not repeated. The browser knows from the
// state in the first event whether that was anything, and then reloads its data.
func (s *server) events(w http.ResponseWriter, r *http.Request, in liveEvents) {
	session, owner, err := s.session(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	ch, cancel := s.opts.Events.SubscribeSession(owner, session)
	defer cancel()
	state := s.opts.Events.State(owner) // after subscribing, or something could be in neither
	if !s.sessionValid(r.Context()) {   // it has ended in this very moment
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
	send := func(e events.Event) error {
		data, err := json.Marshal(e.Data)
		if err != nil {
			slog.Error("cannot send an event", "type", e.Type, "err", err)
			return err
		}
		_, err = fmt.Fprintf(w, "event: %s\nid: %s\ndata: %s\n\n", e.Type, e.State, data)
		return err
	}
	hello := func() error { return send(events.Event{Type: events.TypeHello, Data: struct{}{}, State: state}) }
	stream(s, w, r, "text/event-stream", hello, ch, send, comment("still here"))
}

// sessionValid tells whether a long-lived request may go on, since its user
// may have logged out meanwhile.
func (s *server) sessionValid(ctx context.Context) bool {
	_, _, err := s.opts.Auth.Authenticate(ctx, s.sessionToken(ctx))
	return !errors.Is(err, auth.ErrNoSession)
}
