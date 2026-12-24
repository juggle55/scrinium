package server

import (
	"context"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
)

// messageOrigin is what is known about where a message comes from.
type messageOrigin struct {
	ReturnPath string `json:"returnPath"`
	// Server is the user's own mail server, whose results these are. Without it,
	// they are empty: anyone can write them into a message.
	Server string `json:"server"`
	SPF    string `json:"spf"`
	DKIM   string `json:"dkim"`
	DMARC  string `json:"dmarc"`
}

// describeSender fills in what depends on the trust in the sender. The mail server
// that checks senders is that of the account and its owner, but whose images are
// loaded is up to the user.
func (s *server) describeSender(ctx context.Context, owner int64, resp *messageResponse, m *mime.Message) error {
	account, err := s.opts.Accounts.Get(ctx, owner, resp.AccountID)
	if err != nil {
		return err
	}
	resp.SenderCheck = m.CheckSender(account.AuthServer)
	resp.Origin.ReturnPath = m.ReturnPath
	if c, ok := m.Checks(account.AuthServer); ok {
		resp.Origin.Server, resp.Origin.SPF, resp.Origin.DKIM, resp.Origin.DMARC = c.Server, c.SPF, c.DKIM, c.DMARC
	}
	if len(m.From) == 1 && len(m.RemoteImages) > 0 {
		resp.SenderListed, err = s.opts.Accounts.LoadsImages(ctx, userID(ctx), m.From[0].Addr)
	}
	return err
}

type sourceOf struct {
	ID       int64 `path:"id"`
	Download bool  `query:"download,omitempty"` // as a file, instead of something to look at
}

// getSource returns the original of a message as plain text, whatever is in it.
func (s *server) getSource(w http.ResponseWriter, r *http.Request, in sourceOf) {
	var raw []byte
	_, l, err := s.locate(r.Context(), in.ID)
	if err == nil {
		raw, err = s.opts.Sync.Source(r.Context(), l)
	}
	if err != nil {
		fail(w, messageError(err))
		return
	}
	mediaType, inline := "text/plain; charset=utf-8", true
	if in.Download {
		mediaType, inline = "application/octet-stream", false
	}
	writeData(w, mediaType, mime.Disposition(inline, "message.eml"), "no-store", raw)
}

// --- the server that checks senders ----------------------------------------------

// account returns the account in the path, and its owner.
func (s *server) account(r *http.Request, need access.Level) (a accounts.Account, owner int64, err error) {
	g, err := s.may(r.Context(), need, access.Account, pathID(r))
	if err == nil {
		a, err = s.opts.Accounts.Get(r.Context(), g.Owner, pathID(r))
	}
	return a, g.Owner, err
}

// getAuthServer finds out how the mail server of an account signs its checks.
func (s *server) getAuthServer(w http.ResponseWriter, r *http.Request) {
	a, _, err := s.account(r, access.Read)
	if err != nil {
		fail(w, err)
		return
	}
	found, err := s.opts.Sync.FindAuthServer(r.Context(), a.ID, a.UnnamedAuthServer())
	if err != nil {
		fail(w, messageError(err))
		return
	}
	writeJSON(w, http.StatusOK, found)
}

// confirmedServer is a name that the user trusts, or empty to end that.
type confirmedServer struct {
	Server string `json:"server"`
}

// setAuthServer only takes the name that was found: a wrong one would let anyone
// pretend to be someone else.
func (s *server) setAuthServer(w http.ResponseWriter, r *http.Request) {
	var req confirmedServer
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	a, owner, err := s.account(r, access.Write)
	if err != nil {
		fail(w, err)
		return
	}
	if req.Server != "" {
		found, err := s.opts.Sync.FindAuthServer(r.Context(), a.ID, a.UnnamedAuthServer())
		if err != nil {
			fail(w, messageError(err))
			return
		}
		if found.Server != req.Server {
			writeError(w, http.StatusConflict, phrase.OtherAuthServer.Say())
			return
		}
	}
	respond(w, http.StatusNoContent, nil, s.opts.Accounts.SetAuthServer(r.Context(), owner, a.ID, req.Server))
}

// --- images without asking ----------------------------------------------------------

// imageSender is an address. It is never part of a path, which may be logged.
type imageSender struct {
	Address string `json:"address"`
}

func (s *server) listImageSenders(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Accounts.ImageSenders(r.Context(), userID(r.Context()))
	respond(w, http.StatusOK, list, err)
}

func (s *server) addImageSender(w http.ResponseWriter, r *http.Request) {
	var req imageSender
	err := readJSON(w, r, &req)
	if err == nil {
		err = s.opts.Accounts.AddImageSender(r.Context(), userID(r.Context()), req.Address)
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) deleteImageSender(w http.ResponseWriter, r *http.Request) {
	var req imageSender
	err := readJSON(w, r, &req)
	if err == nil {
		err = s.opts.Accounts.RemoveImageSender(r.Context(), userID(r.Context()), req.Address)
	}
	respond(w, http.StatusNoContent, nil, err)
}
