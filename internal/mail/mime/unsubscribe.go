package mime

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-message"
	"golang.org/x/net/idna"
)

// Newsletters say in their header how to end them: List-Unsubscribe (RFC 2369) has
// addresses, and List-Unsubscribe-Post (RFC 8058) allows a program to use one of them
// without a person who looks at a page.

const (
	maxListHeader = 16 << 10 // more than any sender needs
	maxListURL    = 4 << 10
	maxListName   = 300 // of a list or an address
	maxMailText   = 2000
)

// unsubscribing is what the header says, whether it is true or not.
type unsubscribing struct {
	list  string
	pages []*url.URL // https and http
	mail  *UnsubscribeMail
	// post means that a program may use the address, if the signature covers that.
	post bool
	// signatures are all DKIM signatures: by which domain, and whether they cover both headers.
	signatures []listSignature
}

type listSignature struct {
	domain string
	covers bool
}

// UnsubscribeMail is a message that ends a newsletter.
type UnsubscribeMail struct{ To, Subject, Text string }

// Unsubscribe is how a newsletter can be ended. Ways that do not work are empty.
type Unsubscribe struct {
	// OneClick is an address for a POST request.
	OneClick *url.URL
	Mail     *UnsubscribeMail
	// Page is for a person, in a browser.
	Page *url.URL
	// NotSigned means that the message offers one click, but that no signature which the
	// user's server has confirmed covers it. NotReal means that its sender is not certain.
	NotSigned, NotReal bool
}

// None means that there is no way.
func (u Unsubscribe) None() bool { return u.OneClick == nil && u.Mail == nil && u.Page == nil }

// List is by what Scrinium knows a newsletter again: its List-Id, or the address of its
// sender. It is empty if there is neither.
func (m *Message) List() string {
	if m.unsubscribing.list != "" {
		return "list:" + m.unsubscribing.list
	}
	if len(m.From) == 1 && strings.Contains(m.From[0].Addr, "@") && len(m.From[0].Addr) <= maxListName {
		return "from:" + strings.ToLower(m.From[0].Addr)
	}
	return ""
}

// ListID is what the header List-Id names, in lower case, or empty.
func (m *Message) ListID() string { return m.unsubscribing.list }

// Unsubscribe returns the ways to end a newsletter. server is the one that the user has
// confirmed. One click needs a sender that is real, and a valid signature of both headers
// (RFC 8058, section 4).
func (m *Message) Unsubscribe(server string) (out Unsubscribe) {
	u := m.unsubscribing
	if m.List() == "" {
		return out
	}
	out.Mail = u.mail
	if len(u.pages) > 0 {
		out.Page = u.pages[0]
	}
	if !u.post {
		return out
	}
	switch {
	case m.CheckSender(server) != SenderReal:
		out.NotReal = true
	case !m.listIsSigned(server):
		out.NotSigned = true
	default:
		out.OneClick = out.Page
	}
	return out
}

// listIsSigned tells whether a valid signature covers both headers. The server only says which
// domains have signed. If one of them has several signatures, nobody knows which of them is the
// valid one, so all have to cover them.
func (m *Message) listIsSigned(server string) bool {
	r, ok := m.Checks(server)
	if !ok {
		return false
	}
	for _, domain := range r.signedBy {
		found, all := false, true
		for _, s := range m.unsubscribing.signatures {
			if s.domain == domain {
				found, all = true, all && s.covers
			}
		}
		if found && all {
			return true
		}
	}
	return false
}

func readUnsubscribing(h *message.Header) (u unsubscribing) {
	if ids := fields(h, "List-Id"); len(ids) == 1 {
		id := ids[0]
		if i := strings.LastIndexByte(id, '<'); i >= 0 {
			id, _, _ = strings.Cut(id[i+1:], ">")
		}
		if id = strings.ToLower(clean(id)); len(id) <= maxListName && utf8.ValidString(id) {
			u.list = id
		}
	}
	links := fields(h, "List-Unsubscribe")
	for _, link := range links {
		for _, address := range bracketed(link) {
			u.add(address)
		}
	}
	// An address that is only for http is a page for people.
	slices.SortStableFunc(u.pages, func(a, b *url.URL) int { return strings.Compare(b.Scheme, a.Scheme) })
	post := fields(h, "List-Unsubscribe-Post")
	u.post = len(links) == 1 && len(post) == 1 && strings.EqualFold(strings.TrimSpace(post[0]), "List-Unsubscribe=One-Click") &&
		len(u.pages) == 1 && u.pages[0].Scheme == "https"
	if u.post {
		u.signatures = readSignatures(h)
	}
	return u
}

