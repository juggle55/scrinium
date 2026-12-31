// Package mime turns a raw message into something that is safe to show. Mail
// is hostile input: parsing never fails, but it may find less than was meant.
package mime

import (
	"bytes"
	"html"
	"io"
	"log/slog"
	"mime"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"
)

const (
	maxDepth = 20      // of nested parts
	maxParts = 500     // in one message
	maxText  = 2 << 20 // bytes of one text or HTML part
)

// Message is a parsed message.
type Message struct {
	Subject      string
	From, To, Cc []Address
	ReplyTo      []Address
	DeliveredTo  []string  // where the servers on the way have put it
	ReturnPath   string    // where errors go, as the last server has noted it
	Date         time.Time // zero if missing or invalid
	MessageID    string    // like those below without angle brackets
	InReplyTo    []string
	References   []string
	Text         string // derived from the HTML if there is no plain text
	// HTML is sanitized, or empty if there is none. Images have the address
	// "part:ID" if they belong to the message and "remote:N" (an index into
	// RemoteImages) if they do not; neither means anything to a browser. Earlier
	// messages at the end begin with Folded.
	HTML         string
	RemoteImages []string
	Parts        []Part // attachments and inline images
	// Incomplete is set if the message is damaged or exceeds the limits.
	Incomplete bool

	authResults string // the topmost header, see Checks
	unquoted    string // for Snippet, if Text comes from HTML with a quotation

	unsubscribing unsubscribing // see Unsubscribe

	// Envelope is set if the message is encrypted or signed, see envelope.go.
	Envelope Envelope
	// Secret means that it was encrypted, see Unwrap.
	Secret bool
	// openSubject is the one that everybody could read, if Subject is another one.
	openSubject string
}

// Address is a name and an email address, of which one may be empty.
type Address struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

// Part is an attachment or an inline image.
type Part struct {
	ID     string // position in the message, like "2.1"
	Name   string
	Type   string // as claimed by the sender, never to be trusted
	Inline bool   // shown inside the HTML
	Data   []byte

	contentID string
	// method and charset are those of a calendar part.
	method, charset string
}

// Invitation returns the first calendar object with a method (RFC 6047). Many
// programs send it twice, as another version of the text and as a file.
func (m *Message) Invitation() (data, method string, ok bool) {
	for _, p := range m.Parts {
		if p.Type == "text/calendar" && p.method != "" {
			return toUTF8(p.Data, p.charset, false), p.method, true
		}
	}
	return "", "", false
}

// Size estimates the memory a message takes.
func (m *Message) Size() int {
	n := 1024 + len(m.Envelope.Data) + len(m.Envelope.Signature) + len(m.Text) + len(m.HTML) + len(m.authResults) + len(m.unquoted)
	for _, u := range m.RemoteImages {
		n += len(u)
	}
	for _, p := range m.Parts {
		n += len(p.Data) + 256
	}
	return n
}

// Parse reads a message.
func Parse(raw []byte) *Message {
	p := parser{msg: &Message{}}
	return p.parse(raw)
}

func (p *parser) parse(raw []byte) *Message {
	header, body := p.split(raw)
	h := mail.Header{Header: header}
	p.msg.Subject = headerText(&header, "Subject")
	p.msg.From, p.msg.To, p.msg.Cc = addresses(&h, "From"), addresses(&h, "To"), addresses(&h, "Cc")
	p.msg.ReplyTo = addresses(&h, "Reply-To")
	p.msg.DeliveredTo = append(deliveredTo(&header, "Delivered-To"), deliveredTo(&header, "X-Original-To")...)
	p.msg.ReturnPath = strings.Trim(strings.TrimSpace(clean(header.Get("Return-Path"))), "<>")
	p.msg.authResults = header.Get("Authentication-Results")
	p.msg.unsubscribing = readUnsubscribing(&header)
	p.msg.Date, _ = h.Date()
	if ids := messageIDs(&header, "Message-Id"); len(ids) > 0 {
		p.msg.MessageID = ids[0]
	}
	p.msg.InReplyTo, p.msg.References = messageIDs(&header, "In-Reply-To"), messageIDs(&header, "References")

	content := p.walk(header, body, "", 0)
	p.msg.Text = content.text
	p.sanitize(content.html)
	p.findEnvelope(header, body)
	return p.msg
}

