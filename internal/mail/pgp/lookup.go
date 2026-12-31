package pgp

import (
	"context"
	"crypto/sha1" //nolint:gosec // what the draft wants, and nothing depends on it
	"crypto/tls"
	"encoding/base32"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/publicnet"
)

// ErrNotPublished means that a domain has no key for an address, or does not answer.
var ErrNotPublished = errors.New("the domain has no key for this address")

// finder asks the domain of an address for its key: a Web Key Directory, draft-koch-openpgp-webkey-service. Nobody else
// learns who somebody writes to.
type finder struct {
	client *http.Client
	// base is for tests.
	base string
}

func newFinder(allowed func(netip.Addr) bool, certificates *tls.Config) *finder {
	if allowed == nil {
		allowed = publicnet.Contains
	}
	transport := publicnet.Transport(allowed)
	transport.TLSClientConfig = certificates
	return &finder{client: &http.Client{
		Transport: transport, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// zBase32 is the alphabet of the draft.
var zBase32 = base32.NewEncoding("ybndrfg8ejkmcpqxot1uwisza345h769").WithPadding(base32.NoPadding)

// places returns where the key of an address can be: at a name for this purpose, or else at the domain itself.
func places(address string) []string {
	local, domain, ok := strings.Cut(address, "@")
	if !ok || local == "" || domain == "" || strings.ContainsAny(domain, "/:?#@[]% ") {
		return nil
	}
	domain = strings.ToLower(domain)
	sum := sha1.Sum([]byte(strings.ToLower(local))) //nolint:gosec
	file := "hu/" + zBase32.EncodeToString(sum[:]) + "?l=" + url.QueryEscape(local)
	return []string{
		"https://openpgpkey." + domain + "/.well-known/openpgpkey/" + domain + "/" + file,
		"https://" + domain + "/.well-known/openpgpkey/" + file,
	}
}

func (f *finder) find(ctx context.Context, address string) ([]byte, error) {
	for _, place := range places(address) {
		if f.base != "" {
			at, _ := url.Parse(place)
			place = f.base + "/" + at.Host + at.RequestURI()
		}
		data, err := f.load(ctx, place)
		if err == nil {
			return data, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, ErrNotPublished
}

func (f *finder) load(ctx context.Context, address string) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := f.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ErrNotPublished
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxKeyFile+1))
	if err == nil && len(data) > maxKeyFile {
		err = ErrNotPublished
	}
	return data, err
}
