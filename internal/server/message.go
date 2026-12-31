package server

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
)

// messageResponse is an opened message.
type messageResponse struct {
	ID        int64 `json:"id"`
	MailboxID int64 `json:"mailboxId"`
	// Ref is its Message-ID, which stays the same wherever it is moved. It can be empty.
	Ref       string         `json:"ref"`
	AccountID int64          `json:"accountId"`
	Subject   string         `json:"subject"`
	From      []mime.Address `json:"from"`
	To        []mime.Address `json:"to"`
	Cc        []mime.Address `json:"cc"`
	Date      string         `json:"date"` // RFC 3339
	Text      string         `json:"text"`
	// EarlierText are earlier messages that were below the text.
	EarlierText string `json:"earlierText"`
	// HTML is sanitized, and empty if there is none. Images have the address
	// "part:ID", "remote:N" or "missing:image", to be replaced with what the
	// endpoints for parts and images return. Only show it in a sandboxed frame.
	// Earlier messages begin with "<details><summary data-earlier></summary>".
	HTML         string               `json:"html"`
	RemoteImages int                  `json:"remoteImages"` // how many there are
	Attachments  []attachmentResponse `json:"attachments"`
	Incomplete   bool                 `json:"incomplete"` // damaged, or cut off at a limit
	// Draft means that it is in a folder for drafts, to go on with it. It is false if
	// the message cannot be replaced.
	Draft bool `json:"draft"`
	// Invitation means that there is more to load, see invitationView.
	Invitation bool `json:"invitation"`
	// SenderCheck says whether the message is really from its sender.
	SenderCheck mime.SenderCheck `json:"senderCheck"`
	// SenderListed means that images of this address are loaded without asking,
	// if the check says that it is real.
	SenderListed bool          `json:"senderListed"`
	Origin       messageOrigin `json:"origin"`
	// ListID is of the mailing list or newsletter, for making a rule of it.
	ListID string `json:"listId,omitempty"`
	// Unsubscribe is missing if the message is no newsletter, or if there is no way to end it.
	Unsubscribe *newsletter `json:"unsubscribe,omitempty"`
	// Protection is missing if the message is neither encrypted nor signed.
	Protection *pgp.Protection `json:"protection,omitempty"`
	// SenderKey is missing unless the message has a key of its sender that the user does not have yet.
	SenderKey *pgp.Offer `json:"senderKey,omitempty"`
}

type attachmentResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // as claimed by the sender
	Size int    `json:"size"` // bytes
}

type messageRef struct {
	Ref string `query:"ref"`
}

// messagePlace is where a message is now.
type messagePlace struct {
	ID        int64 `json:"id"`
	MailboxID int64 `json:"mailboxId"`
}

// findMessage looks for a message of the user by its Message-ID, for a task that was made of it.
func (s *server) findMessage(ctx context.Context, in messageRef) (out messagePlace, err error) {
	out.ID, out.MailboxID, err = s.opts.Mail.FindByMessageID(ctx, userID(ctx), in.Ref)
	return out, messageError(err)
}

// asking is may or mayShared.
type asking func(ctx context.Context, need access.Level, kind access.Kind, id int64) (access.Grant, error)

// locate finds a message that the user may read.
func (s *server) locate(ctx context.Context, may asking, id int64) (access.Grant, cache.Location, error) {
	g, err := may(ctx, access.Read, access.Message, id)
	if err != nil {
		return g, cache.Location{}, err
	}
	l, err := s.opts.Mail.Locate(ctx, g.Owner, id)
	return g, l, err
}

// openMessage finds and parses a message. The account in l belongs to the owner in g. An encrypted one is
// opened, if this login can.
func (s *server) openMessage(ctx context.Context, may asking, id int64) (g access.Grant, l cache.Location, m *mime.Message, err error) {
	g, l, m, _, err = s.openProtected(ctx, may, id)
	return g, l, m, err
}

