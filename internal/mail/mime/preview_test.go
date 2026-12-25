package mime

import (
	"encoding/base64"
	"mime/quotedprintable"
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// Wherever a text is cut, its preview is the beginning of the right one.
func TestPreviewOfACutText(t *testing.T) {
	encodings := map[string]func(string) string{
		"8bit": func(s string) string { return s },
		"base64": func(s string) string {
			var out strings.Builder
			for s = base64.StdEncoding.EncodeToString([]byte(s)); len(s) > 76; s = s[76:] {
				out.WriteString(s[:76] + "\r\n")
			}
			return out.String() + s
		},
		"quoted-printable": func(s string) string {
			var out strings.Builder
			w := quotedprintable.NewWriter(&out)
			w.Write([]byte(s)) //nolint:errcheck
			w.Close()
			return out.String()
		},
	}
	for _, c := range []struct {
		charset string
		by      encoding.Encoding
		text    string
	}{
		{"utf-8", encoding.Nop, "Grüße aus Köln – 10 € 😀 für dich, Привет, 你好 und mehr"},
		{"", encoding.Nop, "Grüße aus Köln – 10 € 😀 für dich"},
		{"iso-8859-1", charmap.ISO8859_1, "Grüße aus Köln, schöne Grüße"},
		{"koi8-r", charmap.KOI8R, "Привет, как дела"},
		{"gb2312", simplifiedchinese.GBK, "你好世界 hello 你好"},
		{"shift_jis", japanese.ShiftJIS, "こんにちは hello 世界"},
		{"iso-2022-jp", japanese.ISO2022JP, "こんにちは hello 世界"},
		{"utf-16le", unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), "Grüße 你好 hello"},
	} {
		raw, err := c.by.NewEncoder().String(c.text)
		if err != nil {
			t.Fatal(err)
		}
		for name, encode := range encodings {
			for _, isHTML := range []bool{false, true} {
				if isHTML && strings.HasPrefix(c.charset, "utf-16") {
					continue
				}
				part := TextPart{HTML: isHTML, Charset: c.charset, Encoding: name}
				in := raw
				if isHTML {
					in = "<p>" + raw + "</p>"
				}
				in = encode(in)
				if got := Preview([]byte(in), part); got != c.text {
					t.Errorf("%s, %s: %q", c.charset, name, got)
				}
				part.Cut = true
				longest := 0
				for i := range len(in) {
					got := Preview([]byte(in[:i]), part)
					if !strings.HasPrefix(c.text, got) {
						t.Errorf("%s, %s, HTML %v, cut at %d: %q", c.charset, name, isHTML, i, got)
						break
					}
					longest = max(longest, len(got))
				}
				if longest < len(c.text)-8 {
					t.Errorf("%s, %s, HTML %v: at most %d of %d bytes", c.charset, name, isHTML, longest, len(c.text))
				}
			}
		}
	}
}

func TestPreviewOfCutHTML(t *testing.T) {
	const in = `<html><head><title>T</title><style>p { color: red }</style></head><body><!-- hidden -->` +
		`<a href="https://x.test/?a=1&amp;b=2" title="more">Hello</a>&nbsp;Tom &amp; Ann, 3 &lt; 4<br>Bye</body></html>`
	const want = "Hello Tom & Ann, 3 < 4 Bye"
	for i := range len(in) + 1 {
		if got := Preview([]byte(in[:i]), TextPart{HTML: true, Cut: true}); !strings.HasPrefix(want, got) {
			t.Errorf("cut at %d: %q", i, got)
		}
	}
	if got := Preview([]byte(in), TextPart{HTML: true}); got != want {
		t.Errorf("got %q", got)
	}
}

