package mime

import (
	"crypto/rand"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"

	"github.com/juggle55/scrinium/internal/locale"
)

// Earlier messages at the end of a message can be folded. When in doubt, they
// are not: hiding something important is worse than showing too much.

const (
	// Folded is what an earlier message begins with in Message.HTML. The browser
	// gives it a label. No message can contain it, because the sanitizer knows no
	// such attribute.
	Folded    = `<details><summary data-earlier></summary>`
	foldedEnd = `</details>`

	maxFoldable = 1 << 20 // bytes of HTML that are looked at
)

var (
	// quotationHint saves the work for most messages.
	quotationHint = regexp.MustCompile(`(?i)<blockquote|gmail_quote|divrplyfwdmsg|appendonsend|border-top:\s*solid`)
	outlookBorder = regexp.MustCompile(`(?i)border-top:\s*solid`)
)

// What programs write above an earlier message, in all languages.
var (
	forwardedText = locale.Cached(func(s *locale.Set) *regexp.Regexp {
		return regexp.MustCompile(`^\s*-{5,}|(?i)` + s.Alternatives(func(r locale.Recognize) []string { return r.ForwardedLines }))
	})
	outlookHeader = locale.Cached(func(s *locale.Set) *regexp.Regexp {
		return regexp.MustCompile(`^\s*` + s.Alternatives(func(r locale.Recognize) []string { return r.HeaderLines }) + `:\s`)
	})
	originalLine = locale.Cached(func(s *locale.Set) *regexp.Regexp {
		return regexp.MustCompile(`(?i)^-{3,}\s*` + s.Alternatives(func(r locale.Recognize) []string { return r.OriginalLines }) + `\s*-{3,}$`)
	})
)

// Earlier splits the text into what is new and the earlier messages below it.
// The second part is empty if there is nothing to fold.
func (m *Message) Earlier() (text, earlier string) {
	if forwardPrefix().MatchString(m.Subject) {
		return m.Text, ""
	}
	lines := strings.Split(m.Text, "\n")
	blank := func(line string) bool { return strings.TrimSpace(line) == "" }
	quoted := func(line string) bool { return strings.HasPrefix(line, ">") }
	start := -1
	if i := slices.IndexFunc(lines, func(line string) bool { return originalLine().MatchString(strings.TrimSpace(line)) }); i >= 0 {
		start = i
	} else {
		first := slices.IndexFunc(lines, quoted)
		if first < 0 || slices.ContainsFunc(lines[first:], func(line string) bool { return !quoted(line) && !blank(line) }) {
			return m.Text, "" // nothing quoted, or answers below or between
		}
		start = beforeIntro(lines, first)
	}
	before := lines[:start]
	if !slices.ContainsFunc(before, func(line string) bool { return !blank(line) }) || slices.ContainsFunc(before, quoted) ||
		slices.ContainsFunc(before, func(line string) bool { return forwardedText().MatchString(line) }) {
		return m.Text, ""
	}
	return strings.TrimRight(strings.Join(before, "\n"), " \r\n"), strings.Join(lines[start:], "\n")
}

// folder marks a quotation before the sanitizer removes what identifies it.
// The marks are texts that no message can guess, and pass it like any other.
type folder struct{ begin, end string }

// mark returns the HTML with marks around the earlier messages, or the same if
// there is nothing to fold.
func (f *folder) mark(input, subject string) string {
	if len(input) > maxFoldable || !quotationHint.MatchString(input) || forwardPrefix().MatchString(subject) {
		return input
	}
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return input
	}
	first, last := findQuotation(doc)
	if first == nil {
		return input
	}
	key := rand.Text()
	f.begin, f.end = "\uE001"+key+"\uE001", "\uE002"+key+"\uE002"
	parent := first.Parent
	parent.InsertBefore(&html.Node{Type: html.TextNode, Data: f.begin}, first)
	parent.InsertBefore(&html.Node{Type: html.TextNode, Data: f.end}, last.NextSibling)
	var out strings.Builder
	if err := html.Render(&out, doc); err != nil {
		f.begin, f.end = "", ""
		return input
	}
	return out.String()
}

// fold replaces the marks in the sanitized HTML. plain is the same without
// folding.
func (f *folder) fold(sanitized string) (folded, plain string) {
	if f.begin == "" {
		return sanitized, sanitized
	}
	plain = strings.NewReplacer(f.begin, "", f.end, "").Replace(sanitized)
	begin, end := strings.Index(sanitized, f.begin), strings.Index(sanitized, f.end)
	if begin < 0 || end < begin || strings.Count(sanitized, f.begin) != 1 || strings.Count(sanitized, f.end) != 1 {
		return plain, plain
	}
	return strings.NewReplacer(f.begin, Folded, f.end, foldedEnd).Replace(sanitized), plain
}

// --- finding them ------------------------------------------------------------------

func attribute(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, prefix string) bool {
	return slices.ContainsFunc(strings.Fields(attribute(n, "class")), func(c string) bool { return strings.HasPrefix(c, prefix) })
}

func isElement(n *html.Node, name string) bool { return n.Type == html.ElementNode && n.Data == name }

// kind says how a program marks the start of an earlier message.
type kind int

const (
	none      kind = iota
	container      // everything is inside, with an introduction and a blockquote
	cited          // a blockquote; the introduction is before or inside
	header         // Outlook: everything from here on, to the end of the parent
)

