package feeds

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/publicnet"
)

const (
	loadTimeout  = 30 * time.Second
	maxSize      = 5 << 20
	maxRedirects = 5
	maxAddress   = 2000
)

// Error says why a calendar cannot be loaded. It never has the address, only the host.
type Error struct{ Reason phrase.Text }

func (e *Error) Error() string { return e.Reason.String() }

// loader makes the requests.
type loader struct{ http *http.Client }

func newLoader(allowed func(netip.Addr) bool, roots *x509.CertPool) *loader {
	transport := publicnet.Transport(allowed)
	transport.DisableKeepAlives = true
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	return &loader{&http.Client{
		Timeout:   loadTimeout,
		Transport: transport,
		// Whether the new address is public is checked when connecting, as for the first one.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects || req.URL.Scheme != "https" || req.URL.User != nil {
				return errBadRedirect
			}
			req.Header.Del("Referer") // the address can be a secret
			return nil
		},
	}}
}

var errBadRedirect = errors.New("a redirect that is not followed")

// parseAddress reads what the user has entered.
func parseAddress(text string) (*url.URL, error) {
	text = strings.TrimSpace(text)
	u, err := url.Parse(text)
	if err != nil || len(text) > maxAddress {
		return nil, invalid.New(phrase.FeedAddress.Say())
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "webcal", "webcals":
		u.Scheme = "https"
	default:
		return nil, invalid.New(phrase.FeedAddress.Say())
	}
	if u.User != nil {
		return nil, invalid.New(phrase.FeedPassword.Say())
	}
	if u.Hostname() == "" {
		return nil, invalid.New(phrase.FeedAddress.Say())
	}
	u.Fragment, u.RawFragment = "", ""
	return u, nil
}

// file is what a server has sent.
type file struct {
	unchanged          bool
	data               []byte
	etag, lastModified string
}

// load asks for a file. With what the server said the last time, it can answer that nothing has
// changed.
func (l *loader) load(ctx context.Context, address *url.URL, etag, lastModified string) (file, error) {
	host := address.Hostname()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return file{}, &Error{phrase.FeedNoAnswer.Say(host)}
	}
	req.Header.Set("User-Agent", "Scrinium")
	req.Header.Set("Accept", "text/calendar, */*;q=0.5")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" {
		req.Header.Set("If-Modified-Since", lastModified)
	}
	res, err := l.http.Do(req)
	if err != nil {
		return file{}, explain(host, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotModified && etag+lastModified != "":
		return file{unchanged: true}, nil
	case res.StatusCode != http.StatusOK:
		return file{}, &Error{phrase.FeedRefused.Say(host, strconv.Itoa(res.StatusCode))}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return file{}, explain(host, err)
	}
	if len(data) > maxSize {
		return file{}, &Error{phrase.FeedTooLarge.Say()}
	}
	return file{data: data, etag: short(res.Header.Get("ETag")), lastModified: short(res.Header.Get("Last-Modified"))}, nil
}

// short leaves out what is too long to be kept and sent again.
func short(s string) string {
	if len(s) > 500 {
		return ""
	}
	return s
}

// explain says why there is no answer, without the words of net/http: they name the address, or
// where a redirect leads to.
func explain(host string, err error) error {
	var name *net.DNSError
	var certificate *tls.CertificateVerificationError
	var slow net.Error
	reason := phrase.FeedNoAnswer.Say(host)
	switch {
	case errors.Is(err, publicnet.ErrNotPublic):
		reason = phrase.FeedNotPublic.Say()
	case errors.Is(err, errBadRedirect):
		reason = phrase.FeedRedirect.Say(host)
	case errors.As(err, &name):
		reason = phrase.FeedNoHost.Say(host)
	case errors.As(err, &certificate):
		reason = phrase.FeedCertificate.Say(host)
	case errors.As(err, &slow) && slow.Timeout():
		reason = phrase.FeedSlow.Say(host)
	}
	return &Error{reason}
}