type parser struct {
	msg   *Message
	parts int
	// unflow joins lines that were only broken for reading, see draft.go.
	unflow bool
}

// content is what a part contributes to the message text. html has one entry
// per HTML part, because one that is cut off must not swallow the next.
type content struct {
	text string
	html []string
}

func (p *parser) walk(header message.Header, body []byte, id string, depth int) content {
	if p.parts++; p.parts > maxParts || depth > maxDepth {
		p.msg.Incomplete = true
		return content{}
	}
	mediaType, params := contentType(&header)
	if strings.HasPrefix(mediaType, "multipart/") && params["boundary"] != "" {
		sections, complete := splitParts(body, params["boundary"])
		if !complete {
			p.msg.Incomplete = true
		}
		var children []content
		for i, section := range sections {
			if p.parts > maxParts {
				break
			}
			childID := strconv.Itoa(i + 1)
			if id != "" {
				childID = id + "." + childID
			}
			h, b := p.split(section)
			children = append(children, p.walk(h, b, childID, depth+1))
		}
		if mediaType == "multipart/alternative" {
			return choose(children)
		}
		return join(children)
	}
	if id == "" {
		id = "1"
	}

	disposition, _, _ := header.ContentDisposition()
	name := fileName(&header)
	isText := mediaType == "text/plain" || mediaType == "text/html" || strings.HasPrefix(mediaType, "multipart/")
	data := decode(header, mediaType, body)
	if isText && name == "" && !strings.EqualFold(disposition, "attachment") {
		if len(data) > maxText {
			data = data[:maxText]
			p.msg.Incomplete = true
		}
		if mediaType == "text/html" {
			return content{html: []string{toUTF8(data, params["charset"], true)}}
		}
		text := strings.ReplaceAll(toUTF8(data, params["charset"], false), "\r\n", "\n")
		if p.unflow && strings.EqualFold(params["format"], "flowed") {
			text = unflow(text, strings.EqualFold(params["delsp"], "yes"))
		}
		return content{text: text}
	}

	if name == "" {
		name = "part-" + id + extensions[mediaType]
	}
	p.msg.Parts = append(p.msg.Parts, Part{
		ID: id, Name: name, Type: mediaType, Data: data,
		contentID: strings.Trim(strings.TrimSpace(header.Get("Content-Id")), "<>"),
		method:    params["method"], charset: params["charset"],
	})
	return content{}
}

// extensions name parts without a file name.
var extensions = map[string]string{
	"message/rfc822": ".eml", "text/calendar": ".ics", "text/vcard": ".vcf", "application/pdf": ".pdf",
	"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp",
}

// choose picks from versions of the same content, which are ordered from
// simple to rich.
func choose(children []content) (out content) {
	for _, c := range children {
		if out.text == "" {
			out.text = c.text
		}
		if len(c.html) > 0 {
			out.html = c.html
		}
	}
	return out
}

// join puts parts that follow each other together.
func join(children []content) (out content) {
	hasHTML := false
	for _, c := range children {
		hasHTML = hasHTML || len(c.html) > 0
	}
	var texts []string
	for _, c := range children {
		if c.text == "" && len(c.html) == 0 {
			continue
		}
		text := c.text
		if text == "" {
			text = htmlToText(strings.Join(c.html, "<br>"))
		}
		texts = append(texts, text)
		if len(c.html) > 0 {
			out.html = append(out.html, c.html...)
		} else if hasHTML {
			out.html = append(out.html, `<div style="white-space: pre-wrap">`+html.EscapeString(c.text)+`</div>`)
		}
	}
	out.text = strings.Join(texts, "\n")
	return out
}

