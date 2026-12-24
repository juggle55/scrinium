// Package images loads remote images of messages, so that the browser never
// contacts the sender's servers. The addresses come from strangers: they must
// not lead into the network Scrinium runs in.
package images

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"time"

	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/publicnet"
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
func NewLoader() *Loader { return newLoader(publicnet.Contains) }

func newLoader(allowed func(netip.Addr) bool) *Loader {
	return &Loader{
		slots: make(chan struct{}, maxParallel),
		client: &http.Client{
			Timeout:   timeout,
			Transport: publicnet.Transport(allowed),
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
	if errors.Is(err, publicnet.ErrNotPublic) {
		return nil, "", fmt.Errorf("%w: %w", ErrRefused, publicnet.ErrNotPublic)
	}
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
