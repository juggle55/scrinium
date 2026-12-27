package connect

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
)

const user, password = "alice@example.test", "pässword"

// certificate returns a certificate for 127.0.0.1 and example.com, and trusts
// it for the duration of the test if trust is set.
func certificate(t *testing.T, trust bool) *tls.Config {
	t.Helper()
	srv := httptest.NewTLSServer(nil)
	defer srv.Close()
	if trust {
		testRootCAs = x509.NewCertPool()
		testRootCAs.AddCert(srv.Certificate())
		t.Cleanup(func() { testRootCAs = nil })
	}
	return &tls.Config{Certificates: srv.TLS.Certificates}
}

func listen(t *testing.T, implicit *tls.Config) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if implicit != nil {
		return tls.NewListener(l, implicit)
	}
	return l
}

func server(l net.Listener, sec Security) Server {
	return Server{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Security: sec, Username: user, Password: password}
}

func startIMAP(t *testing.T, l net.Listener, startTLS *tls.Config, insecureAuth bool) {
	mem := imapmemserver.New()
	mem.AddUser(imapmemserver.NewUser(user, password))
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}},
		TLSConfig:    startTLS,
		InsecureAuth: insecureAuth,
		Logger:       log.New(io.Discard, "", 0),
	})
	go srv.Serve(l) //nolint:errcheck
	t.Cleanup(func() { srv.Close() })
}

type smtpBackend struct{}

func (smtpBackend) NewSession(*smtp.Conn) (smtp.Session, error) { return smtpSession{}, nil }

type smtpSession struct{}

func (smtpSession) Reset()                               {}
func (smtpSession) Logout() error                        { return nil }
func (smtpSession) Mail(string, *smtp.MailOptions) error { return nil }
func (smtpSession) Rcpt(string, *smtp.RcptOptions) error { return nil }
func (smtpSession) Data(io.Reader) error                 { return nil }
func (smtpSession) AuthMechanisms() []string             { return []string{sasl.Plain} }
func (smtpSession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, u, p string) error {
		if u != user || p != password {
			// Some servers really do echo what they got.
			return &smtp.SMTPError{Code: 535, Message: "App password required, got " + p}
		}
		return nil
	}), nil
}

func startSMTP(t *testing.T, l net.Listener, startTLS *tls.Config, insecureAuth bool) {
	srv := smtp.NewServer(smtpBackend{})
	srv.Domain = "test"
	srv.TLSConfig = startTLS
	srv.AllowInsecureAuth = insecureAuth
	srv.ErrorLog = log.New(io.Discard, "", 0)
	go srv.Serve(l) //nolint:errcheck
	t.Cleanup(func() { srv.Close() })
}

// protocols runs a test for IMAP and SMTP alike.
var protocols = []struct {
	name    string
	start   func(t *testing.T, l net.Listener, startTLS *tls.Config, insecureAuth bool)
	connect func(ctx context.Context, s Server) error
}{
	{"imap", startIMAP, connectIMAP},
	{"smtp", startSMTP, connectSMTP},
	{"sieve", startSieve, connectSieve},
}

func connectIMAP(ctx context.Context, s Server) error {
	c, err := IMAP(ctx, s, nil)
	if err == nil {
		c.Close()
	}
	return err
}

func connectSMTP(ctx context.Context, s Server) error {
	c, err := SMTP(ctx, s)
	if err == nil {
		c.Close()
	}
	return err
}

func connectSieve(ctx context.Context, s Server) error {
	c, err := Sieve(ctx, s)
	if err == nil {
		c.Close()
	}
	return err
}

// startSieve starts a server that knows the login and nothing else.
func startSieve(t *testing.T, l net.Listener, startTLS *tls.Config, insecureAuth bool) {
	serve := func(conn net.Conn) {
		defer func() { conn.Close() }()
		_, secure := conn.(*tls.Conn)
		in := bufio.NewReader(conn)
		caps := func() {
			sasl, offer := "", ""
			if secure || insecureAuth {
				sasl = "PLAIN"
			}
			if !secure && startTLS != nil {
				offer = "\"STARTTLS\"\r\n"
			}
			fmt.Fprintf(conn, "\"SIEVE\" \"fileinto\"\r\n\"SASL\" \"%s\"\r\n%sOK\r\n", sasl, offer)
		}
		caps()
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			switch command, rest, _ := strings.Cut(strings.TrimSpace(line), " "); command {
			case "STARTTLS":
				io.WriteString(conn, "OK\r\n") //nolint:errcheck
				conn = tls.Server(conn, startTLS)
				in, secure = bufio.NewReader(conn), true
				caps()
			case "AUTHENTICATE":
				got, _ := base64.StdEncoding.DecodeString(strings.Trim(strings.TrimPrefix(rest, `"PLAIN" `), `"`))
				if string(got) == "\x00"+user+"\x00"+password {
					io.WriteString(conn, "OK\r\n") //nolint:errcheck
				} else {
					fmt.Fprintf(conn, "NO \"App password required, got %s\"\r\n", bytes.TrimPrefix(got, []byte("\x00"+user+"\x00")))
				}
			case "CAPABILITY":
				caps()
			default:
				return
			}
		}
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
}

