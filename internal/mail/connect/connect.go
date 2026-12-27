// Package connect opens authenticated connections to mail servers and turns
// the many ways this can fail into errors a person can act on.
package connect

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"mime"
	"net"
	"strconv"
	"strings"
	"syscall"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/juggle55/scrinium/internal/mail/managesieve"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
)

// Security says how a connection is encrypted.
type Security string

const (
	TLS      Security = "tls"      // from the first byte
	StartTLS Security = "starttls" // upgraded after connecting; required, never skipped
	None     Security = "none"     // for test servers and servers on this machine
)

// Server is where and how to log in.
type Server struct {
	Host     string
	Port     int
	Security Security
	Username string
	Password string
	// Token, if set, replaces the password: it returns an access token for
	// XOAUTH2. refused is the one the server just refused, or empty. If there
	// is no other one, the same is returned again. An *Error is passed on.
	Token func(ctx context.Context, refused string) (string, error)
	token string // the one in use
}

// Kind is the broad reason a connection failed.
type Kind int

const (
	Other       Kind = iota
	Login            // the server refused the user name or password
	Certificate      // the certificate is not valid for this host
	Encryption       // encryption setting and server do not fit together
	NotFound         // the host name does not exist
	Refused          // nothing listens on the port
	Unreachable      // no network path to the host
	Timeout
	SignIn // the provider has ended the permission, the user must sign in again
)

// Error is a failed connection with a message meant for the user. It never
// contains the password.
type Error struct {
	Kind    Kind
	Message phrase.Text
	Err     error
}

func (e *Error) Error() string { return e.Message.String() }
func (e *Error) Unwrap() error { return e.Err }

// errNoStartTLS and errNoAuth are detected here rather than by the libraries.
var (
	errNoStartTLS = errors.New("server does not offer STARTTLS")
	errNoAuth     = errors.New("server does not offer password login")
	errNoXOAuth2  = errors.New("server does not offer XOAUTH2")
	errPlainToken = errors.New("tokens are never sent without encryption")
	errToken      = errors.New("server refused the access token")
)

// testRootCAs replaces the system's certificate authorities in tests.
var testRootCAs *x509.CertPool

// IMAP connects and logs in. ctx only covers this call, not the lifetime of
// the returned client. updates receives changes the server reports on its own
// and may be nil.
func IMAP(ctx context.Context, s Server, updates *imapclient.UnilateralDataHandler) (*imapclient.Client, error) {
	return withToken(ctx, s, func(s Server) (*imapclient.Client, error) { return s.imap(ctx, updates) })
}

func (s Server) imap(ctx context.Context, updates *imapclient.UnilateralDataHandler) (*imapclient.Client, error) {
	conn, stop, err := s.dial(ctx, "imap")
	if err != nil {
		return nil, s.explain(ctx, err)
	}
	defer stop()

	client, err := s.loginIMAP(conn, updates)
	if err != nil {
		conn.Close()
		return nil, s.explain(ctx, err)
	}
	useRev1(client)
	return client, nil
}

// useRev1 keeps to IMAP4rev1 where a server has both, as every client does that does not switch the
// new one on. go-imap begins to write names of folders in UTF-8 as soon as it sees IMAP4rev2, which
// Dovecot refuses before ENABLE. After it, go-imap still takes "&" for the start of UTF-7, so that
// one folder "Rock & Roll" would keep the account from syncing. IMAP4rev1 has UTF-7 everywhere.
func useRev1(c *imapclient.Client) {
	caps := c.Caps() // the set that go-imap looks at, and not a copy
	if !caps.Has(imap.CapIMAP4rev1) || !caps.Has(imap.CapIMAP4rev2) {
		return
	}
	for _, implied := range []imap.Cap{
		imap.CapNamespace, imap.CapUnselect, imap.CapUIDPlus, imap.CapESearch, imap.CapSearchRes, imap.CapEnable, imap.CapIdle,
		imap.CapSASLIR, imap.CapListExtended, imap.CapListStatus, imap.CapMove, imap.CapLiteralMinus, imap.CapStatusSize, imap.CapChildren,
	} {
		caps[implied] = struct{}{}
	}
	delete(caps, imap.CapIMAP4rev2)
}

