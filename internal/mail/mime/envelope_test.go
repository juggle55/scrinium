package mime

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/locale"
)

func outgoing() Outgoing {
	return Outgoing{MessageID: "1@x.test", Date: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC), From: Address{"Robin", "robin@x.test"}, To: []Address{{"", "anna@x.test"}},
		Subject: "Überraschung", Text: "Hällo\nFrom here \n-- \nRobin", Attachments: []Attachment{{Name: "a.txt", Type: "text/plain", Data: []byte("file")}}}
}

func TestSealingAndUnwrapping(t *testing.T) {
	raw, err := outgoing().Build()
	if err != nil {
		t.Fatal(err)
	}
	var plain []byte
	sealed, err := Seal{Encrypt: func(p []byte) ([]byte, error) { plain = p; return []byte("-----BEGIN PGP MESSAGE-----\n\nx\n"), nil }}.Seal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("a.txt")) || bytes.Contains(plain, []byte("robin@x.test")) || bytes.Contains(bytes.ReplaceAll(sealed, []byte("\r\n"), nil), []byte("\n")) {
		t.Errorf("sealed:\n%s\nplain:\n%s", sealed, plain)
	}
	m := Parse(sealed)
	if m.Envelope.Kind != Encrypted || string(m.Envelope.Data) != "-----BEGIN PGP MESSAGE-----\r\n\r\nx\r\n" || m.Text != "" || len(m.Parts) != 0 || m.Subject != "Überraschung" || m.Snippet() != "" || m.Incomplete {
		t.Errorf("%+v", m)
	}
	open := m.Unwrap(plain)
	if !strings.HasPrefix(open.Text, "Hällo\nFrom here ") || len(open.Parts) != 1 || open.Parts[0].Name != "a.txt" || open.Subject != "Überraschung" || open.From[0].Addr != "robin@x.test" || open.MessageID != "1@x.test" || open.Envelope.Kind != NoEnvelope {
		t.Errorf("%+v", open)
	}
	if m.Text != "" {
		t.Error("the encrypted message has changed, which others may read at the same time")
	}
	if u, err := ReadDraft(UnwrapSource(sealed, plain)); err != nil || !strings.HasPrefix(u.Text, "Hällo") || len(u.Attachments) != 1 || u.Typed.To != "anna@x.test" {
		t.Errorf("as a draft: %+v, %v", u, err)
	}
	if _, err := ReadDraft(sealed); err != ErrNotWhole {
		t.Errorf("an encrypted draft: %v", err)
	}

	var signed []byte
	sealed, err = Seal{Sign: func(p []byte) ([]byte, string, error) { signed = p; return []byte("sig\n"), "pgp-sha512", nil }}.Seal(raw)
	if err != nil {
		t.Fatal(err)
	}
	m = Parse(sealed)
	if m.Envelope.Kind != Signed || !bytes.Equal(m.Envelope.Data, signed) || string(m.Envelope.Signature) != "sig\r\n" || len(m.Parts) != 1 || !strings.HasPrefix(m.Text, "Hällo") {
		t.Errorf("signed: %+v", m)
	}
	// Some servers give lines another end.
	if m := Parse(bytes.ReplaceAll(sealed, []byte("\r\n"), []byte("\n"))); !bytes.Equal(m.Envelope.Data, signed) {
		t.Errorf("with other lines: %q", m.Envelope.Data)
	}
}

func TestEnvelopes(t *testing.T) {
	const armor = "-----BEGIN PGP MESSAGE-----\r\n\r\nhQEMA\r\n-----END PGP MESSAGE-----"
	part := func(kind, text string) string { return "--b\r\nContent-Type: " + kind + "\r\n\r\n" + text + "\r\n" }
	version, data := part("application/pgp-encrypted", "Version: 1"), part("application/octet-stream", armor)
	whole := func(kind string, parts ...string) string {
		return "Subject: ...\r\nContent-Type: " + kind + "; boundary=b\r\n\r\n" + strings.Join(parts, "") + "--b--\r\n"
	}
	for name, tt := range map[string]struct {
		raw  string
		want EnvelopeKind
	}{
		"encrypted":                {whole("multipart/encrypted", version, data), Encrypted},
		"changed by Exchange":      {whole("multipart/mixed", part("text/plain", ""), version, data), Encrypted},
		"with a text of someone":   {whole("multipart/mixed", part("text/html", "<img src='https://x.test/?"), version, data), NoEnvelope},
		"with a text before it":    {whole("multipart/mixed", part("text/plain", "Look"), version, data), NoEnvelope},
		"three encrypted":          {whole("multipart/encrypted", version, data, data), NoEnvelope},
		"in another message":       {"Content-Type: multipart/mixed; boundary=a\r\n\r\n--a\r\n" + whole("multipart/encrypted", version, data) + "--a\r\n\r\nFooter\r\n--a--\r\n", NoEnvelope},
		"as text":                  {"Subject: x\r\n\r\n" + armor + "\r\n", EncryptedText},
		"as text, with a greeting": {"Subject: x\r\n\r\nHi\r\n" + armor + "\r\n", NoEnvelope},
		"as text, twice":           {"Subject: x\r\n\r\n" + armor + "\r\n" + armor, NoEnvelope},
		"signed":                   {whole("multipart/signed", part("text/plain", "Hi"), part("application/pgp-signature", "x")), Signed},
		"signed, and more":         {whole("multipart/signed", part("text/plain", "Hi"), part("application/pgp-signature", "x"), part("text/plain", "more")), NoEnvelope},
		"signed with S/MIME":       {whole("multipart/signed", part("text/plain", "Hi"), part("application/pkcs7-signature", "x")), NoEnvelope},
		"S/MIME":                   {"Content-Type: application/pkcs7-mime; smime-type=enveloped-data; name=smime.p7m\r\n\r\nx", SMIME},
		"ordinary":                 {"Subject: x\r\n\r\nHi", NoEnvelope},
		"without parts":            {"Content-Type: multipart/encrypted\r\n\r\nx", NoEnvelope},
	} {
		if got := Parse([]byte(tt.raw)).Envelope.Kind; got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}

	// Many programs hide the subject.
	m := Parse([]byte(whole("multipart/encrypted", version, data)))
	if got := m.Unwrap([]byte("Content-Type: text/plain; protected-headers=v1\r\nSubject: The real one\r\n\r\nHi")); got.Subject != "The real one" || got.Text != "Hi" {
		t.Errorf("%+v", got)
	} else if r, f := Reply(got, false, nil, locale.In("en")), Forward(got, locale.In("en")); r.Subject != "Re: ..." || f.Subject != "Fwd: ..." || !r.Secret || !f.Secret {
		t.Errorf("an answer shows the subject to everybody: %q, %q", r.Subject, f.Subject)
	}
	// What is signed inside of what is encrypted is an envelope of its own.
	if got := m.Unwrap([]byte(whole("multipart/signed", part("text/plain", "Hi"), part("application/pgp-signature", "x")))); got.Envelope.Kind != Signed || got.Text != "Hi" {
		t.Errorf("%+v", got)
	}
	m = Parse([]byte("Subject: x\r\n\r\n" + armor))
	if got := m.Unwrap([]byte("Grüße\r\nContent-Type: text/html\r\n\r\n<b>x</b>")); got.HTML != "" || !strings.HasPrefix(got.Text, "Grüße\nContent-Type") {
		t.Errorf("%+v", got)
	}
}
