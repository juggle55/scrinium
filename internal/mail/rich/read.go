package rich

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Finder says what becomes of an image with an address: an image, some text in its place, or
// nothing.
type Finder func(address, alt string) (image *Image, text string)

// FromHTML reads what fits into the structure: from messages to be quoted, and
// from what the user pastes. Tables become text. Without a Finder, images are left out.
func FromHTML(text string, images Finder) Doc {
	root, err := html.Parse(strings.NewReader(text))
	if err != nil {
		return Doc{}
	}
	r := &reader{images: images}
	r.walk(root, state{kind: Paragraph})
	r.end()
	for i := range r.doc {
		for j := range r.doc[i].Spans {
			r.doc[i].Spans[j].Text = strings.ReplaceAll(r.doc[i].Spans[j].Text, string(keptSpace), " ")
		}
	}
	return Clean(Clean(r.doc).trimmed()) // the first item of a list may be gone
}

// trimmed leaves out empty lines around the text, which are the business of the
// page.
func (d Doc) trimmed() Doc {
	for len(d) > 0 && len(d[0].Spans) == 0 && d[0].Image == nil {
		d = d[1:]
	}
	for len(d) > 0 && len(d[len(d)-1].Spans) == 0 && d[len(d)-1].Image == nil {
		d = d[:len(d)-1]
	}
	return d
}

// state is what an element passes on to those inside of it.
type state struct {
	kind  Kind
	quote int
	level int // of the list, 0 outside of lists
	span  Span
	pre   bool
	depth int
}

type reader struct {
	doc     Doc
	current *Block
	// space is set after a space that would show nothing twice.
	space bool
	// item is a list item that has no line of its own yet.
	item   *Block
	images Finder
	// afterImage is set right after one: a line break there only ends its line.
	afterImage bool
}

const maxDepth = 400

// skipped have contents that are no text.
var skipped = map[string]bool{"head": true, "script": true, "style": true, "title": true, "template": true, "noscript": true, "textarea": true,
	"select": true, "iframe": true, "object": true, "svg": true, "math": true, "summary": true, "button": true, "audio": true, "video": true}

var blocks = map[string]bool{"p": true, "div": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "ul": true, "ol": true, "li": true,
	"blockquote": true, "pre": true, "table": true, "tr": true, "article": true, "section": true, "header": true, "footer": true, "main": true, "nav": true,
	"aside": true, "address": true, "center": true, "dl": true, "dt": true, "dd": true, "figure": true, "figcaption": true, "details": true, "caption": true, "hr": true, "body": true}

func (r *reader) end() { r.current, r.space = nil, true }

func (r *reader) block(s state) *Block {
	r.afterImage = false
	if r.current == nil {
		b := Block{Kind: s.kind, Quote: s.quote}
		if r.item != nil {
			b.Kind, b.Level, r.item = r.item.Kind, r.item.Level, nil
		} else if s.kind.isItem() {
			b.Kind = Paragraph // a second paragraph inside of an item
		}
		r.doc = append(r.doc, b)
		r.current = &r.doc[len(r.doc)-1]
		r.space = true
	}
	return r.current
}

func (r *reader) walk(n *html.Node, s state) {
	if s.depth++; s.depth > maxDepth || len(r.doc) > 2*MaxBlocks {
		return
	}
	switch n.Type {
	case html.TextNode:
		r.text(n.Data, s)
		return
	case html.ElementNode:
	case html.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			r.walk(c, s)
		}
		return
	default:
		return
	}
	if skipped[n.Data] {
		return
	}
	style := attribute(n, "style")
	if hidden.MatchString(style) {
		return
	}
	switch n.Data {
	case "br":
		if attribute(n, "class") == "Apple-interchange-newline" {
			return
		}
		if r.afterImage {
			r.afterImage = false
			return
		}
		b := r.block(s)
		b.Spans = append(b.Spans, Span{Text: "\n"})
		r.space = true
		return
	case "img":
		r.image(n, style, s)
		return
	case "b", "strong":
		s.span.Bold = !lightWeight.MatchString(style) // Google Docs wraps everything into <b style="font-weight:normal">
	case "i", "em", "cite", "var", "dfn":
		s.span.Italic = true
	case "s", "strike", "del":
		s.span.Strike = true
	case "code", "kbd", "samp", "tt":
		s.span.Code = true
	case "a":
		s.span.Link = CleanLink(attribute(n, "href"))
	case "h1", "h2", "h3", "h4", "h5", "h6":
		s.kind, s.span.Bold = Heading, false
	case "pre":
		s.kind, s.pre = Code, true
	case "blockquote":
		s.quote++
		s.kind, s.level = Paragraph, 0
	case "ul", "ol":
		s.level++
		s.kind = Bullet
		if n.Data == "ol" {
			s.kind = Number
		}
	}
	if n.Data != "b" && n.Data != "strong" && boldStyle.MatchString(style) && s.kind != Heading {
		s.span.Bold = true
	}
	s.span.Italic = s.span.Italic || italicStyle.MatchString(style)
	s.span.Strike = s.span.Strike || strikeStyle.MatchString(style)

	isBlock := blocks[n.Data]
	if isBlock {
		if r.current != nil {
			r.trim()
		}
		r.end()
		r.afterImage = false
	}
	if n.Data == "li" {
		if s.level == 0 { // without a list
			s.level, s.kind = 1, Bullet
		}
		r.item = &Block{Kind: s.kind, Level: s.level - 1}
	}
	if word := wordItem(n, style); word != nil {
		r.item = word
	}
	before := len(r.doc)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if word := attribute(c, "style"); ignoredByWord.MatchString(word) {
			continue // the bullet, written as text
		}
		r.walk(c, s)
		if c.Type == html.ElementNode && (c.Data == "td" || c.Data == "th") && r.current != nil && !r.space {
			r.current.Spans = append(r.current.Spans, Span{Text: " "})
			r.space = true
		}
	}
	if !isBlock {
		return
	}
	if len(r.doc) == before && (n.Data == "p" && !hasElement(n) || n.Data == "li") {
		r.block(s) // an empty line, or an empty item
	}
	if r.current != nil {
		r.trim()
	}
	r.end()
	if n.Data == "li" {
		r.item = nil
	}
}

