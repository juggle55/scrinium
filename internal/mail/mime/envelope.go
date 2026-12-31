package mime

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/emersion/go-message"
)

// This file knows how encrypted and signed messages are put together (RFC 3156). What is in them is up to
// internal/mail/pgp.

// EnvelopeKind is what is around a message.
type EnvelopeKind string

const (
	NoEnvelope EnvelopeKind = ""
	Encrypted  EnvelopeKind = "encrypted"
	// EncryptedText is an encrypted text in an ordinary message, as some programs still make them.
	EncryptedText EnvelopeKind = "encryptedText"
	Signed        EnvelopeKind = "signed"
	SMIME         EnvelopeKind = "smime" // which Scrinium cannot read
)

// Envelope is what a message was put into. It counts only if it is around all of the message: something
// decrypted is never shown next to what others have added, who could use that to get hold of it.
type Envelope struct {
	Kind EnvelopeKind
	// Data is what is encrypted, or what was signed.
	Data []byte
	// Signature is that of a message that is only signed.
	Signature []byte
}

const (
	beginMessage = "-----BEGIN PGP MESSAGE-----"
	endMessage   = "-----END PGP MESSAGE-----"
)

func (p *parser) findEnvelope(header message.Header, body []byte) {
	mediaType, params := contentType(&header)
	switch mediaType {
	case "application/pkcs7-mime", "application/x-pkcs7-mime":
		p.msg.Envelope.Kind = SMIME
		return
	case "multipart/encrypted", "multipart/signed", "multipart/mixed":
	default:
		if text := strings.TrimSpace(p.msg.Text); p.msg.HTML == "" && strings.HasPrefix(text, beginMessage) && strings.HasSuffix(text, endMessage) && strings.Count(text, beginMessage) == 1 {
			p.msg.Envelope = Envelope{Kind: EncryptedText, Data: []byte(text)}
		}
		return
	}
	sections, _ := splitParts(body, params["boundary"])
	if params["boundary"] == "" || len(sections) < 2 || len(sections) > 3 {
		return
	}
	// Reading a part again must not say something about the message.
	quiet := parser{msg: &Message{}}
	var types []string
	var data [][]byte
	for _, s := range sections {
		h, b := quiet.split(s)
		t, _ := contentType(&h)
		types, data = append(types, t), append(data, decode(h, t, b))
	}
	switch {
	case mediaType == "multipart/signed":
		if len(sections) != 2 {
			return
		}
		switch types[1] {
		case "application/pgp-signature":
			p.msg.Envelope = Envelope{Kind: Signed, Data: withCRLF(sections[0]), Signature: data[1]}
			p.msg.Parts = slices.DeleteFunc(p.msg.Parts, func(x Part) bool { return x.ID == "2" })
		case "application/pkcs7-signature", "application/x-pkcs7-signature":
			p.msg.Parts = slices.DeleteFunc(p.msg.Parts, func(x Part) bool { return x.ID == "2" })
		}
	case mediaType == "multipart/encrypted" && len(sections) == 2 && types[0] == "application/pgp-encrypted",
		// Exchange changes the first line and adds an empty text.
		mediaType == "multipart/mixed" && len(sections) == 3 && types[0] == "text/plain" && len(bytes.TrimSpace(data[0])) == 0 && types[1] == "application/pgp-encrypted":
		p.msg.Envelope = Envelope{Kind: Encrypted, Data: data[len(data)-1]}
		p.msg.Parts = nil // nobody can use them without a program for it, and the original still has them
	}
}

// withCRLF returns lines as they were signed.
func withCRLF(data []byte) []byte {
	if !bytes.Contains(data, []byte("\n")) || bytes.Count(data, []byte("\n")) == bytes.Count(data, []byte("\r\n")) {
		return data
	}
	return bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
}