// openProtected also says how a message is protected. Its keys are always those of the user who asks, also for what others share.
func (s *server) openProtected(ctx context.Context, may asking, id int64) (g access.Grant, l cache.Location, m *mime.Message, p pgp.Protection, err error) {
	if g, l, err = s.locate(ctx, may, id); err != nil {
		return g, l, nil, p, err
	}
	if m, err = s.opts.Sync.Open(ctx, l); err != nil {
		return g, l, m, p, forReader(g, err)
	}
	if m.Envelope.Kind == mime.NoEnvelope {
		return g, l, m, p, nil
	}
	session, user, err := s.session(ctx)
	if err != nil {
		return g, l, m, p, err
	}
	m, p, err = s.opts.PGP.Reveal(ctx, user, session, m)
	return g, l, m, p, err
}

func (s *server) getMessage(ctx context.Context, in byID) (messageResponse, error) {
	g, l, m, protection, err := s.openProtected(ctx, s.mayShared, in.ID)
	if err != nil {
		return messageResponse{}, messageError(err)
	}
	out := messageResponse{
		ID: l.ID, MailboxID: l.MailboxID, AccountID: l.AccountID, Ref: m.MessageID,
		Subject: m.Subject, From: m.From, To: m.To, Cc: m.Cc, Date: l.ReceivedAt,
		HTML: m.HTML, RemoteImages: len(m.RemoteImages),
		Attachments: []attachmentResponse{}, Incomplete: m.Incomplete, ListID: m.ListID(), Draft: l.Role == cache.Drafts && g.Level == access.Write && !g.Shared,
	}
	out.Text, out.EarlierText = m.Earlier()
	_, _, out.Invitation = m.Invitation()
	if err := s.describeSender(ctx, g.Owner, &out, m); err != nil {
		return out, messageError(err)
	}
	if l.Role == cache.Junk || m.Secret { // loading them tells the sender that the address is read, and maybe more
		out.SenderListed = false
	}
	if protection != (pgp.Protection{}) {
		out.Protection = &protection
	}
	if out.SenderKey, err = s.opts.PGP.Offered(ctx, userID(ctx), m); err != nil {
		return out, err
	}
	if out.Unsubscribe, err = s.describeNewsletter(ctx, g, l, m); err != nil {
		return out, messageError(err)
	}
	if !m.Date.IsZero() {
		out.Date = m.Date.UTC().Format(time.RFC3339)
	}
	for _, p := range m.Parts {
		if !p.Inline {
			out.Attachments = append(out.Attachments, attachmentResponse{ID: p.ID, Name: p.Name, Type: p.Type, Size: len(p.Data)})
		}
	}
	return out, nil
}

// messageOpened marks a message as read, unless the user has switched that off. If they
// may only read it, that is only remembered here.
// Reading it does not do that, because a GET request must not change anything:
// a link on any website can send one.
func (s *server) messageOpened(ctx context.Context, in byID) error {
	g, l, err := s.locate(ctx, s.mayShared, in.ID)
	if err != nil {
		return messageError(err)
	}
	p, err := s.opts.Auth.Preferences(ctx, userID(ctx))
	if err != nil || !p.MarkSeenOnOpen || l.Seen() {
		return err
	}
	if g.Level < access.Write {
		_, err := s.opts.Sync.MarkHere(ctx, g.Owner, userID(ctx), []int64{l.ID}, true)
		return err
	}
	change := s.opts.Sync.Act
	if g.Shared {
		change = func(ctx context.Context, r mailsync.Request) ([]mailsync.Result, error) {
			return s.changeShared(ctx, r, false)
		}
	}
	results, err := change(ctx, mailsync.Request{UserID: g.Owner, IDs: []int64{l.ID}, Action: mailsync.Seen})
	if err == nil {
		err = results[0].Err
	}
	if err != nil {
		// Some folders cannot be changed, for example.
		text, _ := explainAction(err)
		return refuse(http.StatusBadGateway, text)
	}
	return nil
}

type partOf struct {
	ID   int64  `path:"id"`
	Part string `path:"part"`
}