func (p *parser) sanitize(pieces []string) {
	if len(pieces) == 0 {
		return
	}
	// The sanitizer's parsers are well tested, but not made by us, and this
	// is the place where strangers choose the input.
	defer func() {
		if r := recover(); r != nil {
			slog.Warn("cannot sanitize a message", "panic", r)
			p.msg.HTML, p.msg.RemoteImages, p.msg.Incomplete = "", nil, true
		}
	}()
	s := sanitizer{msg: p.msg}
	original := strings.Join(pieces, "<br>")
	original = original[:min(len(original), maxPreviewHTML)]
	var out strings.Builder
	var f folder
	if len(pieces) == 1 { // otherwise, more may follow
		pieces = []string{f.mark(pieces[0], p.msg.Subject)}
	}
	for _, piece := range pieces {
		out.WriteString(s.sanitize(piece))
	}
	folded, plain := f.fold(out.String())
	p.msg.HTML = folded
	if p.msg.Text == "" {
		p.msg.Text = htmlToText(plain)
		if fresh := unquoteHTML(original, p.msg.Subject); fresh != original {
			p.msg.unquoted = htmlToText(fresh)
		}
	}
}

// --- structure ---------------------------------------------------------------

// split separates the header from the body. Lines that do not belong into a
// header are dropped, since go-message refuses the whole header otherwise.
func (p *parser) split(raw []byte) (message.Header, []byte) {
	head, body := raw, []byte(nil)
	for pos := 0; pos < len(raw); {
		end := len(raw)
		if i := bytes.IndexByte(raw[pos:], '\n'); i >= 0 {
			end = pos + i + 1
		}
		if len(bytes.TrimRight(raw[pos:end], "\r\n")) == 0 {
			head, body = raw[:pos], raw[end:]
			break
		}
		pos = end
	}
	h, err := readHeader(head)
	if err != nil {
		p.msg.Incomplete = true
		if h, err = readHeader(repairHeader(head)); err != nil {
			h = textproto.Header{}
		}
	}
	return message.Header{Header: h}, body
}

func readHeader(head []byte) (textproto.Header, error) {
	return textproto.ReadHeader(newReader(head, "\r\n\r\n"))
}

var headerLine = regexp.MustCompile(`^[!-9;-~]+[ \t]*:`)

func repairHeader(head []byte) []byte {
	var out []byte
	keep := false
	for line := range bytes.Lines(head) {
		if line[0] != ' ' && line[0] != '\t' { // otherwise it continues the previous line
			keep = headerLine.Match(line)
		}
		if keep {
			out = append(out, line...)
		}
	}
	return out
}

// splitParts cuts a multipart body at its boundary lines. complete is false
// if there are none or the closing one is missing.
func splitParts(body []byte, boundary string) (parts [][]byte, complete bool) {
	start := -1
	next := []byte("--" + boundary)
	last := []byte("--" + boundary + "--")
	pos := 0
	for line := range bytes.Lines(body) {
		if bytes.HasPrefix(line, next) {
			trimmed := bytes.TrimRight(line, " \t\r\n")
			isLast := bytes.Equal(trimmed, last)
			if isLast || bytes.Equal(trimmed, next) {
				if start >= 0 {
					// The line break before a boundary belongs to it.
					part := bytes.TrimSuffix(body[start:pos], []byte("\n"))
					parts = append(parts, bytes.TrimSuffix(part, []byte("\r")))
				}
				if isLast {
					return parts, true
				}
				start = pos + len(line)
				if len(parts) > maxParts {
					return parts, false
				}
			}
		}
		pos += len(line)
	}
	if start >= 0 {
		parts = append(parts, body[start:])
	}
	return parts, false
}