func (s Server) loginIMAP(conn net.Conn, updates *imapclient.UnilateralDataHandler) (*imapclient.Client, error) {
	options := &imapclient.Options{
		TLSConfig:             s.tlsConfig("imap"),
		UnilateralDataHandler: updates,
		WordDecoder:           &mime.WordDecoder{CharsetReader: charset.Reader},
	}
	var client *imapclient.Client
	if s.Security == StartTLS {
		var err error
		if client, err = imapclient.NewStartTLS(conn, options); err != nil {
			if refused := (*imap.Error)(nil); errors.As(err, &refused) {
				return nil, errNoStartTLS
			}
			return nil, err
		}
	} else {
		client = imapclient.New(conn, options)
		if err := client.WaitGreeting(); err != nil {
			return nil, err
		}
	}

	caps := client.Caps()
	switch {
	case s.Token != nil && !caps.Has(imap.AuthCap(xoauth2)):
		return nil, errNoXOAuth2
	case s.Token != nil:
		return client, client.Authenticate(tokenLogin{s})
	case caps.Has(imap.AuthCap(sasl.Plain)):
		// Unlike LOGIN, this is defined for passwords outside ASCII.
		return client, client.Authenticate(sasl.NewPlainClient("", s.Username, s.Password))
	case caps.Has(imap.CapLoginDisabled):
		return nil, errNoAuth
	default:
		return client, client.Login(s.Username, s.Password).Wait()
	}
}

// SMTP connects and logs in. ctx only covers this call, not the lifetime of
// the returned client.
func SMTP(ctx context.Context, s Server) (*smtp.Client, error) {
	return withToken(ctx, s, func(s Server) (*smtp.Client, error) { return s.smtp(ctx) })
}

func (s Server) smtp(ctx context.Context) (*smtp.Client, error) {
	conn, stop, err := s.dial(ctx, "")
	if err != nil {
		return nil, s.explain(ctx, err)
	}
	defer stop()

	client, err := s.loginSMTP(conn)
	if err != nil {
		conn.Close()
		return nil, s.explain(ctx, err)
	}
	return client, nil
}

func (s Server) loginSMTP(conn net.Conn) (*smtp.Client, error) {
	var client *smtp.Client
	if s.Security != StartTLS {
		client = smtp.NewClient(conn)
	} else {
		var err error
		if client, err = smtp.NewClientStartTLS(conn, s.tlsConfig("")); err != nil {
			// The library has no error value for this.
			if strings.Contains(err.Error(), "doesn't support STARTTLS") {
				return nil, errNoStartTLS
			}
			return nil, err
		}
	}
	// SupportsAuth hides errors of the greeting, so greet first.
	if err := client.Hello("localhost"); err != nil {
		return nil, err
	}
	return client, s.authSMTP(client)
}

func (s Server) authSMTP(client *smtp.Client) error {
	switch {
	case s.Token != nil && !client.SupportsAuth(xoauth2):
		return errNoXOAuth2
	case s.Token != nil:
		return client.Auth(tokenLogin{s})
	case client.SupportsAuth(sasl.Plain):
		return client.Auth(sasl.NewPlainClient("", s.Username, s.Password))
	case client.SupportsAuth(sasl.Login):
		return client.Auth(sasl.NewLoginClient(s.Username, s.Password))
	default:
		return errNoAuth
	}
}

// Sieve connects to the server for scripts and logs in, always with a password. ctx covers the
// whole time that the client is used: it closes the connection when it ends.
func Sieve(ctx context.Context, s Server) (*managesieve.Client, error) {
	conn, _, err := s.dial(ctx, "")
	if err != nil {
		return nil, s.explain(ctx, err)
	}
	client, err := s.loginSieve(conn)
	if err != nil {
		conn.Close()
		return nil, s.explain(ctx, err)
	}
	return client, nil
}

func (s Server) loginSieve(conn net.Conn) (*managesieve.Client, error) {
	client, err := managesieve.New(conn)
	if err != nil {
		return nil, err
	}
	if s.Security == StartTLS {
		if err := client.StartTLS(s.tlsConfig("")); err != nil {
			return nil, err
		}
	}
	if !client.OffersPlain() {
		return nil, errNoAuth
	}
	return client, client.Login(s.Username, s.Password)
}

// dial opens the connection, including the TLS handshake for Security TLS.
// Until stop is called, the connection is closed when ctx ends, which also
// aborts reads inside the mail libraries.
func (s Server) dial(ctx context.Context, alpn string) (conn net.Conn, stop func() bool, err error) {
	var d net.Dialer
	conn, err = d.DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return nil, nil, err
	}
	if s.Security == TLS {
		tlsConn := tls.Client(conn, s.tlsConfig(alpn))
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, nil, err
		}
		conn = tlsConn
	}
	return conn, context.AfterFunc(ctx, func() { conn.Close() }), nil
}

