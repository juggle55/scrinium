package mime

import (
	"bytes"
	"errors"
	"slices"
	"strings"

	gomail "github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"

	"github.com/juggle55/scrinium/internal/mail/rich"
)

// ErrNotWhole means that a part of a draft would be lost by going on with it.
var ErrNotWhole = errors.New("the draft cannot be read completely")

// Recipients are the fields of a draft as they were typed.
type Recipients struct{ To, Cc, Bcc string }

// BuildDraft writes a message that is not finished. The blind copies are part of
// it. Fields that are no valid addresses yet are written as they are.
func (o Outgoing) BuildDraft(r Recipients) ([]byte, error) {
	var head bytes.Buffer
	field := func(key, typed string) []Address {
		list, err := ParseAddresses(typed)
		if err != nil {
			var h gomail.Header
			h.SetText(key, clean(strings.Join(strings.Fields(typed), " ")))
			var out bytes.Buffer
			textproto.WriteHeader(&out, h.Header.Header) //nolint:errcheck // cannot fail
			head.Write(bytes.TrimSuffix(out.Bytes(), []byte("\r\n")))
			return nil
		}
		return list
	}
	o.To, o.Cc = field("To", r.To), field("Cc", r.Cc)
	head.Write(BccHeader(field("Bcc", r.Bcc)))
	o.Text += "\n" // ReadDraft takes it away again
	raw, err := o.Build()
	return append(head.Bytes(), raw...), err
}

// Unfinished is a draft that was read.
type Unfinished struct {
	Outgoing
	Typed Recipients
	// InText are the images in Rich by where they were in the message, see rich.Image.Part. They
	// have no uploads yet.
	InText map[string]InlineImage
}

// ReadDraft reads a draft of any program, for going on with it. Images from inside the text
// that Scrinium cannot send there become attachments.
func ReadDraft(raw []byte) (Unfinished, error) {
	p := parser{msg: &Message{}, unflow: true}
	header, _ := p.split(raw)
	switch mediaType, _ := contentType(&header); mediaType {
	case "multipart/encrypted", "application/pkcs7-mime", "application/x-pkcs7-mime":
		return Unfinished{}, ErrNotWhole
	}
	m := p.parse(raw)
	if m.Incomplete {
		return Unfinished{}, ErrNotWhole
	}
	h := gomail.Header{Header: header}
	d := Unfinished{Typed: Recipients{To: typed(m.To), Cc: typed(m.Cc), Bcc: typed(addresses(&h, "Bcc"))}}
	d.MessageID, d.Date, d.Subject, d.References = m.MessageID, m.Date, m.Subject, m.References
	d.Text = strings.TrimSuffix(m.Text, "\n")
	d.InText = map[string]InlineImage{}
	if r := formatted(m, func(address, alt string) (*rich.Image, string) {
		id, _ := strings.CutPrefix(address, "part:")
		i := slices.IndexFunc(m.Parts, func(p Part) bool { return p.ID == id })
		if id == address || i < 0 {
			return nil, ""
		}
		if _, ok := d.InText[id]; !ok {
			image, err := NewInlineImage(m.Parts[i].Data)
			if err != nil {
				return nil, ""
			}
			d.InText[id] = image
		}
		return &rich.Image{Part: id, Alt: alt}, ""
	}); r != nil {
		d.Rich = &r
	} else {
		clear(d.InText)
	}
	if len(m.From) > 0 {
		d.From = m.From[0]
	}
	if len(m.InReplyTo) > 0 {
		d.InReplyTo = m.InReplyTo[0]
	}
	for _, part := range m.Parts {
		if _, ok := d.InText[part.ID]; ok {
			continue
		}
		d.Attachments = append(d.Attachments, Attachment{Name: part.Name, Type: AttachmentType(part.Type), Data: part.Data})
	}
	return d, nil
}

// typed is a list as in a field for recipients. What is no address yet is kept.
func typed(list []Address) string {
	var out []string
	for _, a := range list {
		if a.Addr != "" {
			out = append(out, FormatAddresses([]Address{a}))
		} else if a.Name != "" {
			out = append(out, a.Name)
		}
	}
	return strings.Join(out, ", ")
}

// unflow joins the lines of a paragraph that a program has broken for others
// (RFC 3676). Lines at different depths of quotation do not belong together.
func unflow(text string, deleteSpace bool) string {
	var out []string
	open, depth := false, 0
	for line := range strings.SplitSeq(text, "\n") {
		content := strings.TrimLeft(line, ">")
		quoted := len(line) - len(content)
		content = strings.TrimPrefix(content, " ") // stuffed
		if open && quoted == depth && line != separator {
			out[len(out)-1] += content
		} else {
			if quoted > 0 {
				content = strings.Repeat(">", quoted) + " " + content
			}
			out = append(out, content)
		}
		open, depth = strings.HasSuffix(line, " ") && content != separator, quoted
		if open && deleteSpace {
			out[len(out)-1] = strings.TrimSuffix(out[len(out)-1], " ")
		}
	}
	return strings.Join(out, "\n")
}
