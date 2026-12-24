package server

import (
	"net/http"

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

// describeSender fills in what depends on the trust in the sender.
func (s *server) describeSender(r *http.Request, resp *messageResponse, m *mime.Message) error {
	account, err := s.opts.Accounts.Get(r.Context(), userID(r), resp.AccountID)
	if err != nil {
		return err
	}
	resp.SenderCheck = m.CheckSender(account.AuthServer)
	resp.Origin.ReturnPath = m.ReturnPath
	if c, ok := m.Checks(account.AuthServer); ok {
		resp.Origin.Server, resp.Origin.SPF, resp.Origin.DKIM, resp.Origin.DMARC = c.Server, c.SPF, c.DKIM, c.DMARC
	}
	if len(m.From) == 1 && len(m.RemoteImages) > 0 {
		resp.SenderListed, err = s.opts.Accounts.LoadsImages(r.Context(), userID(r), m.From[0].Addr)
	}
	return err
}

// getSource returns the original of a message as plain text, whatever is in it.
func (s *server) getSource(w http.ResponseWriter, r *http.Request) {
	l, err := s.opts.Mail.Locate(r.Context(), userID(r), pathID(r))
	if err != nil {
		messageError(w, err)
		return
	}
	raw, err := s.opts.Sync.Source(r.Context(), l)
	if err != nil {
		messageError(w, err)
		return
	}
	mediaType, inline := "text/plain; charset=utf-8", true
	if r.URL.Query().Get("download") == "1" {
		mediaType, inline = "application/octet-stream", false
	}
	writeData(w, mediaType, mime.Disposition(inline, "message.eml"), "no-store", raw)
}

// --- the server that checks senders ----------------------------------------------

// getAuthServer finds out how the mail server of an account signs its checks.
func (s *server) getAuthServer(w http.ResponseWriter, r *http.Request) {
	a, err := s.opts.Accounts.Get(r.Context(), userID(r), pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	found, err := s.opts.Sync.FindAuthServer(r.Context(), a.ID, a.UnnamedAuthServer())
	if err != nil {
		messageError(w, err)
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
	a, err := s.opts.Accounts.Get(r.Context(), userID(r), pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	if req.Server != "" {
		found, err := s.opts.Sync.FindAuthServer(r.Context(), a.ID, a.UnnamedAuthServer())
		if err != nil {
			messageError(w, err)
			return
		}
		if found.Server != req.Server {
			writeError(w, http.StatusConflict, phrase.OtherAuthServer.Say())
			return
		}
	}
	respond(w, http.StatusNoContent, nil, s.opts.Accounts.SetAuthServer(r.Context(), userID(r), a.ID, req.Server))
}

// --- images without asking ----------------------------------------------------------

// imageSender is an address. It is never part of a path, which may be logged.
type imageSender struct {
	Address string `json:"address"`
}

func (s *server) listImageSenders(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Accounts.ImageSenders(r.Context(), userID(r))
	respond(w, http.StatusOK, list, err)
}

func (s *server) addImageSender(w http.ResponseWriter, r *http.Request) {
	var req imageSender
	err := readJSON(w, r, &req)
	if err == nil {
		err = s.opts.Accounts.AddImageSender(r.Context(), userID(r), req.Address)
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) deleteImageSender(w http.ResponseWriter, r *http.Request) {
	var req imageSender
	err := readJSON(w, r, &req)
	if err == nil {
		err = s.opts.Accounts.RemoveImageSender(r.Context(), userID(r), req.Address)
	}
	respond(w, http.StatusNoContent, nil, err)
}
