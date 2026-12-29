// Package dav is a small CalDAV and CardDAV client. It hands out objects as
// the server sent them, and errors with their HTTP status.
package dav

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	requestTimeout = 30 * time.Second
	patientTimeout = 2 * time.Minute // see Patient
	// maxAnswer is far more than an ordinary answer needs, as objects are
	// loaded in batches.
	maxAnswer    = 32 << 20
	maxRedirects = 5
)

// Client talks to one server as one user. The password is only ever sent to
// the scheme, host and port of the configured address, and to those that the user
// has allowed, whatever the server answers.
type Client struct {
	base               *url.URL
	others             []string // see Origin
	chosen             bool     // by the user, and not by the administrator
	username, password string
	http               *http.Client
	maxAnswer          int64
}

// transport is shared, so that connections are reused. It ignores the proxy
// variables of the environment: over plain HTTP, a proxy would see the password.
var transport = func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	return t
}()

// New returns a client. base is an absolute http or https address.
func New(base *url.URL, username, password string) *Client {
	return &Client{base: base, username: username, password: password, maxAnswer: maxAnswer, http: &http.Client{
		Transport: transport,
		Timeout:   requestTimeout, // includes reading the answer
		// Go would repeat a PROPFIND as GET, and follow to other hosts.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Allow says that the user has chosen the server, and to which other places the password
// may go, see Origin.
func (c *Client) Allow(others []string) *Client {
	c.others, c.chosen = others, true
	return c
}

// Patient lets the server take longer to answer. It is for work in the background that nobody waits for:
// Radicale 3.9 reads each object of a new or restored collection again before it can say which state
// that has, which takes a slow computer with thousands of events more than half a minute.
func (c *Client) Patient() *Client {
	c.http.Timeout = patientTimeout
	return c
}

// Origin is where a password goes to: scheme, host and port, such as https://dav.example.org:443.
func Origin(u *url.URL) string {
	return u.Scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port(u)
}

// Kind is the broad reason a request failed.
type Kind int

const (
	Other       Kind = iota
	Login            // the server refused the user name or password
	Unreachable      // no connection, or no complete answer
	NotDAV           // something answers, but not as a DAV server does
	Foreign          // the server points to another one
	Status           // any other HTTP status, see Error.Status
	TooLarge         // the answer is larger than Client accepts
)

// Error is a failed request with a message meant for the user. It never
// contains the password.
type Error struct {
	Kind    Kind
	Status  int // HTTP status, 0 if there was none
	Message phrase.Text
	Err     error
	// Origin is that of the other server if Kind is Foreign, and the user could allow it.
	Origin string
}

func (e *Error) Error() string { return e.Message.String() }
func (e *Error) Unwrap() error { return e.Err }

// HasStatus reports whether err is an answer with this HTTP status.
func HasStatus(err error, status int) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status
}

// IsGone reports whether err says that there is nothing at an address.
func IsGone(err error) bool {
	return HasStatus(err, http.StatusNotFound) || HasStatus(err, http.StatusGone)
}

func notDAV(err error) *Error {
	return &Error{Kind: NotDAV, Err: err, Message: phrase.NotCalDAV.Say()}
}

func statusError(status int) *Error {
	e := &Error{Kind: Status, Status: status, Err: fmt.Errorf("status %d", status)}
	switch status {
	case http.StatusUnauthorized:
		e.Kind, e.Message = Login, phrase.CalendarLoginRefused.Say()
	case http.StatusForbidden:
		e.Message = phrase.CalendarForbidden.Say()
	default:
		e.Message = phrase.CalendarStatus.Say(strconv.Itoa(status))
	}
	return e
}

var errTooLarge = errors.New("answer too large")

func connectionError(err error) *Error {
	var netErr net.Error
	var certErr *tls.CertificateVerificationError
	e := &Error{Kind: Unreachable, Err: err, Message: phrase.CalendarUnreachable.Say()}
	switch {
	case errors.Is(err, errTooLarge):
		e.Kind, e.Message = TooLarge, phrase.CalendarTooLarge.Say()
	case errors.As(err, &certErr):
		e.Message = phrase.CalendarCertificate.Say()
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		e.Message = phrase.CalendarTimeout.Say()
	}
	return e
}

type answer struct {
	url    *url.URL // after redirects
	header http.Header
	body   []byte
}

// do sends a request and returns any successful answer. Redirects are followed
// with the same method and body.
func (c *Client) do(ctx context.Context, method, path string, header http.Header, body []byte) (*answer, error) {
	target, err := c.resolve(c.base, path)
	if err != nil {
		return nil, err
	}
	for range maxRedirects + 1 {
		req, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
		if err != nil {
			return nil, &Error{Err: err, Message: phrase.CalendarBadRequest.Say()}
		}
		for k, v := range header {
			req.Header[k] = v
		}
		req.Header.Set("User-Agent", "Scrinium")
		req.SetBasicAuth(c.username, c.password)
		res, err := c.http.Do(req)
		if err != nil {
			return nil, connectionError(err)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, c.maxAnswer+1))
		res.Body.Close()
		if int64(len(data)) > c.maxAnswer {
			err = errTooLarge
		}
		if err != nil {
			return nil, connectionError(err)
		}
		switch res.StatusCode {
		case http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			if target, err = c.resolve(target, res.Header.Get("Location")); err != nil {
				return nil, err
			}
			continue
		}
		if res.StatusCode < 200 || res.StatusCode > 299 {
			return nil, statusError(res.StatusCode)
		}
		return &answer{target, res.Header, data}, nil
	}
	return nil, notDAV(errors.New("too many redirects"))
}

// resolve reads an address from the server, relative to where it was found.
// Every address passes through here, and other servers are refused.
func (c *Client) resolve(from *url.URL, ref string) (*url.URL, error) {
	u, err := from.Parse(strings.TrimSpace(ref))
	if err != nil {
		return nil, notDAV(errors.New("invalid address"))
	}
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	if to := Origin(u); to != Origin(c.base) && !slices.Contains(c.others, to) {
		e := &Error{Kind: Foreign, Err: errors.New("address on another server"), Message: phrase.CalendarElsewhere.Say()}
		if c.chosen && u.Scheme == "https" && u.Hostname() != "" {
			e.Origin, e.Message = to, phrase.CalendarOtherServer.Say(u.Host)
		} else if c.chosen {
			e.Message = phrase.CalendarOtherInsecure.Say()
		}
		return nil, e
	}
	return u, nil
}

// place is how an address on the server is kept: a path, or everything if the server is
// not that of the configured address.
func (c *Client) place(u *url.URL) string {
	if Origin(u) == Origin(c.base) {
		return u.EscapedPath()
	}
	return u.Scheme + "://" + u.Host + u.EscapedPath()
}

func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// Propfind asks for properties. props is the content of the prop element, see
// the Prop type for the ones that are understood.
func (c *Client) Propfind(ctx context.Context, path string, depth int, props string) ([]Response, error) {
	m, _, err := c.multistatus(ctx, "PROPFIND", path, depth, xmlHeader+`<D:propfind `+namespaces+`><D:prop>`+props+`</D:prop></D:propfind>`)
	return m, err
}

// Report sends a query and also returns the new sync token, if there is one.
func (c *Client) Report(ctx context.Context, path string, depth int, body string) (responses []Response, syncToken string, err error) {
	return c.multistatus(ctx, "REPORT", path, depth, body)
}

func (c *Client) multistatus(ctx context.Context, method, path string, depth int, body string) ([]Response, string, error) {
	a, err := c.do(ctx, method, path, http.Header{
		"Content-Type": {"application/xml; charset=utf-8"}, "Depth": {fmt.Sprint(depth)},
	}, []byte(body))
	if err != nil {
		var failed *Error
		if errors.As(err, &failed) {
			failed.Err = fmt.Errorf("%s: %w", question(method, body), failed.Err)
		}
		return nil, "", err
	}
	return c.parse(a)
}

var elements = regexp.MustCompile(`<[A-Z]:([\w-]+)`)

// question names a request for the log: the kind of a REPORT, or what a PROPFIND asks for. It has no
// addresses, because names of users and calendars can be in them.
func question(method, body string) string {
	names := []string{method}
	for i, m := range elements.FindAllStringSubmatch(body, -1) {
		if method == "REPORT" && i > 0 {
			break
		}
		if name := m[1]; name != "propfind" && name != "prop" {
			names = append(names, name)
		}
	}
	return strings.Join(names, " ")
}

// Get returns an object as the server has it, and its ETag.
func (c *Client) Get(ctx context.Context, path string) (data []byte, etag string, err error) {
	a, err := c.do(ctx, "GET", path, nil, nil)
	if err != nil {
		return nil, "", err
	}
	return a.body, a.header.Get("ETag"), nil
}

// Put stores an object. With an empty ifMatch it must not exist yet, otherwise
// it must still have this ETag. If not, the error has status 412. The returned
// ETag is empty if the server does not tell.
func (c *Client) Put(ctx context.Context, path, contentType string, data []byte, ifMatch string) (etag string, err error) {
	h := http.Header{"Content-Type": {contentType}}
	if ifMatch == "" {
		h.Set("If-None-Match", "*")
	} else {
		h.Set("If-Match", strong(ifMatch))
	}
	a, err := c.do(ctx, "PUT", path, h, data)
	if err != nil {
		return "", err
	}
	return a.header.Get("ETag"), nil
}

// Delete removes an object that still has this ETag.
func (c *Client) Delete(ctx context.Context, path, ifMatch string) error {
	_, err := c.do(ctx, "DELETE", path, http.Header{"If-Match": {strong(ifMatch)}}, nil)
	return err
}
