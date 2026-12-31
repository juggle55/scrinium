package mime

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/gif" // for NewInlineImage
	_ "image/jpeg"
	_ "image/png"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-message"
	gomail "github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"

	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/rich"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
)

// Outgoing is a message to be sent. Blind copies are not part of it.
type Outgoing struct {
	MessageID string // without angle brackets
	Date      time.Time
	From      Address
	To, Cc    []Address
	Subject   string
	Text      string
	// Rich is the formatted text, or nil. Then Text is its plain version.
	Rich        *rich.Doc
	InReplyTo   string
	References  []string
	Attachments []Attachment
	// Images are those in Rich, by their uploads. Others are not sent.
	Images []InlineImage
	// Calendar is an iCalendar object that says the same as the text, for
	// programs. Method is the one inside of it.
	Calendar, Method string
	// Secret means that it quotes something that was encrypted.
	Secret bool
}

// Attachment is a file to be sent.
type Attachment struct {
	Name string
	Type string
	Data []byte
}

// InlineImage is an image in the text.
type InlineImage struct {
	Upload int64
	Type   string // PNG, JPEG or GIF
	Width  int    // in pixels
	Data   []byte
}

// NewInlineImage checks a file that should be shown in a text. The data decide what it is: other
// programs show it without asking. SVG is not among them, because it can contain scripts, and
// neither is WebP, which old programs do not know.
func NewInlineImage(data []byte) (InlineImage, error) {
	mediaType, _ := TypeOf(data)
	if imageExtensions[mediaType] == "" {
		return InlineImage{}, ErrNoImage
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > maxImageSide || config.Height > maxImageSide || config.Width*config.Height > maxImageMemory/pixelSize(config.ColorModel) {
		return InlineImage{}, ErrNoImage
	}
	// A small file can be a large image. One at a time, so that many of them do not need the
	// memory of a small server.
	decoding.Lock()
	defer decoding.Unlock()
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil { // cut off, for example
		return InlineImage{}, ErrNoImage
	}
	return InlineImage{Type: mediaType, Width: config.Width, Data: data}, nil
}

const (
	maxImageSide   = 20_000
	maxImageMemory = 200_000_000 // bytes, for 50 million ordinary pixels: more than cameras make
)

var decoding sync.Mutex

// pixelSize is how many bytes a pixel takes at most when an image is decoded.
func pixelSize(m color.Model) int {
	switch m {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		return 8
	}
	return 4
}

// ErrNoImage means that a file cannot be shown in a text.
var ErrNoImage = errors.New("not an image that a message can show")

// NewMessageID returns an id for a message sent from an address.
func NewMessageID(from string) (string, error) {
	_, domain, ok := strings.Cut(from, "@")
	if !ok {
		return "", errors.New("the sender has no domain")
	}
	var h gomail.Header
	if err := h.GenerateMessageIDWithHostname(domain); err != nil {
		return "", err
	}
	return h.MessageID()
}

// Build writes the message. The result is plain ASCII, whatever it contains.
func (o Outgoing) Build() ([]byte, error) {
	var h gomail.Header
	h.Set("Mime-Version", "1.0")
	if len(o.References) > 0 {
		h.SetMsgIDList("References", o.References)
	}
	if o.InReplyTo != "" {
		h.SetMsgIDList("In-Reply-To", []string{o.InReplyTo})
	}
	h.SetMessageID(o.MessageID)
	h.SetSubject(clean(strings.Join(strings.Fields(o.Subject), " ")))
	if len(o.Cc) > 0 {
		h.SetAddressList("Cc", toMail(o.Cc))
	}
	if len(o.To) > 0 {
		h.SetAddressList("To", toMail(o.To))
	}
	h.SetAddressList("From", toMail([]Address{o.From}))
	h.SetDate(o.Date)

	text := strings.NewReplacer("\r\n", "\r\n", "\r", "\r\n", "\n", "\r\n").Replace(o.Text)
	if !strings.HasSuffix(text, "\r\n") {
		text += "\r\n"
	}
	body := textPart("text/plain", text, nil)
	if o.Calendar != "" {
		// The same in other forms, the best one last.
		body = part{mediaType: "multipart/alternative", parts: []part{body, textPart("text/calendar", o.Calendar, map[string]string{"method": o.Method})}}
	} else if o.Rich != nil && !o.Rich.IsPlain() {
		body = part{mediaType: "multipart/alternative", parts: []part{body, o.formattedPart()}}
	}
	if len(o.Attachments) > 0 {
		body = part{mediaType: "multipart/mixed", parts: []part{body}}
		for _, a := range o.Attachments {
			name := FileName(a.Name)
			if len(Disposition(false, name)) > 900 { // lines end at 998 characters
				runes := []rune(name)
				name = string(runes[:50]) + "…" + string(runes[len(runes)-20:])
			}
			body.parts = append(body.parts, part{mediaType: AttachmentType(a.Type), disposition: Disposition(false, name), data: a.Data})
		}
	}
	var out bytes.Buffer
	if len(body.parts) == 0 {
		body.disposition = "" // it is the whole message
	}
	body.describe(&h.Header)
	w, err := message.CreateWriter(&out, h.Header)
	if err != nil {
		return nil, err
	}
	if err := body.write(w); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// formattedPart is the formatted text, together with the images in it if there are any.
func (o Outgoing) formattedPart() part {
	var images []part
	known := map[int64]string{}
	formatted := o.Rich.HTML(func(i *rich.Image) (address string, width int) {
		at := slices.IndexFunc(o.Images, func(x InlineImage) bool { return x.Upload == i.Upload })
		if at < 0 {
			return "", 0
		}
		image := o.Images[at]
		if known[i.Upload] == "" {
			// Neither the name nor the id says anything about where the image comes from.
			name := "image-" + strconv.Itoa(len(images)+1)
			known[i.Upload] = name + "." + o.MessageID
			images = append(images, part{
				mediaType: image.Type, disposition: Disposition(true, name+imageExtensions[image.Type]), id: known[i.Upload], data: image.Data,
			})
		}
		return "cid:" + known[i.Upload], image.Width
	})
	text := textPart("text/html", "<!DOCTYPE html>\n<html><body>\n"+formatted+"\n</body></html>\n", nil)
	if len(images) == 0 {
		return text
	}
	return part{mediaType: "multipart/related", params: map[string]string{"type": "text/html"}, parts: append([]part{text}, images...)}
}

// imageExtensions are for the images that a message can have in its text.
var imageExtensions = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif"}

// ImageExtension is what the name of an image in a text ends with.
func ImageExtension(mediaType string) string { return imageExtensions[mediaType] }

// part is a node of the message: either parts or data.
type part struct {
	mediaType   string
	params      map[string]string
	disposition string
	id          string // without angle brackets
	encoding    string
	data        []byte
	parts       []part
}

func textPart(mediaType, text string, params map[string]string) part {
	all := map[string]string{"charset": "utf-8"}
	for key, value := range params {
		all[key] = value
	}
	return part{mediaType: mediaType, params: all, disposition: "inline", encoding: "quoted-printable", data: []byte(text)}
}

// describe writes the header fields of a part.
func (p part) describe(h *message.Header) {
	h.SetContentType(p.mediaType, p.params)
	if p.id != "" {
		h.Set("Content-Id", "<"+p.id+">")
	}
	if p.disposition != "" {
		h.Set("Content-Disposition", p.disposition)
	}
	if len(p.parts) == 0 {
		encoding := p.encoding
		if encoding == "" {
			encoding = "base64"
		}
		h.Set("Content-Transfer-Encoding", encoding)
	}
}

func (p part) write(w *message.Writer) error {
	if len(p.parts) == 0 {
		if _, err := w.Write(p.data); err != nil {
			return err
		}
		return w.Close()
	}
	for _, inner := range p.parts {
		var h message.Header
		inner.describe(&h)
		next, err := w.CreatePart(h)
		if err != nil {
			return err
		}
		if err := inner.write(next); err != nil {
			return err
		}
	}
	return w.Close()
}

// AttachmentType returns a type that a file may be sent as. Messages and
// multiparts must not be encoded like files, so they lose their type.
func AttachmentType(claimed string) string {
	t, _, _ := strings.Cut(strings.ToLower(claimed), ";")
	t = strings.TrimSpace(t)
	if !validType.MatchString(t) || strings.HasPrefix(t, "multipart/") || strings.HasPrefix(t, "message/") {
		return "application/octet-stream"
	}
	return t
}

// FileName makes a file name chosen by someone harmless.
func FileName(name string) string {
	if name = cleanName(clean(strings.ToValidUTF8(name, ""))); name == "" {
		return "attachment"
	}
	return name
}

// BccHeader is a header line for the sender's own copy, or nil.
func BccHeader(bcc []Address) []byte {
	if len(bcc) == 0 {
		return nil
	}
	var h gomail.Header
	h.SetAddressList("Bcc", toMail(bcc))
	var out bytes.Buffer
	textproto.WriteHeader(&out, h.Header.Header) //nolint:errcheck // cannot fail
	return bytes.TrimSuffix(out.Bytes(), []byte("\r\n"))
}

func toMail(list []Address) []*gomail.Address {
	out := make([]*gomail.Address, len(list))
	for i, a := range list {
		out[i] = &gomail.Address{Name: clean(a.Name), Address: a.Addr}
	}
	return out
}

// --- addresses as people type them -------------------------------------------

// AddressError names the input that is not an address.
type AddressError struct{ Reason phrase.Text }

func (e *AddressError) Error() string { return e.Reason.String() }

// validAddr leaves out what is legal but nobody uses, such as quoted names
// with spaces before the @.
var validAddr = regexp.MustCompile("^[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]{1,64}@[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$")

// ParseAddresses reads a list like `Bob <bob@example.org>, carol@example.org`.
func ParseAddresses(input string) ([]Address, error) {
	list := []Address{}
	for _, item := range splitAddresses(input) {
		a, err := mail.ParseAddress(item)
		if err != nil {
			return nil, &AddressError{phrase.NotAnAddress.Say(quote.Shorten(item, maxQuoted))}
		}
		if strings.ContainsFunc(a.Address, func(r rune) bool { return r > 127 }) {
			return nil, &AddressError{phrase.SpecialCharacters.Say(quote.Shorten(a.Address, maxQuoted))}
		}
		if !validAddr.MatchString(a.Address) {
			return nil, &AddressError{phrase.NotAnAddress.Say(quote.Shorten(item, maxQuoted))}
		}
		if !slices.ContainsFunc(list, func(b Address) bool { return strings.EqualFold(a.Address, b.Addr) }) {
			list = append(list, Address{Name: clean(a.Name), Addr: a.Address})
		}
	}
	return list, nil
}

// maxQuoted is how much of an address an error repeats.
const maxQuoted = 100

// splitAddresses cuts at commas, semicolons and line breaks outside quotes.
func splitAddresses(input string) (items []string) {
	start, quoted, escaped := 0, false, false
	add := func(end int) {
		if item := strings.TrimSpace(input[start:end]); item != "" {
			items = append(items, item)
		}
	}
	for i := range len(input) {
		switch c := input[i]; {
		case escaped:
			escaped = false
		case quoted && c == '\\':
			escaped = true
		case c == '"':
			quoted = !quoted
		case !quoted && (c == ',' || c == ';' || c == '\n'):
			add(i)
			start = i + 1
		}
	}
	add(len(input))
	return items
}

var plainName = regexp.MustCompile(`^[\pL\pN\pM!#$%&'*+/=?^_{|}~ -]*$`)

// FormatAddresses is the reverse of ParseAddresses. It leaves out entries
// without an address.
func FormatAddresses(list []Address) string {
	var out []string
	for _, a := range list {
		switch {
		case a.Addr == "":
		case a.Name == "":
			out = append(out, a.Addr)
		case plainName.MatchString(a.Name):
			out = append(out, a.Name+" <"+a.Addr+">")
		default:
			out = append(out, `"`+strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a.Name)+`" <`+a.Addr+">")
		}
	}
	return strings.Join(out, ", ")
}

// --- replying and forwarding -------------------------------------------------

// prefix matches what programs put in front of a subject, once or several times.
func prefix(set *locale.Set, list func(locale.Recognize) []string, counter string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)^\s*(` + set.Alternatives(list) + counter + `\s*:\s*)+`)
}

var (
	replyPrefix = locale.Cached(func(s *locale.Set) *regexp.Regexp {
		return prefix(s, func(r locale.Recognize) []string { return r.ReplyPrefixes }, `(\[\d+\])?`)
	})
	forwardPrefix = locale.Cached(func(s *locale.Set) *regexp.Regexp {
		return prefix(s, func(r locale.Recognize) []string { return r.ForwardPrefixes }, "")
	})
)

// ReplySubject adds "Re:" once, replacing what other languages use.
func ReplySubject(subject string, l *locale.Language) string {
	return l.Text("quote.reply", locale.Args{"subject": strings.TrimSpace(replyPrefix().ReplaceAllString(subject, ""))})
}

// ForwardSubject adds "Fwd:" once.
func ForwardSubject(subject string, l *locale.Language) string {
	return l.Text("quote.forward", locale.Args{"subject": strings.TrimSpace(forwardPrefix().ReplaceAllString(subject, ""))})
}

// maxReferences limits the header in endless conversations. The first one
// identifies the conversation, the last ones the place in it.
const maxReferences = 20

// Reply prepares an answer to m. own are the user's addresses, which get no
// copy of a reply to all. The language is that of the line above the quotation.
func Reply(m *Message, all bool, own []string, l *locale.Language) Outgoing {
	o := Outgoing{Secret: m.Secret, Subject: ReplySubject(m.answerSubject(), l), InReplyTo: m.MessageID, References: m.References}
	if len(o.References) == 0 && len(m.InReplyTo) == 1 {
		o.References = slices.Clone(m.InReplyTo)
	}
	if m.MessageID != "" {
		o.References = append(slices.Clone(o.References), m.MessageID)
	}
	if n := len(o.References); n > maxReferences {
		o.References = append([]string{o.References[0]}, o.References[n-maxReferences+1:]...)
	}

	isOwn := func(a Address) bool {
		return slices.ContainsFunc(own, func(s string) bool { return BelongsTo(a.Addr, s) })
	}
	o.To = withAddr(m.ReplyTo)
	if len(o.To) == 0 {
		o.To = withAddr(m.From)
	}
	if len(m.From) > 0 && isOwn(m.From[0]) && len(withAddr(m.To)) > 0 {
		o.To = withAddr(m.To) // going on after a message of one's own
	}
	if all {
		for _, a := range append(withAddr(m.To), withAddr(m.Cc)...) {
			same := func(b Address) bool { return strings.EqualFold(a.Addr, b.Addr) }
			if !isOwn(a) && !slices.ContainsFunc(o.To, same) && !slices.ContainsFunc(o.Cc, same) {
				o.Cc = append(o.Cc, a)
			}
		}
	}

	who := l.Text("quote.someone", nil)
	if len(m.From) > 0 {
		who = display(m.From[:1])
	}
	intro := l.Text("quote.wrote", locale.Args{"who": who})
	if !m.Date.IsZero() {
		intro = l.Text("quote.wroteOn", locale.Args{"who": who, "date": m.Date.Format(l.Text("quote.wroteDate", nil))})
	}
	o.Text = "\n\n" + intro + "\n" + quoted(withoutSignature(m.Text))
	if quoted := formatted(m, quotedImages(l)); quoted != nil {
		d := append(rich.FromText("\n\n"+intro), quoted.WithoutSignature().Quoted()...)
		o.Rich = &d
	}
	return o
}

// formatted returns a message as formatted text, or nil if it is plain text or too
// long for the editor.
func formatted(m *Message, images rich.Finder) rich.Doc {
	if m.HTML == "" {
		return nil
	}
	d := rich.FromHTML(m.HTML, images)
	if len(d) == 0 || len(d) > rich.MaxBlocks || d.IsPlain() {
		return nil
	}
	return d
}

// quotedImages says where the images of a quoted message were. Those from the internet are not
// worth mentioning: most of them are lines, logos and trackers of newsletters.
func quotedImages(l *locale.Language) rich.Finder {
	return func(address, alt string) (*rich.Image, string) {
		if !strings.HasPrefix(address, "part:") {
			return nil, ""
		}
		if alt = strings.Join(strings.Fields(clean(alt)), " "); alt == "" {
			return nil, l.Text("quote.image", nil)
		}
		return nil, l.Text("quote.imageOf", locale.Args{"what": alt})
	}
}

func quoted(text string) string {
	var out strings.Builder
	for line := range strings.SplitSeq(strings.TrimRight(text, " \r\n"), "\n") {
		line = strings.TrimRight(line, " \r")
		out.WriteByte('>')
		if line != "" && line[0] != '>' {
			out.WriteByte(' ')
		}
		out.WriteString(line + "\n")
	}
	return out.String()
}

// Forward prepares passing m on, with everything that is attached to it.
// Images from inside the text become attachments as well.
func Forward(m *Message, l *locale.Language) Outgoing {
	o := Outgoing{Secret: m.Secret, Subject: ForwardSubject(m.answerSubject(), l)}
	var out strings.Builder
	out.WriteString("\n\n---------- " + l.Text("quote.forwarded", nil) + " ----------\n")
	line := func(key, value string) {
		if value != "" {
			out.WriteString(l.Text("quote."+key, nil) + ": " + value + "\n")
		}
	}
	line("from", display(m.From))
	if !m.Date.IsZero() {
		line("sent", m.Date.Format(l.Text("quote.date", nil)))
	}
	line("subject", m.Subject)
	line("to", display(m.To))
	line("cc", display(m.Cc))
	head := out.String()
	out.WriteString("\n" + strings.TrimRight(m.Text, " \r\n") + "\n")
	o.Text = out.String()
	if passed := formatted(m, quotedImages(l)); passed != nil {
		d := append(rich.FromText(head), passed...)
		o.Rich = &d
	}
	for _, p := range m.Parts {
		o.Attachments = append(o.Attachments, Attachment{Name: p.Name, Type: AttachmentType(p.Type), Data: p.Data})
	}
	return o
}

func display(list []Address) string {
	var out []string
	for _, a := range list {
		switch {
		case a.Addr == "":
			out = append(out, a.Name)
		case a.Name == "":
			out = append(out, a.Addr)
		default:
			out = append(out, a.Name+" <"+a.Addr+">")
		}
	}
	return strings.Join(out, ", ")
}

func withAddr(list []Address) (out []Address) {
	for _, a := range list {
		if a.Addr != "" {
			out = append(out, a)
		}
	}
	return out
}