func contentType(h *message.Header) (string, map[string]string) {
	if h.Get("Content-Type") == "" {
		return "text/plain", nil
	}
	mediaType, params, err := h.ContentType()
	if err != nil { // keep what comes before the damaged parameters
		mediaType, _, _ = strings.Cut(h.Get("Content-Type"), ";")
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if !validType.MatchString(mediaType) {
		mediaType = "application/octet-stream"
		if err != nil && params == nil {
			mediaType = "text/plain" // RFC 2045 section 5.2
		}
	}
	return mediaType, params
}

var validType = regexp.MustCompile(`^[a-z0-9.+_-]+/[a-z0-9.+_-]+$`)

// decode undoes the transfer encoding and keeps what is readable. The charset
// stays as it is, because attachments must not change.
func decode(h message.Header, mediaType string, body []byte) []byte {
	plain := message.Header{}
	plain.SetContentType(mediaType, nil)
	plain.Set("Content-Transfer-Encoding", h.Get("Content-Transfer-Encoding"))
	entity, _ := message.New(plain, bytes.NewReader(body)) // usable even with an error
	data, _ := io.ReadAll(entity.Body)
	return data
}

// --- text --------------------------------------------------------------------

func headerText(h *message.Header, key string) string {
	text, err := h.Text(key)
	if err != nil {
		text = h.Get(key)
	}
	return FixText(text)
}

func addresses(h *mail.Header, key string) []Address {
	list, err := h.AddressList(key)
	if err != nil {
		if text := headerText(&h.Header, key); text != "" {
			return []Address{{Name: text}}
		}
	}
	out := []Address{}
	for _, a := range list {
		out = append(out, Address{Name: FixText(a.Name), Addr: clean(a.Address)})
	}
	return out
}

// deliveredTo reads a header that can be there several times.
func deliveredTo(h *message.Header, key string) (out []string) {
	for fields := h.FieldsByKey(key); fields.Next(); {
		if addr := strings.Trim(strings.TrimSpace(clean(fields.Value())), "<>"); strings.Contains(addr, "@") {
			out = append(out, addr)
		}
	}
	return out
}

var messageID = regexp.MustCompile(`<([!-;=?-~]{1,250})>`)

func messageIDs(h *message.Header, key string) (ids []string) {
	for _, m := range messageID.FindAllStringSubmatch(h.Get(key), -1) {
		ids = append(ids, m[1])
	}
	return ids
}

// fileName returns the last element of the suggested file name.
func fileName(h *message.Header) string {
	name, _ := (&mail.AttachmentHeader{Header: *h}).Filename()
	return cleanName(FixText(name))
}

func cleanName(name string) string {
	if name = path.Base(strings.ReplaceAll(name, `\`, "/")); name == "." || name == "/" || name == ".." {
		return ""
	}
	if runes := []rune(name); len(runes) > 150 { // keep the extension
		name = string(runes[:100]) + "…" + string(runes[len(runes)-40:])
	}
	return name
}

// clean removes control characters, and those that reverse the direction of
// text: "gpj.exe" could be made to look like "exe.jpg".
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s))
}

// FixText repairs header text whose sender did not declare a charset.
func FixText(s string) string { return clean(toUTF8([]byte(s), "", false)) }

var metaCharset = regexp.MustCompile(`(?i)<meta[^>]{0,200}charset\s*=\s*["']?([a-z0-9_-]+)`)

// toUTF8 converts text. A missing or wrong charset is common, so whatever is
// not valid afterwards is read as Windows-1252, like browsers do.
func toUTF8(data []byte, name string, isHTML bool) string {
	if m := metaCharset.FindSubmatch(data[:min(len(data), 2048)]); name == "" && isHTML && m != nil && !utf8.Valid(data) {
		name = string(m[1])
	}
	switch strings.ToLower(name) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
	case "iso-8859-1", "latin1": // usually means Windows-1252
		data = convert(data, "windows-1252")
	default:
		data = convert(data, name)
	}
	if !utf8.Valid(data) {
		data = convert(data, "windows-1252")
	}
	return strings.ReplaceAll(strings.ToValidUTF8(string(data), "\uFFFD"), "\x00", "")
}

func convert(data []byte, name string) []byte {
	r, err := charset.Reader(name, bytes.NewReader(data))
	if err != nil {
		return data
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return data
	}
	return out
}

// TypeOf determines the type of a part for the browser: one of the image
// types that are safe to show, or a type that is only good for saving.
func TypeOf(data []byte) (mediaType string, image bool) {
	switch t := detect(data); t {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return t, true
	default:
		return "application/octet-stream", false
	}
}

// Disposition is the Content-Disposition header for a part.
func Disposition(inline bool, name string) string {
	kind := "attachment"
	if inline {
		kind = "inline"
	}
	if v := mime.FormatMediaType(kind, map[string]string{"filename": name}); v != "" {
		return v
	}
	return kind
}