// fields returns all headers with a name. One that is too long counts as damaged.
func fields(h *message.Header, key string) (out []string) {
	for f := h.FieldsByKey(key); f.Next(); {
		value := f.Value()
		if len(value) > maxListHeader {
			value = ""
		}
		out = append(out, value)
	}
	return out
}

// bracketed returns what is between angle brackets. Everything around is a comment, and
// spaces inside come from breaking the line.
func bracketed(value string) (out []string) {
	for len(out) < 10 {
		_, rest, ok := strings.Cut(value, "<")
		if !ok {
			break
		}
		address, after, ok := strings.Cut(rest, ">")
		if !ok {
			break
		}
		out = append(out, strings.Join(strings.Fields(address), ""))
		value = after
	}
	return out
}

// hostName is a name in ASCII, or an IPv4 address. No newsletter has an IPv6 address.
var hostName = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*\.?$`)

func (u *unsubscribing) add(address string) {
	if len(address) > maxListURL || !utf8.ValidString(address) || strings.ContainsFunc(address, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) {
		return
	}
	scheme, rest, _ := strings.Cut(address, ":")
	switch strings.ToLower(scheme) {
	case "mailto":
		if u.mail == nil {
			u.mail = readMailto(rest)
		}
	case "http", "https":
		link, err := url.Parse(address)
		if err != nil || link.Opaque != "" || link.User != nil || link.Hostname() == "" {
			return
		}
		if strings.ContainsFunc(link.Host, func(r rune) bool { return r > unicode.MaxASCII }) {
			ascii, err := idna.Lookup.ToASCII(link.Hostname())
			if err != nil {
				return
			}
			if port := link.Port(); port != "" {
				ascii += ":" + port
			}
			link.Host = ascii
		}
		if !hostName.MatchString(strings.ToLower(link.Hostname())) || len(u.pages) == 5 {
			return
		}
		link.Host, link.Fragment, link.RawFragment = strings.ToLower(link.Host), "", ""
		u.pages = append(u.pages, link)
	}
}

// readMailto reads what comes after "mailto:" (RFC 6068). Only the first recipient, the
// subject and the text count: nobody else gets a message because a stranger wants that.
func readMailto(rest string) *UnsubscribeMail {
	to, query, _ := strings.Cut(rest, "?")
	to, _, _ = strings.Cut(to, ",")
	to, err := url.PathUnescape(to)
	if err != nil {
		return nil
	}
	list, err := ParseAddresses(to)
	if err != nil || len(list) != 1 {
		return nil
	}
	m := &UnsubscribeMail{To: list[0].Addr}
	for part := range strings.SplitSeq(query, "&") {
		name, value, _ := strings.Cut(part, "=")
		value, err := url.PathUnescape(value) // a plus sign stands for itself here
		if err != nil {
			continue
		}
		value = strings.ToValidUTF8(value, "")
		switch strings.ToLower(name) {
		case "subject":
			m.Subject = shortText(clean(strings.NewReplacer("\r", " ", "\n", " ").Replace(value)))
		case "body":
			var lines []string
			for line := range strings.SplitSeq(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(value), "\n") {
				lines = append(lines, clean(line))
			}
			m.Text = shortText(strings.TrimSpace(strings.Join(lines, "\n")))
		}
	}
	return m
}

func shortText(s string) string {
	if r := []rune(s); len(r) > maxMailText {
		return string(r[:maxMailText])
	}
	return s
}

// readSignatures returns by whom a message claims to be signed, and what that covers.
func readSignatures(h *message.Header) (out []listSignature) {
	for _, value := range fields(h, "DKIM-Signature") {
		var s listSignature
		for tag := range strings.SplitSeq(value, ";") {
			name, v, _ := strings.Cut(tag, "=")
			v = strings.ToLower(strings.Join(strings.Fields(v), ""))
			switch strings.TrimSpace(name) {
			case "d":
				s.domain = strings.TrimSuffix(v, ".")
			case "h":
				signed := strings.Split(v, ":")
				s.covers = slices.Contains(signed, "list-unsubscribe") && slices.Contains(signed, "list-unsubscribe-post")
			}
		}
		out = append(out, s) // without a domain, it is of nobody
	}
	return out
}

// HostNames returns the host of an address as people write it, and in ASCII if that is
// something else.
func HostNames(u *url.URL) (host, ascii string) {
	ascii = u.Hostname()
	host, err := idna.Display.ToUnicode(ascii)
	if err != nil || host == ascii {
		return ascii, ""
	}
	return host, ascii
}