// Both ways to a preview follow the same rules: from an opened message, and from its
// first text part.
func TestPreviewWithoutQuotations(t *testing.T) {
	long := strings.Repeat("> earlier\n", 1000)
	for _, c := range []struct{ name, subject, text, html, want string }{
		{name: "simple", text: "Hello\n\n  Ann \n", want: "Hello Ann"},
		{name: "answer above", text: "Yes\n\nAm 1.1. schrieb Ann:\n> earlier\n> more\n", want: "Yes"},
		{name: "answer below", text: "Am 1.1. schrieb Ann:\n> earlier\n\nYes", want: "Yes"},
		{name: "answers between", text: "Hi\n\nAnn wrote:\n> one\nYes\n\n> two\nNo\n", want: "Hi Yes No"},
		{name: "below a long quotation", text: "Ann wrote:\n" + long + "Yes", want: "Yes"},
		{name: "original message", text: "Yes\n\n-----Original Message-----\nFrom: Ann\nearlier", want: "Yes"},
		{name: "only a quotation", text: "> earlier", want: "> earlier"},
		{name: "forwarded", subject: "Fwd: x", text: "Look\n\n> earlier", want: "Look > earlier"},
		{name: "forwarded text", text: "Look\n---------- Forwarded message ---------\nFrom: Ann\n> earlier", want: "Look ---------- Forwarded message --------- From: Ann > earlier"},
		{name: "encrypted", text: "-----BEGIN PGP MESSAGE-----\nVersion: 1\n\nhQEMA\n-----END PGP MESSAGE-----\n", want: ""},
		{name: "encrypted below a text", text: "See below\n-----BEGIN PGP MESSAGE-----\n\nhQEMA\n", want: "See below"},
		{name: "signed", text: "-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA256\n\nHello\n-----BEGIN PGP SIGNATURE-----\n\niQEz\n", want: "Hello"},
		{name: "blank", text: " \n\n", want: ""},

		{name: "HTML", html: "<p>Hello</p><p>Ann</p>", want: "Hello Ann"},
		{name: "nothing visible in between", html: "<p>Sale&zwnj;&nbsp;&#847;&zwnj;&nbsp;&#847; &#8203;</p><p>Now</p>", want: "Sale\u200c Now"},
		{name: "HTML answer above", html: `<p>Yes</p>On Monday, Ann wrote:<br><blockquote>earlier</blockquote>`, want: "Yes"},
		{name: "HTML answer below", html: `<div class="moz-cite-prefix">Am 1.1. schrieb Ann:<br></div><blockquote type="cite">earlier</blockquote><p>Yes</p>`, want: "Yes"},
		{name: "answers between in Gmail", html: `<p>Hi</p><div class="gmail_quote"><div>Ann wrote:<br></div><blockquote>one</blockquote><p>Yes</p><blockquote type="cite">two</blockquote></div>`, want: "Hi Yes"},
		{name: "Outlook", html: `<div>Yes</div><div id="appendonsend"></div><hr><div id="divRplyFwdMsg"><b>From:</b> Ann</div><div>earlier</div>`, want: "Yes"},
		{name: "forwarded by Outlook", html: `<div id="divRplyFwdMsg"><b>From:</b> Ann</div><div>earlier</div>`, want: "From: Ann earlier"},
		{name: "an author is quoted", html: `<p>As Goethe said</p><blockquote>Mehr Licht</blockquote>`, want: "As Goethe said Mehr Licht"},
		{name: "only an HTML quotation", html: `<blockquote type="cite">earlier</blockquote>`, want: "earlier"},
	} {
		kind, body := "plain", c.text
		if c.html != "" {
			kind, body = "html", c.html
		}
		body = strings.ReplaceAll(body, "\n", "\r\n")
		m := Parse([]byte("Subject: " + c.subject + "\r\nContent-Type: text/" + kind + "; charset=utf-8\r\n\r\n" + body))
		if got := m.Snippet(); got != c.want {
			t.Errorf("%s, opened: %q", c.name, got)
		}
		if got := Preview([]byte(body), TextPart{HTML: c.html != "", Subject: c.subject}); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	// What is behind the cut could be the answer.
	for in, isHTML := range map[string]bool{
		"Ann wrote:\r\n" + long:                                false,
		`<div>Ann wrote:</div><blockquote type="cite">` + long: true,
	} {
		if got := Preview([]byte(in), TextPart{HTML: isHTML, Cut: true}); got != "" {
			t.Errorf("only a quotation so far: %q", got)
		}
	}
}

func FuzzPreview(f *testing.F) {
	f.Add([]byte("Am 1.1. schrieb Ann:\n> earlier\n\nYes"), "utf-8", "8bit", false)
	f.Add([]byte("<p>Yes</p>Ann wrote:<br><blockquote>x<blockquote type=cite>y</blockquote></blockquote>"), "", "quoted-printable", true)
	f.Add([]byte(`<div>a<div id=appendonsend></div><hr><blockquote type=cite>b</blockquote></div>`), "gb2312", "", true)
	f.Fuzz(func(t *testing.T, raw []byte, charset, encoding string, isHTML bool) {
		for _, cut := range []bool{false, true} {
			got := Preview(raw, TextPart{HTML: isHTML, Charset: charset, Encoding: encoding, Cut: cut})
			if len([]rune(got)) > SnippetLength || strings.ContainsAny(got, "\r\n\x00") {
				t.Errorf("%q", got)
			}
		}
	})
}