func (s Server) tlsConfig(alpn string) *tls.Config {
	cfg := &tls.Config{ServerName: s.Host, RootCAs: testRootCAs}
	if alpn != "" {
		cfg.NextProtos = []string{alpn}
	}
	return cfg
}

// explain turns err into an *Error.
func (s Server) explain(ctx context.Context, err error) *Error {
	e := &Error{Err: err}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))

	var (
		dnsErr   *net.DNSError
		certErr  *tls.CertificateVerificationError
		plainErr tls.RecordHeaderError
		alertErr tls.AlertError
		netErr   net.Error
		imapErr  *imap.Error
		smtpErr  *smtp.SMTPError
		sieveErr *managesieve.Refused
	)
	switch {
	case errors.Is(err, errNoStartTLS), errors.Is(err, managesieve.ErrNoStartTLS):
		e.Kind, e.Message = Encryption, phrase.NoStartTLS.Say()
	case errors.Is(err, errNoAuth):
		e.Kind, e.Message = Encryption, phrase.NoPasswordLogin.Say()
	case errors.Is(err, errNoXOAuth2):
		e.Kind, e.Message = Encryption, phrase.NoTokenLogin.Say()
	case errors.Is(err, errPlainToken):
		e.Kind, e.Message = Encryption, phrase.TokenUnencrypted.Say()
	case errors.As(err, &imapErr) && NotConnected(imapErr):
		e.Kind, e.Message, e.Err = Other, phrase.MailboxNotOpened.Say(), ErrNotConnected
	case errors.Is(err, errToken):
		e.Kind, e.Message = Login, phrase.LoginRefused.Say()
	case errors.As(err, &certErr):
		e.Kind, e.Message = Certificate, phrase.BadCertificate.Say(s.clean(certErr.Err.Error()))
	case errors.As(err, &plainErr):
		e.Kind, e.Message = Encryption, phrase.NoTLS.Say()
	case errors.As(err, &alertErr):
		e.Kind, e.Message = Encryption, phrase.TLSFailed.Say(alertErr.Error())
	case errors.As(err, &imapErr) && (imapErr.Type != imap.StatusResponseTypeNo || imapErr.Code == imap.ResponseCodeUnavailable):
		e.Kind, e.Message = Other, phrase.Join(phrase.NoLoginNow.Say(), s.Quote(imapErr.Text))
	case errors.As(err, &imapErr):
		e.Kind, e.Message = Login, phrase.Join(phrase.LoginRefused.Say(), s.Quote(imapErr.Text))
	case errors.As(err, &smtpErr) && smtpErr.Code >= 500:
		e.Kind, e.Message = Login, phrase.Join(phrase.LoginRefused.Say(), s.Quote(smtpErr.Message))
	case errors.As(err, &smtpErr):
		e.Kind, e.Message = Other, phrase.Join(phrase.NoLoginNow.Say(), s.Quote(smtpErr.Message))
	case errors.As(err, &sieveErr) && (sieveErr.Bye || sieveErr.Code == "TRYLATER"):
		e.Kind, e.Message = Other, phrase.Join(phrase.NoLoginNow.Say(), s.Quote(sieveErr.Text))
	case errors.As(err, &sieveErr):
		e.Kind, e.Message = Login, phrase.Join(phrase.LoginRefused.Say(), s.Quote(sieveErr.Text))
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
		e.Kind, e.Message = NotFound, phrase.NoSuchHost.Say(s.Host)
	case errors.Is(err, syscall.ECONNREFUSED):
		e.Kind, e.Message = Refused, phrase.NothingAnswers.Say(addr)
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		e.Kind, e.Message = Unreachable, phrase.HostUnreachable.Say(s.Host)
	case ctx.Err() != nil, errors.As(err, &netErr) && netErr.Timeout():
		e.Kind, e.Message = Timeout, phrase.NoAnswerInTime.Say(addr)
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET), errors.Is(err, net.ErrClosed):
		e.Kind, e.Message = Encryption, phrase.ConnectionClosed.Say()
	default:
		e.Kind, e.Message = Other, phrase.ConnectionFailed.Say(s.clean(err.Error()))
	}
	return e
}

// Quote formats what the server said. Providers put useful hints there, such
// as that an app password is required.
func (s Server) Quote(text string) phrase.Text {
	if text = s.clean(text); text == "" {
		return nil
	}
	return phrase.ItSays.Say(text)
}

// clean makes text from a server safe to show: one short line, and nothing at
// all if it repeats the password or token.
func (s Server) clean(text string) string { return quote.Line(text, s.Password, s.token) }
