// Package rich has the structure of formatted text that the user writes. It is
// flat, a list of lines, so nothing can be nested in a wrong way. What does not
// fit into it does not exist, neither in a draft nor in a message.
package rich

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Doc is a formatted text.
type Doc []Block

// Block is a line or a paragraph.
type Block struct {
	Kind Kind `json:"kind"`
	// Quote is how deep it is quoted, 0 for what the user has written.
	Quote int `json:"quote,omitempty"`
	// Level is how deep the list is inside of others, only for items.
	Level int    `json:"level,omitempty"`
	Spans []Span `json:"spans"`
	// Image is only there for an image, which has no text.
	Image *Image `json:"image,omitempty"`
}

// Image is a picture between two lines.
type Image struct {
	// Upload is a file of the same draft. Whoever stores or sends a text has to see to that,
	// see KeepImages.
	Upload int64 `json:"upload"`
	// Alt says what can be seen, for whoever cannot see it. It can be empty.
	Alt  string `json:"alt,omitempty"`
	Size Size   `json:"size"`
	// Part is where the image is in a message that was read. It is never stored.
	Part string `json:"-"`
}

// Size is how wide an image is shown.
type Size string

const (
	Small  Size = "small"
	Medium Size = "medium"
	Full   Size = "full" // as wide as the text
)

// widths are in pixels. The one of Full is for programs that do not know any other.
var widths = map[Size]int{Small: 200, Medium: 400, Full: 600}

// Kind is what a block is.
type Kind string

const (
	Paragraph Kind = "text"
	Heading   Kind = "heading"
	Code      Kind = "code"   // a line in a fixed font
	Bullet    Kind = "bullet" // an item of a list
	Number    Kind = "number" // an item of a numbered list
	Picture   Kind = "image"
)

// Span is text that looks the same everywhere. A line feed in it is a new line
// in the same block.
type Span struct {
	Text   string `json:"text"`
	Bold   bool   `json:"bold,omitempty"`
	Italic bool   `json:"italic,omitempty"`
	Strike bool   `json:"strike,omitempty"`
	Code   bool   `json:"code,omitempty"`
	// Link is a web or mail address, or empty.
	Link string `json:"link,omitempty"`
}

const (
	// MaxBlocks is how many lines the editor takes. It gets slow with more.
	MaxBlocks = 5000
	maxQuote  = 10
	maxLevel  = 5
	maxLink   = 2000
	maxAlt    = 500
)

func (k Kind) isItem() bool { return k == Bullet || k == Number }

func (s Span) looksLike(t Span) bool {
	s.Text, t.Text = "", ""
	return s == t
}

// Clean returns the text the way this package writes it. Unknown things become
// ordinary text, so it is safe for whatever a browser sends.
func Clean(d Doc) Doc {
	out := Doc{}
	for _, b := range d {
		if b.Kind == Picture {
			if image := b.Image.clean(); image != nil {
				out = append(out, Block{Kind: Picture, Quote: min(max(b.Quote, 0), maxQuote), Spans: []Span{}, Image: image})
			}
			continue
		}
		b.Image = nil
		switch b.Kind {
		case Heading, Code, Bullet, Number:
		default:
			b.Kind = Paragraph
		}
		b.Quote = min(max(b.Quote, 0), maxQuote)
		b.Level = min(max(b.Level, 0), maxLevel)
		if !b.Kind.isItem() {
			b.Level = 0
		} else if n := len(out); n == 0 || !out[n-1].Kind.isItem() || out[n-1].Quote != b.Quote {
			b.Level = 0 // a list begins outside
		} else {
			b.Level = min(b.Level, out[n-1].Level+1)
		}
		spans := []Span{}
		for _, s := range b.Spans {
			s.Link = CleanLink(s.Link)
			for part := range strings.SplitAfterSeq(cleanText(s.Text), "\n") {
				if text, found := strings.CutSuffix(part, "\n"); found {
					spans = add(add(spans, s, text, b.Kind), Span{}, "\n", b.Kind)
				} else {
					spans = add(spans, s, text, b.Kind)
				}
			}
		}
		b.Spans = merge(spans)
		if b.Kind == Code && strings.Contains(b.text(), "\n") {
			for line := range strings.SplitSeq(b.text(), "\n") {
				c := Block{Kind: Code, Quote: b.Quote, Spans: []Span{}}
				if line != "" {
					c.Spans = []Span{{Text: line}}
				}
				out = append(out, c)
			}
			continue
		}
		out = append(out, b)
	}
	return out
}

// clean returns nil if there is no image.
func (i *Image) clean() *Image {
	if i == nil || i.Upload <= 0 && i.Part == "" {
		return nil
	}
	out := *i
	alt := []rune(strings.Join(strings.Fields(cleanText(i.Alt)), " "))
	out.Alt = strings.TrimSpace(string(alt[:min(len(alt), maxAlt)]))
	if widths[out.Size] == 0 {
		out.Size = Medium
	}
	return &out
}

