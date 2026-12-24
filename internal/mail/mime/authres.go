package mime

import (
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Mail servers write down whether a message really comes from its sender, in
// the header Authentication-Results (RFC 8601). Anyone can send a message with
// such a header, so it only counts if the user's own server has written it:
//
//   - Only the topmost one is looked at. Servers add theirs on top.
//   - It has to name the server that the user has confirmed.

// UnnamedServer stands for a server that leaves out its name, which Microsoft
// does although the standard wants one.
const UnnamedServer = "-"

// maxAuthResults is more than any server writes.
const maxAuthResults = 16 << 10

// AuthResults is what a server says about the sender of a message.
type AuthResults struct {
	Server string // in lower case, or UnnamedServer
	// SPF, DKIM and DMARC are results such as pass, fail or none. They are empty
	// if the server says nothing about them.
	SPF, DKIM, DMARC string

	dmarcFrom string
	signedBy  []string // domains of valid DKIM signatures
}

// ParseAuthResults reads one header. If it is not clearly right, ok is false.
func ParseAuthResults(value string) (r AuthResults, ok bool) {
	if len(value) > maxAuthResults {
		return r, false
	}
	parts, ok := splitResults(value)
	if !ok || len(parts) == 0 {
		return r, false
	}
	switch first := parts[0]; {
	case len(first) == 0:
		return r, false
	case strings.Contains(first[0], "="):
		r.Server = UnnamedServer
	case len(first) > 2, len(first) == 2 && strings.Trim(first[1], "0123456789") != "", first[0] == "", first[0] == UnnamedServer:
		return r, false // more than a name and a version, or a name that means something here
	default:
		r.Server, parts = strings.ToLower(first[0]), parts[1:]
	}
	for _, words := range parts {
		if len(words) == 0 {
			continue
		}
		method, result, _ := strings.Cut(strings.ToLower(words[0]), "=")
		method, _, _ = strings.Cut(method, "/") // a version
		properties := map[string]string{}
		for _, w := range words[1:] {
			name, v, found := strings.Cut(w, "=")
			if _, twice := properties[strings.ToLower(name)]; found && !twice {
				properties[strings.ToLower(name)] = strings.ToLower(v)
			}
		}
		switch method {
		case "spf":
			r.SPF = result
		case "dmarc":
			if r.DMARC != "" {
				return AuthResults{}, false // which one?
			}
			r.DMARC, r.dmarcFrom = result, domainOf(properties["header.from"])
		case "dkim":
			if r.DKIM != "pass" { // one good signature is enough
				r.DKIM = result
			}
			if result == "pass" {
				d := domainOf(properties["header.d"])
				if d == "" {
					d = domainOf(properties["header.i"])
				}
				if d != "" {
					r.signedBy = append(r.signedBy, d)
				}
			}
		}
	}
	return r, true
}

// domainOf returns the part after the last @, or everything.
func domainOf(s string) string { return strings.TrimSuffix(s[strings.LastIndexByte(s, '@')+1:], ".") }

// splitResults splits at semicolons, and each part into words like a=b. It
// drops comments, and spaces around = and the dots of properties.
func splitResults(value string) (parts [][]string, ok bool) {
	var words []string
	var word strings.Builder
	inWord, joined := false, false // joined: a = or . waits for what follows
	end := func() {
		if inWord {
			words = append(words, word.String())
		}
		word.Reset()
		inWord, joined = false, false
	}
	space := false
	put := func(c byte) {
		if space && inWord && !joined {
			end()
		}
		space, joined, inWord = false, false, true
		word.WriteByte(c)
	}
	for i := 0; i < len(value); i++ {
		switch c := value[i]; c {
		case ' ', '\t', '\r', '\n':
			space = true
		case '(':
			depth := 0
			for ; i < len(value); i++ {
				if value[i] == '\\' {
					i++
				} else if value[i] == '(' {
					depth++
				} else if value[i] == ')' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			if depth != 0 {
				return nil, false
			}
			space = true
		case ')':
			return nil, false
		case '"':
			closed := false
			if space && inWord && !joined {
				end()
			}
			space, joined, inWord = false, false, true
			for i++; i < len(value) && !closed; i++ {
				switch value[i] {
				case '\\':
					if i++; i < len(value) {
						word.WriteByte(quotedByte(value[i]))
					}
				case '"':
					closed = true
					i--
				default:
					word.WriteByte(quotedByte(value[i]))
				}
			}
			if !closed {
				return nil, false
			}
		case ';':
			end()
			space = false
			parts, words = append(parts, words), nil
		case '=':
			if !inWord {
				return nil, false
			}
			word.WriteByte(c)
			space, joined = false, true
		default:
			if c < ' ' || c == 0x7f {
				return nil, false
			}
			put(c)
		}
	}
	end()
	return append(parts, words), true
}

// quotedByte keeps what is quoted from looking like a result.
func quotedByte(c byte) byte {
	if c == '=' || c == ';' || c < ' ' {
		return '_'
	}
	return c
}

// SenderCheck says whether a message really comes from its sender.
type SenderCheck string

const (
	SenderReal     SenderCheck = "real"
	SenderNoServer SenderCheck = "noServer" // the user has not confirmed a server
	SenderNoResult SenderCheck = "noResult" // the server has said nothing about it
	SenderFailed   SenderCheck = "failed"
	SenderUnclear  SenderCheck = "unclear" // no address, or more than one
)

// CheckSender checks the address in From. server is the one that the user has
// confirmed.
func (m *Message) CheckSender(server string) SenderCheck {
	if server == "" {
		return SenderNoServer
	}
	if len(m.From) != 1 || strings.Count(m.From[0].Addr, "@") != 1 {
		return SenderUnclear
	}
	r, ok := m.Checks(server)
	if !ok {
		return SenderNoResult
	}
	from := domainOf(strings.ToLower(m.From[0].Addr))
	if r.DMARC == "pass" && r.dmarcFrom == from {
		return SenderReal
	}
	if r.DMARC != "" && r.DMARC != "pass" && r.DMARC != "none" && r.DMARC != "bestguesspass" {
		return SenderFailed // whatever else is signed
	}
	if slices.ContainsFunc(r.signedBy, func(d string) bool { return d == from || (strings.HasSuffix(from, "."+d) && !isPublic(d)) }) {
		return SenderReal
	}
	return SenderFailed
}

// AuthServer returns the name on the topmost header, whoever has written it.
func (m *Message) AuthServer() (string, bool) {
	r, ok := ParseAuthResults(m.authResults)
	return r.Server, ok && m.authResults != ""
}

// Checks returns what the confirmed server says about a message.
func (m *Message) Checks(server string) (AuthResults, bool) {
	if server == "" || m.authResults == "" {
		return AuthResults{}, false
	}
	r, ok := ParseAuthResults(m.authResults)
	return r, ok && r.Server == strings.ToLower(server)
}

// isPublic reports whether anyone can get a name below a domain, as below
// co.uk.
func isPublic(domain string) bool {
	_, err := publicsuffix.EffectiveTLDPlusOne(domain)
	return err != nil
}