// getPart sends an attachment, or an image inside of a message.
func (s *server) getPart(w http.ResponseWriter, r *http.Request, in partOf) {
	_, _, m, err := s.openMessage(r.Context(), s.mayShared, in.ID)
	if err != nil {
		fail(w, messageError(err))
		return
	}
	for _, p := range m.Parts {
		if p.ID == in.Part {
			mediaType, image := mime.TypeOf(p.Data)
			writeData(w, mediaType, mime.Disposition(image, p.Name), "no-store", p.Data)
			return
		}
	}
	fail(w, cache.ErrNotFound)
}

type imageOf struct {
	ID int64  `path:"id"`
	N  string `path:"n"` // the number in "remote:N"
}

// getImage loads a remote image. Only images of the user's own messages can
// be named, so this cannot be used to fetch anything else.
func (s *server) getImage(w http.ResponseWriter, r *http.Request, in imageOf) {
	_, _, m, err := s.openMessage(r.Context(), s.mayShared, in.ID)
	if err != nil {
		fail(w, messageError(err))
		return
	}
	n, err := strconv.Atoi(in.N)
	if err != nil || n < 0 || n >= len(m.RemoteImages) {
		fail(w, cache.ErrNotFound)
		return
	}
	data, mediaType, err := s.opts.Images.Load(r.Context(), m.RemoteImages[n])
	if err != nil {
		// Not logged: the address belongs to the message.
		writeError(w, http.StatusBadGateway, phrase.ImageFailed.Say())
		return
	}
	writeData(w, mediaType, mime.Disposition(true, "image"), "no-store", data)
}

// writeData sends something that came from a stranger. The policy makes it
// harmless even if a browser were to show it as a page.
func writeData(w http.ResponseWriter, mediaType, disposition, cache string, data []byte) {
	h := w.Header()
	h.Set("Content-Type", mediaType)
	h.Set("Content-Disposition", disposition)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox; frame-ancestors 'none'")
	h.Set("Cache-Control", cache)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	w.Write(data) //nolint:errcheck
}

// messageError is for errors from opening a message. Those that explain does
// not know come from the connection.
func messageError(err error) error {
	if err == nil {
		return nil
	}
	if status, _ := explain(err); status != 0 {
		return err
	}
	slog.Warn("cannot open a message", "err", err)
	return refuse(http.StatusBadGateway, phrase.MessageUndelivered.Say())
}

// --- preferences -------------------------------------------------------------

func (s *server) getPreferences(ctx context.Context, _ none) (auth.Preferences, error) {
	return s.opts.Auth.Preferences(ctx, userID(ctx))
}

// updatePreferences changes the fields that are given.
func (s *server) updatePreferences(ctx context.Context, in with[partial[auth.Preferences]]) (auth.Preferences, error) {
	p, err := s.opts.Auth.Preferences(ctx, userID(ctx))
	was := p
	if err == nil {
		err = in.Body.over(&p)
	}
	// What was chosen before the administrator has set another limit can stay.
	for _, c := range [][2]int{{p.SyncFoldersMinutes, was.SyncFoldersMinutes}, {p.SyncDAVMinutes, was.SyncDAVMinutes}} {
		if err == nil && c[0] != c[1] && !s.opts.Accounts.AllowedPace(c[0]) {
			err = errBadRequest
		}
	}
	if err == nil {
		err = s.opts.Auth.SetPreferences(ctx, userID(ctx), p)
	}
	if err == nil {
		s.opts.Push.RemindersChanged(userID(ctx))
		if p.SyncFoldersMinutes != was.SyncFoldersMinutes {
			s.opts.Sync.PaceChanged(userID(ctx))
		}
		if p.SyncDAVMinutes != was.SyncDAVMinutes {
			s.opts.DAVSync.PaceChanged(userID(ctx))
		}
		if p.SyncFeedsMinutes != was.SyncFeedsMinutes {
			err = s.opts.Feeds.PaceChanged(ctx, userID(ctx), p.SyncFeedsMinutes)
		}
		s.opts.Events.Publish(userID(ctx), events.Event{Type: events.TypePreferencesChanged, Data: struct{}{}})
	}
	return p, err
}
