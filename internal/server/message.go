package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

type messageResponse struct {
	ID        int64          `json:"id"`
	MailboxID int64          `json:"mailboxId"`
	AccountID int64          `json:"accountId"`
	Subject   string         `json:"subject"`
	From      []mime.Address `json:"from"`
	To        []mime.Address `json:"to"`
	Cc        []mime.Address `json:"cc"`
	Date      string         `json:"date"`
	Text      string         `json:"text"`
	// HTML is sanitized. Image addresses are "part:ID" and "remote:N", to be
	// replaced with what the endpoints for parts and images return.
	HTML         string               `json:"html"`
	RemoteImages int                  `json:"remoteImages"` // how many there are
	Attachments  []attachmentResponse `json:"attachments"`
	Incomplete   bool                 `json:"incomplete"` // damaged, or cut off at a limit
}

type attachmentResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // as claimed by the sender
	Size int    `json:"size"`
}

// openMessage finds and parses the message in the path.
func (s *server) openMessage(r *http.Request) (cache.Location, *mime.Message, error) {
	return s.openMessageID(r, pathID(r))
}

func (s *server) openMessageID(r *http.Request, id int64) (cache.Location, *mime.Message, error) {
	l, err := s.opts.Mail.Locate(r.Context(), currentUser(r.Context()).ID, id)
	if err != nil {
		return l, nil, err
	}
	m, err := s.opts.Sync.Open(r.Context(), l)
	return l, m, err
}

func (s *server) getMessage(w http.ResponseWriter, r *http.Request) {
	l, m, err := s.openMessage(r)
	if err != nil {
		messageError(w, err)
		return
	}
	resp := messageResponse{
		ID: l.ID, MailboxID: l.MailboxID, AccountID: l.AccountID,
		Subject: m.Subject, From: m.From, To: m.To, Cc: m.Cc, Date: l.ReceivedAt,
		Text: m.Text, HTML: m.HTML, RemoteImages: len(m.RemoteImages),
		Attachments: []attachmentResponse{}, Incomplete: m.Incomplete,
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

// messageOpened marks a message as read, unless the user has switched that off.
// Reading it does not do that, because a GET request must not change anything:
// a link on any website can send one.
func (s *server) messageOpened(w http.ResponseWriter, r *http.Request) {
	ctx, userID := r.Context(), currentUser(r.Context()).ID
	l, err := s.opts.Mail.Locate(ctx, userID, pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	p, err := s.loadPreferences(ctx)
	if err != nil {
		internalError(w, err)
		return
	}
	if p.MarkSeenOnOpen && !l.Seen() {
		results, err := s.opts.Sync.Act(ctx, mailsync.Request{UserID: userID, IDs: []int64{l.ID}, Action: mailsync.Seen})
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
	_, m, err := s.openMessage(r)
	if err != nil {
		messageError(w, err)
		return
	}
	for _, p := range m.Parts {
		if p.ID == r.PathValue("part") {
			mediaType, image := mime.TypeOf(p.Data)
			writeData(w, mediaType, mime.Disposition(image, p.Name), p.Data)
			return
		}
	}
	messageError(w, cache.ErrNotFound)
}

// getImage loads a remote image. Only images of the user's own messages can
// be named, so this cannot be used to fetch anything else.
func (s *server) getImage(w http.ResponseWriter, r *http.Request) {
	_, m, err := s.openMessage(r)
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
		writeError(w, http.StatusBadGateway, "This image cannot be loaded.")
		return
	}
	writeData(w, mediaType, mime.Disposition(true, "image"), data)
}

// writeData sends something that came from a stranger. The policy makes it
// harmless even if a browser were to show it as a page.
func writeData(w http.ResponseWriter, mediaType, disposition string, data []byte) {
	h := w.Header()
	h.Set("Content-Type", mediaType)
	h.Set("Content-Disposition", disposition)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(data)))
	w.Write(data) //nolint:errcheck
}

func messageError(w http.ResponseWriter, err error) {
	var connErr *connect.Error
	switch {
	case errors.Is(err, cache.ErrNotFound):
		writeError(w, http.StatusNotFound, "This message does not exist.")
	case errors.Is(err, mailsync.ErrGone):
		writeError(w, http.StatusNotFound, "This message is no longer on the server. It may have been moved or deleted.")
	case errors.Is(err, mailsync.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "This message is larger than 50 MB, which is more than Scrinium can open.")
	case errors.As(err, &connErr):
		writeError(w, http.StatusBadGateway, connErr.Message)
	case accounts.Explain(err) != "", errors.Is(err, accounts.ErrNotFound):
		accountError(w, err)
	default:
		slog.Warn("cannot open a message", "err", err)
		writeError(w, http.StatusBadGateway, "The mail server did not deliver the message.")
	}
}

// --- preferences -------------------------------------------------------------

type preferences struct {
	MarkSeenOnOpen bool `json:"markSeenOnOpen"`
}

func (s *server) loadPreferences(ctx context.Context) (p preferences, err error) {
	err = s.opts.DB.QueryRowContext(ctx, `SELECT mark_seen_on_open FROM users WHERE id = ?`, currentUser(ctx).ID).Scan(&p.MarkSeenOnOpen)
	return p, err
}

func (s *server) getPreferences(w http.ResponseWriter, r *http.Request) {
	p, err := s.loadPreferences(r.Context())
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// updatePreferences changes the fields present in the request.
func (s *server) updatePreferences(w http.ResponseWriter, r *http.Request) {
	p, err := s.loadPreferences(r.Context())
	if err != nil {
		internalError(w, err)
		return
	}
	if err := readJSON(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if _, err := s.opts.DB.ExecContext(r.Context(), `UPDATE users SET mark_seen_on_open = ? WHERE id = ?`,
		p.MarkSeenOnOpen, currentUser(r.Context()).ID); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