func wantKind(t *testing.T, err error, kind Kind, text string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if e.Kind != kind || !strings.Contains(e.Message.String(), text) {
		t.Errorf("kind = %d, message = %q (cause %v), want kind %d with %q", e.Kind, e.Message, e.Err, kind, text)
	}
}

func TestConnect(t *testing.T) {
	for _, p := range protocols {
		t.Run(p.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			t.Run("tls", func(t *testing.T) {
				l := listen(t, certificate(t, true))
				p.start(t, l, nil, false)
				if err := p.connect(ctx, server(l, TLS)); err != nil {
					t.Error(err)
				}
				wrong := server(l, TLS)
				wrong.Password = "wrong-one"
				err := p.connect(ctx, wrong)
				wantKind(t, err, Login, "refused the login")
				if strings.Contains(err.Error(), wrong.Password) {
					t.Errorf("message repeats the password: %v", err)
				}
			})
			t.Run("starttls", func(t *testing.T) {
				l := listen(t, nil)
				p.start(t, l, certificate(t, true), false)
				if err := p.connect(ctx, server(l, StartTLS)); err != nil {
					t.Error(err)
				}
				wantKind(t, p.connect(ctx, server(l, None)), Encryption, "does not allow password login")
			})
			t.Run("unencrypted", func(t *testing.T) {
				l := listen(t, nil)
				p.start(t, l, nil, true)
				if err := p.connect(ctx, server(l, None)); err != nil {
					t.Error(err)
				}
				// Never fall back to sending the password in the clear.
				wantKind(t, p.connect(ctx, server(l, StartTLS)), Encryption, "STARTTLS")
				wantKind(t, p.connect(ctx, server(l, TLS)), Encryption, "does not speak TLS")
			})
			t.Run("untrusted certificate", func(t *testing.T) {
				cfg := certificate(t, false)
				l := listen(t, cfg)
				p.start(t, l, nil, false)
				wantKind(t, p.connect(ctx, server(l, TLS)), Certificate, "certificate is not valid")
				l = listen(t, nil)
				p.start(t, l, cfg, false)
				wantKind(t, p.connect(ctx, server(l, StartTLS)), Certificate, "certificate is not valid")
			})
			t.Run("certificate for another host", func(t *testing.T) {
				l := listen(t, certificate(t, true))
				p.start(t, l, nil, false)
				s := server(l, TLS)
				s.Host = "localhost"
				wantKind(t, p.connect(ctx, s), Certificate, "localhost")
			})
			t.Run("refused", func(t *testing.T) {
				l := listen(t, nil)
				l.Close()
				wantKind(t, p.connect(ctx, server(l, TLS)), Refused, "Nothing answers")
			})
			t.Run("unknown host", func(t *testing.T) {
				wantKind(t, p.connect(ctx, Server{Host: "nope.invalid", Port: 993, Security: TLS}), NotFound, "does not exist")
			})
			for _, sec := range []Security{TLS, StartTLS, None} {
				t.Run("silent server "+string(sec), func(t *testing.T) {
					ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
					defer cancel()
					wantKind(t, p.connect(ctx, server(listen(t, nil), sec)), Timeout, "did not answer in time")
				})
			}
		})
	}
}

// The context only covers connecting: a later cancel must not close it.
func TestConnectionOutlivesContext(t *testing.T) {
	l := listen(t, nil)
	startIMAP(t, l, nil, true)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	client, err := IMAP(ctx, server(l, None), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	cancel()
	time.Sleep(20 * time.Millisecond)
	if err := client.Noop().Wait(); err != nil {
		t.Errorf("connection is gone after the context ended: %v", err)
	}
}

// Needs `make services-up`. CI sets SCRINIUM_TEST_GREENMAIL so that a missing
// server fails there instead of being skipped.
func TestGreenMail(t *testing.T) {
	if conn, err := net.DialTimeout("tcp", "localhost:3143", time.Second); err == nil {
		conn.Close()
	} else if os.Getenv("SCRINIUM_TEST_GREENMAIL") == "" {
		t.Skip("GreenMail is not running, start it with: make services-up")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for _, p := range protocols {
		port := map[string]int{"imap": 3143, "smtp": 3025}[p.name]
		if port == 0 {
			continue // it has no rules
		}
		s := Server{Host: "localhost", Port: port, Security: None, Username: user, Password: password}
		if err := p.connect(ctx, s); err != nil {
			t.Errorf("%s: %v", p.name, err)
		}
		s.Security = StartTLS
		wantKind(t, p.connect(ctx, s), Certificate, "certificate is not valid")
	}
}
