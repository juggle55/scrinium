// Package unsubscribe tells the server of a newsletter that somebody wants no more of it
// (RFC 8058). The address comes from a stranger, and often contains who the user is: it
// must not lead into the network Scrinium runs in, and never appears in an error.
package unsubscribe

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/publicnet"
)

const (
	timeout   = 10 * time.Second
	maxAnswer = 4 << 10

	// limit is how many requests a user can make in a period, so that nobody uses
	// Scrinium to send requests to strangers.
	limit  = 20
	period = time.Hour
)

var (
	// ErrTooMany means that the user has to wait.
	ErrTooMany = errors.New("too many requests to unsubscribe")
	// ErrNoAnswer means that the server could not be reached.
	ErrNoAnswer = errors.New("the server of the newsletter does not answer")
)

// RefusedError is an answer other than yes. A redirect is one, too: the RFC forbids it,
// and it could lead anywhere.
type RefusedError struct{ Status int }

func (e *RefusedError) Error() string {
	return fmt.Sprintf("the server of the newsletter has answered with %d", e.Status)
}

// Client makes the requests.
type Client struct {
	http *http.Client
	now  func() time.Time

	mu   sync.Mutex
	made map[int64][]time.Time // by user
}

// New returns a Client that only connects to addresses for which allowed is true, which is
// publicnet.Contains except in tests. These also have certificates of their own; nil means
// those of the system.
func New(allowed func(netip.Addr) bool, roots *x509.CertPool) *Client {
	transport := publicnet.Transport(allowed)
	transport.DisableCompression, transport.DisableKeepAlives = true, true
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	return &Client{
		http: &http.Client{
			Timeout:       timeout,
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: time.Now, made: map[int64][]time.Time{},
	}
}

// Post sends the request for a user. Its errors do not contain the address.
func (c *Client) Post(ctx context.Context, userID int64, address *url.URL) error {
	if address.Scheme != "https" {
		return ErrNoAnswer
	}
	if !c.count(userID) {
		return ErrTooMany
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	err := form.WriteField("List-Unsubscribe", "One-Click")
	if err == nil {
		err = form.Close()
	}
	if err != nil {
		return err
	}
	// Go on if the browser gives up: the user has agreed.
	req, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodPost, address.String(), &body)
	if err != nil {
		return ErrNoAnswer
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("User-Agent", "Scrinium")
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNoAnswer, reason(err))
	}
	defer res.Body.Close()
	io.CopyN(io.Discard, res.Body, maxAnswer) //nolint:errcheck // the status is the answer
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return &RefusedError{res.StatusCode}
	}
	return nil
}

// reason says why there is no answer in words of ours. The errors of net/http name the address,
// or where a redirect leads to.
func reason(err error) string {
	var name *net.DNSError
	var certificate *tls.CertificateVerificationError
	var slow net.Error
	switch {
	case errors.Is(err, publicnet.ErrNotPublic):
		return "its address is not public"
	case errors.As(err, &name):
		return "its name is not known"
	case errors.As(err, &certificate):
		return "its certificate is not valid"
	case errors.As(err, &slow) && slow.Timeout():
		return "it takes too long"
	}
	return "the connection failed"
}

// count notes a request, unless there were too many.
func (c *Client) count(userID int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	recent := slices.DeleteFunc(c.made[userID], func(t time.Time) bool { return now.Sub(t) >= period })
	if len(recent) >= limit {
		c.made[userID] = recent
		return false
	}
	c.made[userID] = append(recent, now)
	return true
}

// Forget drops what is known about a user.
func (c *Client) Forget(userID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.made, userID)
}