// Unwrap returns the message with what was encrypted in it. Who has sent it and when is still what the envelope
// says, but not the subject: many programs only have three dots there.
func (m *Message) Unwrap(plain []byte) *Message {
	if m.Envelope.Kind == EncryptedText {
		plain = append([]byte("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n"), plain...)
	}
	inner := Parse(plain)
	out := *m
	out.Secret = true
	out.Text, out.HTML, out.RemoteImages, out.Parts = inner.Text, inner.HTML, inner.RemoteImages, inner.Parts
	out.Incomplete, out.unquoted, out.Envelope = inner.Incomplete, inner.unquoted, inner.Envelope
	if inner.Subject != "" && inner.Subject != m.Subject {
		out.Subject, out.openSubject = inner.Subject, m.Subject
	}
	return &out
}

// answerSubject is for an answer. The subject of a message is never encrypted here, so one that was must not be in it.
func (m *Message) answerSubject() string {
	if m.openSubject != "" {
		return m.openSubject
	}
	return m.Subject
}

// UnwrapSource does the same with the source of a message, for going on with a draft.
func UnwrapSource(raw, plain []byte) []byte {
	outer, _, _ := cutHeader(raw)
	return slices.Concat(outer, plain)
}

// cutHeader divides a message that Scrinium has written, or whose header is not damaged: into the lines that say
// what the message is, those about its content, and the content.
func cutHeader(raw []byte) (message, content, body []byte) {
	mine := false
	for rest := raw; len(rest) > 0; {
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line = rest[:i+1]
		}
		rest = rest[len(line):]
		if len(bytes.TrimRight(line, "\r\n")) == 0 {
			return message, content, rest
		}
		if line[0] != ' ' && line[0] != '\t' {
			mine = len(line) >= 8 && strings.EqualFold(string(line[:8]), "Content-")
		}
		if mine {
			content = append(content, line...)
		} else {
			message = append(message, line...)
		}
	}
	return message, content, nil
}

// Seal encrypts and signs. Either of them can be missing.
type Seal struct {
	// Encrypt also signs, if that is wanted.
	Encrypt func(plain []byte) (armored []byte, err error)
	// Sign is only used without Encrypt. hash is its name, such as pgp-sha256.
	Sign func(signed []byte) (armored []byte, hash string, err error)
}

// Seal puts a message from Build or BuildDraft into an envelope. Its header stays readable.
func (s Seal) Seal(raw []byte) ([]byte, error) {
	header, content, body := cutHeader(raw)
	entity := slices.Concat(content, []byte("\r\n"), body)
	random := make([]byte, 16)
	rand.Read(random) //nolint:errcheck // never fails, see crypto/rand
	boundary := "scrinium-" + hex.EncodeToString(random)
	var parts [][]byte
	var kind string
	if s.Encrypt != nil {
		armored, err := s.Encrypt(entity)
		if err != nil {
			return nil, err
		}
		kind = "multipart/encrypted; protocol=\"application/pgp-encrypted\""
		parts = [][]byte{
			[]byte("Content-Type: application/pgp-encrypted\r\nContent-Description: PGP/MIME version identification\r\n\r\nVersion: 1\r\n"),
			slices.Concat([]byte("Content-Type: application/octet-stream; name=\"encrypted.asc\"\r\nContent-Description: OpenPGP encrypted message\r\n"+
				"Content-Disposition: inline; filename=\"encrypted.asc\"\r\n\r\n"), withCRLF(armored)),
		}
	} else {
		armored, hash, err := s.Sign(entity)
		if err != nil {
			return nil, err
		}
		kind = "multipart/signed; micalg=" + hash + "; protocol=\"application/pgp-signature\""
		parts = [][]byte{entity, slices.Concat([]byte("Content-Type: application/pgp-signature; name=\"signature.asc\"\r\nContent-Description: OpenPGP digital signature\r\n"+
			"Content-Disposition: attachment; filename=\"signature.asc\"\r\n\r\n"), withCRLF(armored))}
	}
	var out bytes.Buffer
	out.Write(header)
	out.WriteString("Content-Type: " + kind + ";\r\n boundary=\"" + boundary + "\"\r\n\r\n")
	for _, p := range parts {
		out.WriteString("--" + boundary + "\r\n")
		out.Write(p)
		out.WriteString("\r\n")
	}
	out.WriteString("--" + boundary + "--\r\n")
	return out.Bytes(), nil
}
