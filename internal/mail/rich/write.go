package rich

import (
	"cmp"
	"html"
	"strconv"
	"strings"
)

// --- plain text --------------------------------------------------------------------

// Text returns the plain version, which is good to read by itself.
func (d Doc) Text() string {
	var out strings.Builder
	var numbers [maxLevel + 1]int
	images := 0
	for i, b := range d {
		if i > 0 {
			out.WriteByte('\n')
		}
		prefix := strings.Repeat(">", b.Quote)
		first, next := "", ""
		switch b.Kind {
		case Bullet, Number:
			if i == 0 || !d[i-1].Kind.isItem() || d[i-1].Quote != b.Quote {
				numbers = [maxLevel + 1]int{}
			}
			clear(numbers[b.Level+1:])
			first = "- "
			if b.Kind == Number {
				numbers[b.Level]++
				first = strconv.Itoa(numbers[b.Level]) + ". "
			} else {
				numbers[b.Level] = 0
			}
			indent := strings.Repeat("   ", b.Level)
			first, next = indent+first, indent+strings.Repeat(" ", len(first))
		case Code:
			first, next = "    ", "    "
		}
		text := b.plain()
		if b.Image != nil {
			images++
			text = "[" + cmp.Or(b.Image.Alt, "image-"+strconv.Itoa(images)) + "]"
		}
		for j, line := range strings.Split(text, "\n") {
			if j > 0 {
				out.WriteByte('\n')
				first = next
			}
			line = first + line
			if b.Quote > 0 && strings.TrimSpace(line) != "" {
				out.WriteString(prefix + " ")
			} else {
				out.WriteString(prefix)
			}
			if b.Kind != Paragraph {
				line = strings.TrimRight(line, " ")
			}
			out.WriteString(line)
		}
	}
	return out.String()
}

func (b Block) plain() string {
	if b.Kind == Code {
		return b.text()
	}
	var out strings.Builder
	for i, s := range b.Spans {
		text := s.Text
		for _, m := range []struct {
			on   bool
			mark string
		}{{s.Code, "`"}, {s.Strike, "~"}, {s.Italic, "_"}, {s.Bold, "*"}} {
			if m.on {
				text = around(text, m.mark)
			}
		}
		// The address goes behind the last part of a link that looks different.
		if s.Link != "" && (i == len(b.Spans)-1 || b.Spans[i+1].Link != s.Link) {
			shown := ""
			for j := i; j >= 0 && b.Spans[j].Link == s.Link; j-- {
				shown = b.Spans[j].Text + shown
			}
			if address := strings.TrimPrefix(s.Link, "mailto:"); !strings.EqualFold(strings.TrimSpace(shown), address) && strings.TrimSpace(shown) != s.Link {
				trimmed := strings.TrimRight(text, " \n")
				text = trimmed + " <" + address + ">" + text[len(trimmed):]
			}
		}
		out.WriteString(text)
	}
	return out.String()
}

// around puts marks next to the words, not next to spaces.
func around(text, mark string) string {
	inner := strings.Trim(text, " \n")
	at := strings.Index(text, inner)
	return text[:at] + mark + inner + mark + text[at+len(inner):]
}

// --- HTML ----------------------------------------------------------------------------

// Few styles that mail programs know, and no classes. Without them, programs add
// different distances.
const (
	lineStyle  = ` style="margin:0"`
	quoteStyle = ` type="cite" style="margin:0 0 0 0.8ex;border-left:2px solid #ccc;padding-left:1ex"`
	codeStyle  = ` style="margin:0;font-family:monospace;white-space:pre-wrap"`
	listStyle  = ` style="margin:0 0 0 1.5em;padding:0"`
)

var listTag = map[Kind]string{Bullet: "ul", Number: "ol"}

// Source says where an image is for whoever reads the HTML, and how wide it is in pixels. An
// empty address leaves only its description.
type Source func(*Image) (address string, width int)