// image ends the line before it, because an image has one of its own.
func (r *reader) image(n *html.Node, style string, s state) {
	if r.images == nil {
		return
	}
	image, text := r.images(attribute(n, "src"), attribute(n, "alt"))
	if image == nil {
		if text != "" {
			r.text(text, s)
		}
		return
	}
	if r.current != nil {
		r.trim()
		if len(r.current.Spans) == 0 || r.current.text() == "" {
			r.doc = r.doc[:len(r.doc)-1] // there was nothing but a break
		}
	}
	r.end()
	image.Size = sizeOf(attribute(n, "width"), style)
	r.doc = append(r.doc, Block{Kind: Picture, Quote: s.quote, Spans: []Span{}, Image: image})
	r.afterImage = true
}

var (
	styleWidth = regexp.MustCompile(`(?i)(?:^|;)\s*width\s*:\s*(\d{1,5})(?:\.\d+)?(px|%)`)
	pixels     = regexp.MustCompile(`^\s*(\d{1,5})(px)?\s*$`)
)

// sizeOf returns the size next to what a program has written.
func sizeOf(attribute, style string) Size {
	text := ""
	if m := styleWidth.FindStringSubmatch(style); m != nil {
		if m[2] == "%" {
			return Full
		}
		text = m[1]
	} else if m := pixels.FindStringSubmatch(attribute); m != nil {
		text = m[1]
	}
	width, err := strconv.Atoi(text)
	switch {
	case err != nil || width > (widths[Medium]+widths[Full])/2:
		return Full
	case width > (widths[Small]+widths[Medium])/2:
		return Medium
	}
	return Small
}

// trim removes what a browser does not show at the end of a block.
func (r *reader) trim() {
	b := r.current
	for i := len(b.Spans) - 1; i >= 0 && b.Kind != Code; i-- {
		s := &b.Spans[i]
		if s.Text = strings.TrimRight(s.Text, " "); s.Text != "" {
			s.Text = strings.TrimSuffix(s.Text, "\n") // the last break only keeps the line open
			break
		}
	}
}

func (r *reader) text(text string, s state) {
	if s.pre {
		b := r.block(s)
		b.Spans = append(b.Spans, Span{Text: strings.TrimSuffix(text, "\n")})
		return
	}
	var out strings.Builder
	for _, c := range text {
		switch c {
		case ' ', '\t', '\r', '\n', '\f':
			if !r.space && r.current != nil || r.current == nil && out.Len() > 0 && !r.space {
				out.WriteByte(' ')
				r.space = true
			}
			continue
		case '\u200b', '\ufeff', '\u00ad', '\u034f', '\u200c': // fillers of newsletters
			continue
		}
		if r.current == nil {
			r.block(s)
		}
		r.space = false
		if c == '\u00a0' {
			c = keptSpace
		}
		out.WriteRune(c)
	}
	if out.Len() > 0 {
		span := s.span
		span.Text = out.String()
		r.current.Spans = append(r.current.Spans, span)
	}
}

// keptSpace stands for a space that a browser shows in any place.
const keptSpace = '\ue001'

func attribute(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasElement(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (blocks[c.Data] || c.Data == "img" || hasElement(c)) {
			return true
		}
	}
	return false
}

var (
	hidden        = regexp.MustCompile(`(?i)(display\s*:\s*none|visibility\s*:\s*hidden)`)
	boldStyle     = regexp.MustCompile(`(?i)font-weight\s*:\s*(bold|[6-9]00)`)
	lightWeight   = regexp.MustCompile(`(?i)font-weight\s*:\s*(normal|[1-5]00)`)
	italicStyle   = regexp.MustCompile(`(?i)font-style\s*:\s*(italic|oblique)`)
	strikeStyle   = regexp.MustCompile(`(?i)text-decoration[a-z-]*\s*:[^;]*line-through`)
	ignoredByWord = regexp.MustCompile(`(?i)mso-list\s*:\s*ignore`)
	wordList      = regexp.MustCompile(`(?i)mso-list\s*:\s*l\d+\s+level(\d)`)
	numbering     = regexp.MustCompile(`^\s*\(?[0-9a-zA-Z]{1,3}[.)]`)
)

// wordItem recognizes a list from Word, which writes paragraphs with a bullet.
func wordItem(n *html.Node, style string) *Block {
	m := wordList.FindStringSubmatch(style)
	if m == nil || n.Data != "p" {
		return nil
	}
	b := &Block{Kind: Bullet, Level: int(m[1][0]-'0') - 1}
	var mark func(n *html.Node) string
	mark = func(n *html.Node) string {
		if n.Type == html.ElementNode && ignoredByWord.MatchString(attribute(n, "style")) {
			return textOf(n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if t := mark(c); t != "" {
				return t
			}
		}
		return ""
	}
	if numbering.MatchString(mark(n)) {
		b.Kind = Number
	}
	return b
}

func textOf(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var out []string
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, textOf(c))
	}
	return strings.Join(out, "")
}
