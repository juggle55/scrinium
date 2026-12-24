package server

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
)

// messageResponse is an opened message.
type messageResponse struct {
	ID        int64          `json:"id"`
	MailboxID int64          `json:"mailboxId"`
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
	// Draft means that it is in a folder for drafts, to go on with it.
	Draft bool `json:"draft"`
	// Invitation means that there is more to load, see invitationView.
	Invitation bool `json:"invitation"`
	// SenderCheck says whether the message is really from its sender.
	SenderCheck mime.SenderCheck `json:"senderCheck"`
	// SenderListed means that images of this address are loaded without asking,
	// if the check says that it is real.
	SenderListed bool          `json:"senderListed"`
	Origin       messageOrigin `json:"origin"`
}

type attachmentResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // as claimed by the sender
	Size int    `json:"size"` // bytes
}

// locate finds a message that the user may read.
func (s *server) locate(r *http.Request, id int64) (access.Grant, cache.Location, error) {
	g, err := s.may(r.Context(), access.Read, access.Message, id)
	if err != nil {
		return g, cache.Location{}, err
	}
	l, err := s.opts.Mail.Locate(r.Context(), g.Owner, id)
	return g, l, err
}

// openMessage finds and parses a message. The account in l belongs to owner.
func (s *server) openMessage(r *http.Request, id int64) (owner int64, l cache.Location, m *mime.Message, err error) {
	g, l, err := s.locate(r, id)
	if err != nil {
		return 0, l, nil, err
	}
	m, err = s.opts.Sync.Open(r.Context(), l)
	return g.Owner, l, m, err
}

func (s *server) getMessage(w http.ResponseWriter, r *http.Request) {
	owner, l, m, err := s.openMessage(r, pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	resp := messageResponse{
		ID: l.ID, MailboxID: l.MailboxID, AccountID: l.AccountID,
		Subject: m.Subject, From: m.From, To: m.To, Cc: m.Cc, Date: l.ReceivedAt,
		HTML: m.HTML, RemoteImages: len(m.RemoteImages),
		Attachments: []attachmentResponse{}, Incomplete: m.Incomplete, Draft: l.Role == cache.Drafts,
	}
	resp.Text, resp.EarlierText = m.Earlier()
	_, _, resp.Invitation = m.Invitation()
	if err := s.describeSender(r, owner, &resp, m); err != nil {
		messageError(w, err)
		return
	}
	if !m.Date.IsZero() {
		resp.Date = m.Date.UTC().Format(time.RFC3339)
	}
	for _, p := range m.Parts {
		if !p.Inline {
			resp.Attachments = append(resp.Attachments, attachmentResponse{ID: p.ID, Name: p.Name, Type: p.Type, Size: len(p.Data)})
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// messageOpened marks a message as read, unless the user has switched that off or
// may only read it.
// Reading it does not do that, because a GET request must not change anything:
// a link on any website can send one.
func (s *server) messageOpened(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	g, l, err := s.locate(r, pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	p, err := s.opts.Auth.Preferences(ctx, userID(r.Context()))
	if err != nil {
		fail(w, err)
		return
	}
	if p.MarkSeenOnOpen && !l.Seen() && g.Level == access.Write {
		results, err := s.opts.Sync.Act(ctx, mailsync.Request{UserID: g.Owner, IDs: []int64{l.ID}, Action: mailsync.Seen})
		if err == nil {
			err = results[0].Err
		}
		if err != nil {
			// Some folders cannot be changed, for example.
			text, _ := explainAction(err)
			writeError(w, http.StatusBadGateway, text)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getPart(w http.ResponseWriter, r *http.Request) {
	_, _, m, err := s.openMessage(r, pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	for _, p := range m.Parts {
		if p.ID == r.PathValue("part") {
			mediaType, image := mime.TypeOf(p.Data)
			writeData(w, mediaType, mime.Disposition(image, p.Name), "no-store", p.Data)
			return
		}
	}
	messageError(w, cache.ErrNotFound)
}

// getImage loads a remote image. Only images of the user's own messages can
// be named, so this cannot be used to fetch anything else.
func (s *server) getImage(w http.ResponseWriter, r *http.Request) {
	_, _, m, err := s.openMessage(r, pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n >= len(m.RemoteImages) {
		messageError(w, cache.ErrNotFound)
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
func messageError(w http.ResponseWriter, err error) {
	if status, _ := explain(err); status != 0 {
		fail(w, err)
		return
	}
	slog.Warn("cannot open a message", "err", err)
	writeError(w, http.StatusBadGateway, phrase.MessageUndelivered.Say())
}

// --- preferences -------------------------------------------------------------

func (s *server) getPreferences(w http.ResponseWriter, r *http.Request) {
	p, err := s.opts.Auth.Preferences(r.Context(), userID(r.Context()))
	respond(w, http.StatusOK, p, err)
}

// updatePreferences changes the fields present in the request.
func (s *server) updatePreferences(w http.ResponseWriter, r *http.Request) {
	p, err := s.opts.Auth.Preferences(r.Context(), userID(r.Context()))
	if err == nil {
		err = readJSON(w, r, &p)
	}
	if err == nil {
		err = s.opts.Auth.SetPreferences(r.Context(), userID(r.Context()), p)
	}
	if err == nil {
		s.opts.Push.RemindersChanged(userID(r.Context()))
	}
	respond(w, http.StatusOK, p, err)
}
