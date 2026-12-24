package mime

import "strings"

// BelongsTo reports whether mail to addr arrives at own. me+shop@example.org
// belongs to me@example.org.
func BelongsTo(addr, own string) bool {
	if strings.EqualFold(addr, own) {
		return true
	}
	at := strings.LastIndexByte(addr, '@')
	plus := strings.IndexByte(addr, '+')
	return plus > 0 && plus < at && strings.EqualFold(addr[:plus]+addr[at:], own)
}

// separator is the line above a signature (RFC 3676, 4.3), with the space.
const separator = "-- "

// SignatureBlock is how a signature stands in a text that begins with a place
// to write. web/src/signature.ts exchanges it and must know the same form.
func SignatureBlock(signature string) string {
	if signature == "" {
		return ""
	}
	return "\n\n" + separator + "\n" + signature
}

// withoutSignature removes the sender's signature from a text to be quoted. It
// can stand above an earlier message, which stays.
func withoutSignature(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	quoted := func(line string) bool { return strings.HasPrefix(line, ">") }
	start := len(lines) // of the earlier message
	for i, line := range lines {
		if quoted(line) {
			start = beforeIntro(lines, i)
			break
		}
	}
	cut := func(lines []string) []string {
		for i := len(lines) - 1; i >= 0 && !quoted(lines[i]); i-- {
			if lines[i] == separator {
				return lines[:i]
			}
		}
		return lines
	}
	own, earlier := cut(lines[:start]), cut(lines[start:])
	if len(own) < start && len(earlier) > 0 {
		for len(own) > 0 && strings.TrimSpace(own[len(own)-1]) == "" {
			own = own[:len(own)-1]
		}
		own = append(own[:len(own):len(own)], "") // one empty line in place of the signature
	}
	out := strings.Join(append(own[:len(own):len(own)], earlier...), "\n")
	if strings.TrimSpace(out) == "" {
		return text // nothing but a signature
	}
	return out
}

// beforeIntro returns where the lines like "On Monday, Bob wrote:" start that
// belong to the quotation at i.
func beforeIntro(lines []string, i int) int {
	end := i
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	if end == 0 || !strings.HasSuffix(strings.TrimSpace(lines[end-1]), ":") {
		return i
	}
	start := end - 1
	for start > 0 && end-start < 3 && strings.TrimSpace(lines[start-1]) != "" && lines[start-1] != separator {
		start--
	}
	return start
}
