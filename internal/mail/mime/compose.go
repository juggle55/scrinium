package mime

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	gomail "github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"

	"github.com/juggle55/scrinium/internal/mail/rich"
	"github.com/juggle55/scrinium/internal/phrase"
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
	// Calendar is an iCalendar object that says the same as the text, for
	// programs. Method is the one inside of it.
	Calendar, Method string
}

// Attachment is a file to be sent.
type Attachment struct {
	Name string
	Type string
	Data []byte
}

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

	var out bytes.Buffer
	text := strings.NewReplacer("\r\n", "\r\n", "\r", "\r\n", "\n", "\r\n").Replace(o.Text)
	if !strings.HasSuffix(text, "\r\n") {
		text += "\r\n"
	}
	// The same in other forms, the best one last.
	versions := []version{{"text/plain", text, map[string]string{"charset": "utf-8"}}}
	if o.Calendar != "" {
		versions = append(versions, version{"text/calendar", o.Calendar, map[string]string{"charset": "utf-8", "method": o.Method}})
	} else if o.Rich != nil && !o.Rich.IsPlain() {
		versions = append(versions, version{"text/html", "<!DOCTYPE html>\n<html><body>\n" + o.Rich.HTML() + "\n</body></html>\n", map[string]string{"charset": "utf-8"}})
	}
	if len(versions) > 1 && len(o.Attachments) == 0 {
		w, err := gomail.CreateInlineWriter(&out, h) // multipart/alternative
		if err != nil {
			return nil, err
		}
		if err := writeVersions(w, versions); err != nil {
			return nil, err
		}
		return out.Bytes(), nil
	}
	if len(o.Attachments) == 0 {
		h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
		w, err := gomail.CreateSingleInlineWriter(&out, h)
		if err != nil {
			return nil, err
		}
		if err := write(w, []byte(text)); err != nil {
			return nil, err
		}
		return out.Bytes(), nil
	}

	w, err := gomail.CreateWriter(&out, h)
	if err != nil {
		return nil, err
	}
	if len(versions) > 1 {
		inline, err := w.CreateInline()
		if err != nil {
			return nil, err
		}
		if err := writeVersions(inline, versions); err != nil {
			return nil, err
		}
	} else {
		var th gomail.InlineHeader
		th.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
		part, err := w.CreateSingleInline(th)
		if err != nil {
			return nil, err
		}
		if err := write(part, []byte(text)); err != nil {
			return nil, err
		}
	}
	for _, a := range o.Attachments {
		var ah gomail.AttachmentHeader
		ah.SetContentType(AttachmentType(a.Type), nil)
		name := FileName(a.Name)
		if len(Disposition(false, name)) > 900 { // lines end at 998 characters
			runes := []rune(name)
			name = string(runes[:50]) + "…" + string(runes[len(runes)-20:])
		}
		ah.Set("Content-Disposition", Disposition(false, name))
		part, err := w.CreateAttachment(ah)
		if err != nil {
			return nil, err
		}
		if err := write(part, a.Data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

type version struct {
	mediaType, text string
	params          map[string]string
}

func writeVersions(w *gomail.InlineWriter, list []version) error {
	for _, v := range list {
		var h gomail.InlineHeader
		h.SetContentType(v.mediaType, v.params)
		part, err := w.CreatePart(h)
		if err != nil {
			return err
		}
		if err := write(part, []byte(v.text)); err != nil {
			return err
		}
	}
	return w.Close()
}

func write(w io.WriteCloser, data []byte) error {
	if _, err := w.Write(data); err != nil {
		return err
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
			return nil, &AddressError{phrase.NotAnAddress.Say(shorten(item))}
		}
		if strings.ContainsFunc(a.Address, func(r rune) bool { return r > 127 }) {
			return nil, &AddressError{phrase.SpecialCharacters.Say(shorten(a.Address))}
		}
		if !validAddr.MatchString(a.Address) {
			return nil, &AddressError{phrase.NotAnAddress.Say(shorten(item))}
		}
		if !slices.ContainsFunc(list, func(b Address) bool { return strings.EqualFold(a.Address, b.Addr) }) {
			list = append(list, Address{Name: clean(a.Name), Addr: a.Address})
		}
	}
	return list, nil
}

func shorten(s string) string {
	if r := []rune(s); len(r) > 100 {
		return string(r[:100]) + "…"
	}
	return s
}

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

var (
	replyPrefix   = regexp.MustCompile(`(?i)^\s*((re|aw|antw|sv)(\[\d+\])?\s*:\s*)+`)
	forwardPrefix = regexp.MustCompile(`(?i)^\s*((fwd?|wg)\s*:\s*)+`)
)

// ReplySubject adds "Re:" once, replacing what other languages use.
func ReplySubject(subject string) string {
	return "Re: " + strings.TrimSpace(replyPrefix.ReplaceAllString(subject, ""))
}

// ForwardSubject adds "Fwd:" once.
func ForwardSubject(subject string) string {
	return "Fwd: " + strings.TrimSpace(forwardPrefix.ReplaceAllString(subject, ""))
}

// maxReferences limits the header in endless conversations. The first one
// identifies the conversation, the last ones the place in it.
const maxReferences = 20

// Wording is a language for what stands above a quoted message.
type Wording struct {
	// Layouts of package time.
	date, wroteDate string
	wroteOn         string // who, date
	wrote           string // who
	someone         string
	forwarded       string

	from, sent, subject, to string
}

var (
	English = Wording{date: "Mon, 2 Jan 2006 15:04 -0700", wroteDate: "Mon, 2 Jan 2006 at 15:04 -0700", wroteOn: "On %[2]s, %[1]s wrote:", wrote: "%s wrote:", someone: "someone",
		forwarded: "Forwarded message", from: "From", sent: "Date", subject: "Subject", to: "To"}
	German = Wording{date: "02.01.2006 15:04 -0700", wroteDate: "02.01.2006 um 15:04 -0700", wroteOn: "Am %[2]s schrieb %[1]s:", wrote: "%s schrieb:", someone: "jemand",
		forwarded: "Weitergeleitete Nachricht", from: "Von", sent: "Datum", subject: "Betreff", to: "An"}
)

// Reply prepares an answer to m. own are the user's addresses, which get no
// copy of a reply to all.
func Reply(m *Message, all bool, own []string, w Wording) Outgoing {
	o := Outgoing{Subject: ReplySubject(m.Subject), InReplyTo: m.MessageID, References: m.References}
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

	who := w.someone
	if len(m.From) > 0 {
		who = display(m.From[:1])
	}
	intro := fmt.Sprintf(w.wrote, who)
	if !m.Date.IsZero() {
		intro = fmt.Sprintf(w.wroteOn, who, m.Date.Format(w.wroteDate))
	}
	o.Text = "\n\n" + intro + "\n" + quote(withoutSignature(m.Text))
	if quoted := formatted(m); quoted != nil {
		d := append(rich.FromText("\n\n"+intro), quoted.WithoutSignature().Quoted()...)
		o.Rich = &d
	}
	return o
}

// formatted returns a message for quoting, or nil if it is plain text or too
// long for the editor. Images are not part of it.
func formatted(m *Message) rich.Doc {
	if m.HTML == "" {
		return nil
	}
	d := rich.FromHTML(m.HTML)
	if len(d) == 0 || len(d) > rich.MaxBlocks || d.IsPlain() {
		return nil
	}
	return d
}

func quote(text string) string {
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
func Forward(m *Message, w Wording) Outgoing {
	o := Outgoing{Subject: ForwardSubject(m.Subject)}
	var out strings.Builder
	out.WriteString("\n\n---------- " + w.forwarded + " ----------\n")
	line := func(name, value string) {
		if value != "" {
			out.WriteString(name + ": " + value + "\n")
		}
	}
	line(w.from, display(m.From))
	if !m.Date.IsZero() {
		line(w.sent, m.Date.Format(w.date))
	}
	line(w.subject, m.Subject)
	line(w.to, display(m.To))
	line("Cc", display(m.Cc))
	head := out.String()
	out.WriteString("\n" + strings.TrimRight(m.Text, " \r\n") + "\n")
	o.Text = out.String()
	if passed := formatted(m); passed != nil {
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