// Images returns all of them. The same one can be there several times.
func (d Doc) Images() (out []*Image) {
	for _, b := range d {
		if b.Image != nil {
			out = append(out, b.Image)
		}
	}
	return out
}

// KeepImages leaves out the images for which keep is false. What a browser sends can name the
// files of someone else.
func (d Doc) KeepImages(keep func(*Image) bool) Doc {
	out := Doc{}
	for _, b := range d {
		if b.Image == nil || keep(b.Image) {
			out = append(out, b)
		}
	}
	return out
}

// add appends a piece that looks like s. What cannot be seen looks like nothing.
func add(spans []Span, s Span, text string, kind Kind) []Span {
	if text == "" {
		return spans
	}
	if kind == Code || strings.Trim(text, " \n") == "" {
		s = Span{}
	}
	s.Text = text
	return append(spans, s)
}

// merge joins neighbours that look the same.
func merge(spans []Span) []Span {
	out := []Span{}
	for i := 0; i < len(spans); {
		s := spans[i]
		var text strings.Builder
		for ; i < len(spans) && spans[i].looksLike(s); i++ {
			text.WriteString(spans[i].Text)
		}
		s.Text = text.String()
		out = append(out, s)
	}
	return out
}

func (b Block) text() string {
	var out strings.Builder
	for _, s := range b.Spans {
		out.WriteString(s.Text)
	}
	return out.String()
}

func cleanText(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ", "\u00a0", " ", "\u2028", "\n", "\u2029", "\n").Replace(strings.ToValidUTF8(s, string(utf8.RuneError)))
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// CleanLink returns an address that a link may have, or "".
func CleanLink(link string) string {
	link = strings.TrimSpace(link)
	u, err := url.Parse(link)
	if err != nil || len(link) > maxLink || strings.ContainsFunc(link, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return ""
		}
	case "mailto":
	default:
		return ""
	}
	return link
}

// IsPlain reports whether plain text says the same. Quotations do not count as
// formatting.
func (d Doc) IsPlain() bool {
	for _, b := range d {
		if b.Kind != Paragraph {
			return false
		}
		for _, s := range b.Spans {
			if !s.looksLike(Span{}) {
				return false
			}
		}
	}
	return true
}

// Quoted returns the text one level deeper.
func (d Doc) Quoted() Doc {
	out := make(Doc, len(d))
	for i, b := range d {
		b.Quote++
		out[i] = b
	}
	return out
}

// WithoutSignature leaves out the signature of who has written it. It can stand
// above an earlier message, which stays.
func (d Doc) WithoutSignature() Doc {
	start := -1
	for i, b := range d {
		if b.Quote == 0 && b.Kind == Paragraph && strings.TrimRight(b.text(), " ") == "--" {
			start = i
		} else if b.Quote > 0 && start >= 0 {
			// "On Monday, Bob wrote:" belongs to what is quoted.
			if i > start+1 && strings.HasSuffix(strings.TrimSpace(d[i-1].text()), ":") {
				i--
			}
			return append(append(Doc{}, d[:start]...), d[i:]...)
		}
	}
	if start <= 0 {
		return d // none, or nothing else
	}
	return append(Doc{}, d[:start]...)
}

var forwardLine = regexp.MustCompile(`^-{10} .+ -{10}$`)

// Own returns what somebody has written themselves: without a signature, without images, and
// without an earlier message that is quoted or passed on.
func (d Doc) Own() Doc {
	out := Doc{}
	d = d.WithoutSignature()
	for i, b := range d {
		text := strings.TrimSpace(b.text())
		if b.Quote == 0 && forwardLine.MatchString(text) {
			break
		}
		if b.Image != nil || b.Quote > 0 || strings.HasSuffix(text, ":") && i+1 < len(d) && d[i+1].Quote > 0 {
			continue // "On Monday, Bob wrote:" belongs to what is quoted
		}
		out = append(out, b)
	}
	if t := strings.TrimSpace(out.Text()); t == "--" || strings.HasPrefix(t, "-- \n") {
		return Doc{} // nothing but the signature
	}
	return out.trimmed()
}

// FromText makes a formatted text from a plain one, line by line.
func FromText(text string) Doc {
	d := Doc{}
	for line := range strings.SplitSeq(cleanText(text), "\n") {
		b := Block{Kind: Paragraph, Spans: []Span{}}
		for strings.HasPrefix(line, ">") && b.Quote < maxQuote {
			b.Quote++
			line = strings.TrimPrefix(line, ">")
			if rest := strings.TrimPrefix(line, " "); strings.HasPrefix(rest, ">") {
				line = rest // "> > "
			}
		}
		if b.Quote > 0 {
			line = strings.TrimPrefix(line, " ")
		}
		if line != "" {
			b.Spans = []Span{{Text: line}}
		}
		d = append(d, b)
	}
	return d
}
