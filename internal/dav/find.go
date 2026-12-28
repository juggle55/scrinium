package dav

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Finder looks for the calendar and contacts server of a domain, as RFC 6764 says. It has no password, so
// it can ask anyone.
type Finder struct {
	// These are fields for the tests.
	LookupSRV func(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupTXT func(ctx context.Context, name string) ([]string, error)
	HTTP      *http.Client
}

const findTimeout = 8 * time.Second // for one question

// NewFinder returns a Finder that asks the network.
func NewFinder() *Finder {
	return &Finder{LookupSRV: net.DefaultResolver.LookupSRV, LookupTXT: net.DefaultResolver.LookupTXT, HTTP: &http.Client{
		Transport: transport,
		Timeout:   findTimeout,
		// Go would repeat a PROPFIND as GET.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Find returns the address for calendars and tasks and the one for contacts. Each is empty if there is none.
// Only addresses with encryption count.
func (f *Finder) Find(ctx context.Context, domain string) (calendars, contacts string) {
	found := make(chan string, 1)
	go func() { found <- f.find(ctx, domain, "carddavs", AddressBooks) }()
	calendars = f.find(ctx, domain, "caldavs", Calendars)
	return calendars, <-found
}

func (f *Finder) find(ctx context.Context, domain, service string, content *Content) string {
	if address := f.bySRV(ctx, domain, service); address != "" {
		return address
	}
	return f.byWellKnown(ctx, (&url.URL{Scheme: "https", Host: domain, Path: content.wellKnown}).String())
}

// bySRV asks the name server, which knows the host and the port, and perhaps the path.
func (f *Finder) bySRV(ctx context.Context, domain, service string) string {
	ctx, cancel := context.WithTimeout(ctx, findTimeout)
	defer cancel()
	_, list, err := f.LookupSRV(ctx, service, "tcp", domain)
	if err != nil || len(list) == 0 {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(list[0].Target, "."))
	if host == "" {
		return "" // a single point says that there is no such service
	}
	u := &url.URL{Scheme: "https", Host: host, Path: "/"}
	if list[0].Port != 443 {
		u.Host = net.JoinHostPort(host, strconv.Itoa(int(list[0].Port)))
	}
	texts, _ := f.LookupTXT(ctx, "_"+service+"._tcp."+domain) // most have none
	for _, text := range texts {
		if path, ok := strings.CutPrefix(text, "path="); ok && strings.HasPrefix(path, "/") {
			u.Path = path
		}
	}
	return u.String()
}

// byWellKnown follows the web server of the domain to something that answers like a DAV server.
func (f *Finder) byWellKnown(ctx context.Context, address string) string {
	for range maxRedirects + 1 {
		req, err := http.NewRequestWithContext(ctx, "PROPFIND", address, strings.NewReader(xmlHeader+`<D:propfind `+namespaces+`><D:prop><D:current-user-principal/></D:prop></D:propfind>`))
		if err != nil {
			return ""
		}
		req.Header.Set("User-Agent", "Scrinium")
		req.Header.Set("Depth", "0")
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
		res, err := f.HTTP.Do(req)
		if err != nil {
			return ""
		}
		res.Body.Close()
		switch res.StatusCode {
		case http.StatusMultiStatus:
			return address
		case http.StatusUnauthorized:
			if res.Header.Get("WWW-Authenticate") == "" {
				return ""
			}
			return address
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			next, err := req.URL.Parse(res.Header.Get("Location"))
			if err != nil || next.Scheme != "https" || next.Host == "" || next.User != nil {
				return ""
			}
			next.RawQuery, next.Fragment, next.RawFragment = "", "", ""
			address = next.String()
		default:
			return ""
		}
	}
	return ""
}
