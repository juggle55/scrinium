// Package dav is a small CalDAV and CardDAV client. It hands out objects as
// the server sent them, and errors with their HTTP status.
package dav

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	requestTimeout = 30 * time.Second
	// maxAnswer is far more than a calendar of many thousand events needs, as
	// these are loaded in batches.
	maxAnswer    = 32 << 20
	maxRedirects = 5
)

// Client talks to one server as one user. The password is only ever sent to
// the scheme, host and port of the configured address, whatever the server
// answers.
type Client struct {
	base               *url.URL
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

// Kind is the broad reason a request failed.
type Kind int

const (
	Other       Kind = iota
	Login            // the server refused the user name or password
	Unreachable      // no connection, or no complete answer
	NotDAV           // something answers, but not as a CalDAV server does
	Foreign          // the server points to another one
	Status           // any other HTTP status, see Error.Status
	TooLarge         // the answer is larger than Client accepts
)

// Error is a failed request with a message meant for the user. It never
// contains the password.
type Error struct {
	Kind    Kind
	Status  int // HTTP status, 0 if there was none
	Message string
	Err     error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Err }

// HasStatus reports whether err is an answer with this HTTP status.
func HasStatus(err error, status int) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status
}

func notDAV(err error) *Error {
	return &Error{Kind: NotDAV, Err: err, Message: "The calendar server does not answer like a CalDAV server."}
}

func statusError(status int) *Error {
	e := &Error{Kind: Status, Status: status, Err: fmt.Errorf("status %d", status)}
	switch status {
	case http.StatusUnauthorized:
		e.Kind, e.Message = Login, "The calendar server refused the login. Check the user name and password."
	case http.StatusForbidden:
		e.Message = "The calendar server does not allow this (status 403)."
	default:
		e.Message = fmt.Sprintf("The calendar server answered with an error (status %d).", status)
	}
	return e
}

var errTooLarge = errors.New("answer too large")

func connectionError(err error) *Error {
	var netErr net.Error
	e := &Error{Kind: Unreachable, Err: err, Message: "The calendar server cannot be reached."}
	switch {
	case errors.Is(err, errTooLarge):
		e.Kind, e.Message = TooLarge, "The calendar server sent a larger answer than Scrinium accepts."
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		e.Message = "The calendar server did not answer in time."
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
			return nil, &Error{Err: err, Message: "The request to the calendar server is not valid."}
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
	if u.Scheme != c.base.Scheme || !strings.EqualFold(u.Hostname(), c.base.Hostname()) || port(u) != port(c.base) {
		return nil, &Error{Kind: Foreign, Err: errors.New("address on another server"),
			Message: "The calendar server points to another address than the configured one. The administrator has to check SCRINIUM_DAV_URL."}
	}
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	return u, nil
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
		return nil, "", err
	}
	return c.parse(a)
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
		h.Set("If-Match", ifMatch)
	}
	a, err := c.do(ctx, "PUT", path, h, data)
	if err != nil {
		return "", err
	}
	return a.header.Get("ETag"), nil
}

// Delete removes an object that still has this ETag.
func (c *Client) Delete(ctx context.Context, path, ifMatch string) error {
	_, err := c.do(ctx, "DELETE", path, http.Header{"If-Match": {ifMatch}}, nil)
	return err
}
