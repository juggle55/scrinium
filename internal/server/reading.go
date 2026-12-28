package server

import (
	"context"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/mime"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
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
	resp.SenderCheck = m.CheckSender(account.AuthServer())
	resp.Origin.ReturnPath = m.ReturnPath
	if c, ok := m.Checks(account.AuthServer()); ok {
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
	g, l, err := s.locate(r.Context(), s.mayShared, in.ID)
	if err == nil {
		raw, err = s.opts.Sync.Source(r.Context(), l)
		err = forReader(g, err)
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

// account returns an account with mail, and its owner.
func (s *server) account(ctx context.Context, need access.Level, id int64) (a accounts.Account, owner int64, err error) {
	g, err := s.may(ctx, need, access.Account, id)
	if err == nil {
		a, err = s.opts.Accounts.Get(ctx, g.Owner, id)
	}
	if err == nil && a.Mail == nil {
		err = accounts.ErrNotFound
	}
	return a, g.Owner, err
}

// getAuthServer finds out from the newest messages how the mail server of an account
// signs its checks of senders.
func (s *server) getAuthServer(ctx context.Context, in byID) (out mailsync.AuthServer, err error) {
	a, _, err := s.account(ctx, access.Read, in.ID)
	if err != nil {
		return out, err
	}
	out, err = s.opts.Sync.FindAuthServer(ctx, a.ID, a.UnnamedAuthServer())
	return out, messageError(err)
}

// confirmedServer is a name that the user trusts, or empty to end that.
type confirmedServer struct {
	Server string `json:"server"`
}

// setAuthServer only takes the name that was found: a wrong one would let anyone
// pretend to be someone else.
func (s *server) setAuthServer(ctx context.Context, in byIDWith[confirmedServer]) error {
	a, owner, err := s.account(ctx, access.Write, in.ID)
	if err != nil {
		return err
	}
	if in.Body.Server != "" {
		found, err := s.opts.Sync.FindAuthServer(ctx, a.ID, a.UnnamedAuthServer())
		if err != nil {
			return messageError(err)
		}
		if found.Server != in.Body.Server {
			return refuse(http.StatusConflict, phrase.OtherAuthServer.Say())
		}
	}
	return s.opts.Accounts.SetAuthServer(ctx, owner, a.ID, in.Body.Server)
}

// --- images without asking ----------------------------------------------------------

// imageSender is an address. It is never part of a path, which may be logged.
type imageSender struct {
	Address string `json:"address"`
}

// listImageSenders returns the addresses whose images are loaded without asking.
func (s *server) listImageSenders(ctx context.Context, _ none) ([]string, error) {
	return s.opts.Accounts.ImageSenders(ctx, userID(ctx))
}

func (s *server) addImageSender(ctx context.Context, in with[imageSender]) error {
	return s.opts.Accounts.AddImageSender(ctx, userID(ctx), in.Body.Address)
}

func (s *server) deleteImageSender(ctx context.Context, in with[imageSender]) error {
	return s.opts.Accounts.RemoveImageSender(ctx, userID(ctx), in.Body.Address)
}
