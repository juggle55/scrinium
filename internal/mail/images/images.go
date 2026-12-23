// Package images loads remote images of messages, so that the browser never
// contacts the sender's servers. The addresses come from strangers: they must
// not lead into the network Scrinium runs in.
package images

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/juggle55/scrinium/internal/mail/mime"
)

const (
	maxSize      = 10 << 20
	timeout      = 20 * time.Second
	maxRedirects = 5
	maxParallel  = 16
)

// ErrRefused means that something was found, but may not be loaded.
var ErrRefused = errors.New("not a loadable image")

// Loader loads images.
type Loader struct {
	client *http.Client
	slots  chan struct{}
}

// NewLoader returns a Loader that only connects to public addresses.
func NewLoader() *Loader { return newLoader(isPublic) }

func newLoader(allowed func(netip.Addr) bool) *Loader {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// Runs after the name was looked up, for every address that is tried,
		// so neither DNS tricks nor redirects get around it.
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !allowed(ap.Addr()) {
				return fmt.Errorf("%w: address not allowed", ErrRefused)
			}
			return nil
		},
	}
	return &Loader{
		slots: make(chan struct{}, maxParallel),
		client: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				Proxy:                  nil, // a proxy would connect for us, unchecked
				DialContext:            dialer.DialContext,
				TLSHandshakeTimeout:    10 * time.Second,
				MaxResponseHeaderBytes: 64 << 10,
				ForceAttemptHTTP2:      true,
				MaxIdleConns:           20,
				IdleConnTimeout:        30 * time.Second,
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > maxRedirects {
					return fmt.Errorf("%w: too many redirects", ErrRefused)
				}
				req.Header.Del("Referer")
				return check(req)
			},
		},
	}
}

func check(req *http.Request) error {
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return fmt.Errorf("%w: scheme not allowed", ErrRefused)
	}
	req.URL.User = nil
	return nil
}

// Load returns an image and its type, which is taken from the data and not
// from what the server says.
func (l *Loader) Load(ctx context.Context, address string) (data []byte, mediaType string, err error) {
	select {
	case l.slots <- struct{}{}:
		defer func() { <-l.slots }()
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: invalid address", ErrRefused)
	}
	if err := check(req); err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif")
	req.Header.Set("User-Agent", "Mozilla/5.0") // says nothing about Scrinium
	res, err := l.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: status %d", ErrRefused, res.StatusCode)
	}
	data, err = io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return nil, "", err
	}
	mediaType, ok := mime.TypeOf(data)
	if !ok || len(data) > maxSize {
		return nil, "", ErrRefused
	}
	return data, mediaType, nil
}

// Networks that netip has no method for. IPv6 is only allowed in 2000::/3,
// the part that is in public use, so just its exceptions are listed.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier NAT, also used by Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), // Teredo and other special uses
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), // 6to4, contains an IPv4 address
	netip.MustParsePrefix("3fff::/20"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, p := range special {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