func kindOf(n *html.Node) kind {
	if n.Type != html.ElementNode {
		return none
	}
	id := strings.TrimPrefix(strings.ToLower(attribute(n, "id")), "x_") // when Outlook has quoted it itself
	switch {
	case n.Data == "div" && hasClass(n, "gmail_quote"):
		return container
	case n.Data == "blockquote":
		return cited
	case id == "divrplyfwdmsg" || id == "appendonsend":
		return header
	case n.Data == "div" && outlookBorder.MatchString(attribute(n, "style")) && outlookHeader().MatchString(textOf(n, 200)):
		return header
	}
	return none
}

// findQuotation returns the first and the last of the sibling nodes to fold, or
// nil. Only the first quotation counts: if there is something below it, someone
// has answered in between.
func findQuotation(doc *html.Node) (first, last *html.Node) {
	var found *html.Node
	what := none
	for n := range walkNodes(doc) {
		if what = kindOf(n); what != none {
			found = n
			break
		}
	}
	if found == nil {
		return nil, nil
	}
	first, last = extent(found, what)
	if first == nil || first.Parent != last.Parent || visibleAfter(last) || !visibleBefore(first) || forwardedText().MatchString(textOf(found, 1000)) {
		return nil, nil
	}
	return first, last
}

// extent returns the first and the last of the sibling nodes that belong to a
// quotation with its introduction, or nil if it is none after all.
func extent(found *html.Node, what kind) (first, last *html.Node) {
	first, last = found, found
	switch what {
	case container:
		if !onlyIntroduced(found) {
			return nil, nil
		}
	case cited:
		intro := previousVisible(found)
		introduced := intro != nil && strings.HasSuffix(strings.TrimSpace(textOf(intro, 1000)), ":")
		if !introduced && !strings.EqualFold(attribute(found, "type"), "cite") {
			return nil, nil // someone else is quoted, such as an author
		}
		if introduced && (intro.Type == html.TextNode || len(strings.TrimSpace(textOf(intro, 1000))) < 500) && !hasAnswer(intro) {
			first = intro
		}
	case header:
		// Word puts the header into a box of its own.
		for found.Parent != nil && isElement(found.Parent, "div") && previousVisible(found) == nil && !visibleAfterIn(found, found.Parent) {
			found = found.Parent
		}
		first = found
		for s := found.PrevSibling; s != nil && !hasVisible(s); s = s.PrevSibling {
			if isElement(s, "hr") {
				first = s
			}
		}
		last = found.Parent.LastChild
	}
	return first, last
}

// hasAnswer reports whether a node before a blockquote has more than the
// introduction: a line of its own above it.
func hasAnswer(n *html.Node) bool {
	if n.Type == html.TextNode {
		return false
	}
	lines, text := 0, false
	for c := range walkNodes(n) {
		switch {
		case c.Type == html.TextNode && strings.TrimFunc(c.Data, isSpace) != "":
			text = true
		case c != n && text && (isElement(c, "br") || isElement(c, "div") || isElement(c, "p")):
			lines, text = lines+1, false
		}
	}
	return lines > 0 && text
}

// onlyIntroduced reports whether a container has text, then a blockquote, and
// nothing after it.
func onlyIntroduced(n *html.Node) bool {
	quoted := false
	for c := range walkNodes(n) {
		if c != n && isElement(c, "blockquote") && !quoted {
			quoted = true
			if visibleAfterIn(c, n) {
				return false
			}
		}
	}
	return quoted
}

// walkNodes goes through what can be seen, in the order of the text.
func walkNodes(root *html.Node) func(yield func(*html.Node) bool) {
	return func(yield func(*html.Node) bool) {
		for n := root; n != nil; {
			skip := n.Type == html.ElementNode && slices.Contains([]string{"head", "style", "script", "title", "template", "noscript"}, n.Data)
			if !skip && !yield(n) {
				return
			}
			if n.FirstChild != nil && !skip {
				n = n.FirstChild
				continue
			}
			for n != root && n.NextSibling == nil {
				n = n.Parent
			}
			if n == root {
				return
			}
			n = n.NextSibling
		}
	}
}

func isSpace(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || r == '\u034f' }

func isVisible(n *html.Node) bool {
	return isElement(n, "img") || (n.Type == html.TextNode && strings.TrimFunc(n.Data, isSpace) != "")
}

func hasVisible(n *html.Node) bool {
	for c := range walkNodes(n) {
		if isVisible(c) {
			return true
		}
	}
	return false
}

func visibleAfter(n *html.Node) bool { return visibleAfterIn(n, nil) }

// visibleAfterIn looks at everything behind n, up to the end of root.
func visibleAfterIn(n, root *html.Node) bool {
	for ; n != nil && n != root; n = n.Parent {
		for s := n.NextSibling; s != nil; s = s.NextSibling {
			if hasVisible(s) {
				return true
			}
		}
	}
	return false
}

func visibleBefore(n *html.Node) bool {
	for ; n != nil; n = n.Parent {
		for s := n.PrevSibling; s != nil; s = s.PrevSibling {
			if hasVisible(s) {
				return true
			}
		}
	}
	return false
}

func previousVisible(n *html.Node) *html.Node {
	for s := n.PrevSibling; s != nil; s = s.PrevSibling {
		if hasVisible(s) {
			return s
		}
	}
	return nil
}

// textOf returns the beginning of the text in a node.
func textOf(n *html.Node, limit int) string {
	var out strings.Builder
	for c := range walkNodes(n) {
		if c.Type == html.TextNode {
			out.WriteString(c.Data)
		}
		if out.Len() > limit {
			break
		}
	}
	return out.String()
}