// HTML returns the version for other mail programs.
func (d Doc) HTML(images Source) string {
	var out strings.Builder
	quote := 0
	var lists []Kind // that are open, each inside an item of the one before
	closeLists := func(level int) {
		for len(lists) > level {
			out.WriteString("</li></" + listTag[lists[len(lists)-1]] + ">")
			lists = lists[:len(lists)-1]
		}
	}
	for i := 0; i < len(d); i++ {
		b := d[i]
		if b.Quote != quote || !b.Kind.isItem() {
			closeLists(0)
		}
		for ; quote < b.Quote; quote++ {
			out.WriteString("<blockquote" + quoteStyle + ">")
		}
		for ; quote > b.Quote; quote-- {
			out.WriteString("</blockquote>")
		}
		content := b.html()
		switch b.Kind {
		case Picture:
			out.WriteString("<p" + lineStyle + ">" + b.Image.html(images) + "</p>")
		case Bullet, Number:
			closeLists(b.Level + 1)
			if len(lists) == b.Level+1 && lists[b.Level] != b.Kind {
				closeLists(b.Level)
			}
			if len(lists) == b.Level+1 {
				out.WriteString("</li>")
			} else {
				out.WriteString("<" + listTag[b.Kind] + listStyle + ">")
				lists = append(lists, b.Kind)
			}
			out.WriteString("<li>" + content)
		case Heading:
			out.WriteString("<h3" + lineStyle + ">" + content + "</h3>")
		case Code:
			out.WriteString("<pre" + codeStyle + ">\n") // the first line feed does not count
			for ; ; i++ {
				out.WriteString(html.EscapeString(d[i].text()))
				if i+1 == len(d) || d[i+1].Kind != Code || d[i+1].Quote != b.Quote {
					break
				}
				out.WriteByte('\n')
			}
			out.WriteString("\n</pre>")
		default:
			out.WriteString("<p" + lineStyle + ">" + content + "</p>")
		}
		out.WriteByte('\n')
	}
	closeLists(0)
	out.WriteString(strings.Repeat("</blockquote>", quote))
	return out.String()
}

func (i *Image) html(images Source) string {
	address, natural := "", 0
	if images != nil {
		address, natural = images(i)
	}
	if address == "" {
		if i.Alt == "" {
			return "<br>"
		}
		return "[" + html.EscapeString(i.Alt) + "]"
	}
	width := widths[i.Size]
	if natural > 0 {
		width = min(width, natural)
	}
	style := "width:" + strconv.Itoa(width) + "px;max-width:100%;height:auto"
	if i.Size == Full {
		style = "width:100%;height:auto"
		if natural > 0 {
			style += ";max-width:" + strconv.Itoa(natural) + "px"
		}
	}
	return `<img src="` + html.EscapeString(address) + `" alt="` + html.EscapeString(i.Alt) + `" width="` + strconv.Itoa(width) + `" style="` + style + `">`
}

func (b Block) html() string {
	if len(b.Spans) == 0 {
		return "<br>"
	}
	var out strings.Builder
	atStart := true // where spaces would get lost
	for i := 0; i < len(b.Spans); i++ {
		s := b.Spans[i]
		if s.Link != "" && (i == 0 || b.Spans[i-1].Link != s.Link) {
			out.WriteString(`<a href="` + html.EscapeString(s.Link) + `">`)
		}
		var closing string
		for _, m := range []struct {
			on  bool
			tag string
		}{{s.Bold, "strong"}, {s.Italic, "em"}, {s.Strike, "s"}, {s.Code, "code"}} {
			if m.on {
				out.WriteString("<" + m.tag + ">")
				closing = "</" + m.tag + ">" + closing
			}
		}
		runes := []rune(s.Text)
		for j, r := range runes {
			last := j == len(runes)-1 && i == len(b.Spans)-1
			switch {
			case r == '\n':
				out.WriteString("<br>")
				if last {
					out.WriteString("<br>") // browsers drop a single one at the end
				}
				atStart = true
				continue
			case r == ' ' && (atStart || last || j+1 < len(runes) && runes[j+1] == '\n'):
				out.WriteString("&nbsp;")
				atStart = false
				continue
			case r == ' ':
				out.WriteByte(' ')
				atStart = true // the next one would be lost
				continue
			}
			out.WriteString(html.EscapeString(string(r)))
			atStart = false
		}
		out.WriteString(closing)
		if s.Link != "" && (i == len(b.Spans)-1 || b.Spans[i+1].Link != s.Link) {
			out.WriteString("</a>")
		}
	}
	return out.String()
}
