package mime

import (
	"bytes"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-message"
	"golang.org/x/net/html"
)

const (
	// SnippetLength is the number of characters in Message.Snippet.
	SnippetLength = 200
	// maxPreviewHTML is how much HTML is looked at for them, in bytes.
	maxPreviewHTML = 64 << 10
)

// Snippet returns the start of the text on one line, without what is quoted. If
// there is nothing else, it is the start of the quotation.
func (m *Message) Snippet() string {
	text := m.Text
	if m.unquoted != "" {
		text = m.unquoted
	}
	return snippet(text, m.Subject, false)
}

// TextPart is what a mail server says about a text part.
type TextPart struct {
	HTML     bool
	Charset  string
	Encoding string // for the transfer
	Subject  string // of the message
	Cut      bool   // only the beginning is there
}

// Preview returns the same as Message.Snippet, from the beginning of the first text
// part alone. It is empty if the beginning says nothing: a part that is cut may still
// have something behind a quotation or a style sheet.
func Preview(raw []byte, p TextPart) string {
	mediaType := "text/plain"
	if p.HTML {
		mediaType = "text/html"
	}
	header := message.Header{}
	header.Set("Content-Transfer-Encoding", p.Encoding)
	if p.Cut && strings.EqualFold(p.Encoding, "quoted-printable") {
		raw = withoutTail(raw, '=', 2)
	}
	data := decode(header, mediaType, raw)
	if p.Cut {
		data = wholeRunes(withoutTail(data, '\x1b', 3)) // ISO-2022-JP changes its characters with that
	}
	text := toUTF8(data, p.Charset, p.HTML)
	if p.Cut { // in the middle of a character of another charset
		text = strings.TrimRight(text, "\uFFFD")
	}
	if p.HTML {
		if i := strings.LastIndexByte(text, '&'); p.Cut && i >= 0 && !strings.ContainsAny(text[i:], "; <") {
			text = text[:i] // half an entity
		}
		if p.Cut { // a tag needs a name to be one
			text = string(withoutTail([]byte(text), '<', 2))
		}
		whole := text
		if text = htmlToText(unquoteHTML(whole, p.Subject)); text == "" && !p.Cut {
			text = htmlToText(whole)
		}
	}
	return snippet(text, p.Subject, p.Cut)
}

// withoutTail removes a sequence that begins with a byte and was cut, so that less than
// all of its n+1 bytes are there.
func withoutTail(data []byte, begin byte, n int) []byte {
	if i := bytes.LastIndexByte(data, begin); i >= 0 && i >= len(data)-n {
		return data[:i]
	}
	return data
}

// wholeRunes removes the first bytes of a character at the end. Otherwise, the text
// would not be valid UTF-8 and be taken for something else.
func wholeRunes(data []byte) []byte {
	for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax; i-- {
		if utf8.RuneStart(data[i]) {
			if !utf8.FullRune(data[i:]) {
				return data[:i]
			}
			break
		}
	}
	return data
}

func snippet(text, subject string, cut bool) string {
	text = withoutArmor(strings.ReplaceAll(text, "\r\n", "\n"))
	line := oneLine(withoutQuotations(text, subject))
	if line == "" && !cut {
		line = oneLine(text)
	}
	return line
}

func oneLine(text string) string {
	if len(text) > 20*SnippetLength {
		text = text[:20*SnippetLength]
	}
	// Newsletters fill up their previews with characters that nobody sees.
	words := slices.DeleteFunc(strings.Fields(text), func(word string) bool { return strings.TrimFunc(word, isSpace) == "" })
	runes := []rune(strings.ToValidUTF8(strings.Join(words, " "), ""))
	return string(runes[:min(len(runes), SnippetLength)])
}

// withoutArmor removes what OpenPGP puts into a text: all of an encrypted message, and
// the frame of a signed one.
func withoutArmor(text string) string {
	const begin = "-----BEGIN PGP "
	if !strings.Contains(text, begin) {
		return text
	}
	var out []string
	header := false
	for line := range strings.SplitSeq(text, "\n") {
		kind, armor := strings.CutPrefix(strings.TrimSpace(line), begin)
		switch {
		case armor && strings.HasPrefix(kind, "SIGNED MESSAGE"):
			header = true
		case armor:
			return strings.Join(out, "\n")
		case header:
			header = strings.TrimSpace(line) != ""
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// withoutQuotations removes earlier messages from a text, and the lines that introduce
// them. Unlike Message.Earlier, it also does so if there are answers below or between.
func withoutQuotations(text, subject string) string {
	if forwardPrefix().MatchString(subject) {
		return text
	}
	lines := strings.Split(text, "\n")
	if i := slices.IndexFunc(lines, func(line string) bool { return originalLine().MatchString(strings.TrimSpace(line)) }); i >= 0 {
		lines = lines[:i]
	}
	var out []string
	from := 0 // what comes before is in out, or was left out
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], ">") {
			continue
		}
		before := lines[from:i]
		if slices.ContainsFunc(before, forwardedText().MatchString) {
			return text
		}
		out = append(out, before[:beforeIntro(before, len(before))]...)
		for i+1 < len(lines) && strings.HasPrefix(lines[i+1], ">") {
			i++
		}
		from = i + 1
	}
	return strings.Join(append(out, lines[from:]...), "\n")
}

// unquoteHTML does the same for the beginning of an HTML text.
func unquoteHTML(input, subject string) string {
	input = input[:min(len(input), maxPreviewHTML)]
	if !quotationHint.MatchString(input) || forwardPrefix().MatchString(subject) {
		return input
	}
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return input
	}
	type quotation struct{ first, last *html.Node }
	var found []quotation
	for n := range walkNodes(doc) {
		what := kindOf(n)
		if what == none || forwardedText().MatchString(textOf(n, 1000)) {
			continue
		}
		// Without anything before it, such a header belongs to what was forwarded.
		if first, last := extent(n, what); first != nil && (what != header || visibleBefore(first)) {
			found = append(found, quotation{first, last})
		}
	}
	for _, q := range found {
		if q.first.Parent == nil || q.first.Parent != q.last.Parent {
			continue // inside of another one
		}
		for n := q.first; n != nil; {
			next := n.NextSibling
			n.Parent.RemoveChild(n)
			if n == q.last {
				break
			}
			n = next
		}
	}
	var out strings.Builder
	if html.Render(&out, doc) != nil {
		return input
	}
	return out.String()
}
