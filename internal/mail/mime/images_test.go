package mime

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/rich"
)

func picture(t *testing.T, format string, width, height int) []byte {
	t.Helper()
	m := image.NewPaletted(image.Rect(0, 0, width, height), color.Palette{color.White, color.Black})
	var out bytes.Buffer
	err := map[string]func() error{
		"png":  func() error { return png.Encode(&out, m) },
		"jpeg": func() error { return jpeg.Encode(&out, m, nil) },
		"gif":  func() error { return gif.Encode(&out, m, nil) },
	}[format]()
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestNewInlineImage(t *testing.T) {
	for _, format := range []string{"png", "jpeg", "gif"} {
		data := picture(t, format, 30, 20)
		if i, err := NewInlineImage(data); err != nil || i.Type != "image/"+format || i.Width != 30 || len(i.Data) != len(data) {
			t.Errorf("%s: %+v %v", format, i, err)
		}
		if _, err := NewInlineImage(data[:len(data)/2]); err == nil {
			t.Errorf("half a %s is an image", format)
		}
	}
	// With 16 bits for each colour, the same number of pixels needs twice the memory.
	deep := func(side int) []byte {
		var b bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, image.NewNRGBA64(image.Rect(0, 0, side, side))); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	if _, err := NewInlineImage(deep(1000)); err != nil {
		t.Error(err)
	}
	if _, err := NewInlineImage(deep(5100)); err == nil {
		t.Error("an image that needs more than 200 MB")
	}
	huge := picture(t, "png", 1, 1)
	copy(huge[16:24], []byte{0, 1, 0, 0, 0, 1, 0, 0}) // 65536 x 65536
	for name, data := range map[string]string{
		"nothing": "", "text": "hello", "SVG": `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"only the beginning": "\x89PNG\r\n\x1a\n<script>", "HTML": "GIF89a<script>alert(1)</script>",
		"WebP": "RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x00", "a bomb": string(huge),
	} {
		if i, err := NewInlineImage([]byte(data)); err == nil {
			t.Errorf("%s is an image: %+v", name, i.Type)
		}
	}
}

// outline is the structure of the parts of a message.
func outline(t *testing.T, raw []byte) string {
	t.Helper()
	p := parser{msg: &Message{}}
	var walk func(raw []byte) string
	walk = func(raw []byte) string {
		h, body := p.split(raw)
		mediaType, params := contentType(&h)
		if !strings.HasPrefix(mediaType, "multipart/") {
			return strings.TrimPrefix(strings.TrimPrefix(mediaType, "text/"), "application/")
		}
		sections, _ := splitParts(body, params["boundary"])
		var inner []string
		for _, s := range sections {
			inner = append(inner, walk(s))
		}
		return strings.TrimPrefix(mediaType, "multipart/") + "(" + strings.Join(inner, " ") + ")"
	}
	return walk(raw)
}

func TestBuildWithImages(t *testing.T) {
	text := rich.Block{Kind: rich.Paragraph, Spans: []rich.Span{{Text: "See", Bold: true}}}
	show := func(upload int64) rich.Block {
		return rich.Block{Kind: rich.Picture, Image: &rich.Image{Upload: upload, Alt: "A cat", Size: rich.Small}}
	}
	one, two := InlineImage{987654321, "image/jpeg", 300, picture(t, "jpeg", 300, 2)}, InlineImage{987654322, "image/png", 100, picture(t, "png", 100, 2)}
	file := Attachment{Name: "a.pdf", Type: "application/pdf", Data: []byte("x")}
	for _, c := range []struct {
		name  string
		text  rich.Doc
		files []Attachment
		want  string
	}{
		{"text only", rich.Doc{text}, nil, "alternative(plain html)"},
		{"images", rich.Doc{text, show(987654322), show(987654321)}, nil, "alternative(plain related(html image/png image/jpeg))"},
		{"the same one twice", rich.Doc{show(987654321), show(987654321)}, nil, "alternative(plain related(html image/jpeg))"},
		{"one that is gone", rich.Doc{show(1)}, nil, "alternative(plain html)"},
		{"attachments", rich.Doc{text}, []Attachment{file}, "mixed(alternative(plain html) pdf)"},
		{"both", rich.Doc{text, show(987654321)}, []Attachment{file}, "mixed(alternative(plain related(html image/jpeg)) pdf)"},
	} {
		o := Outgoing{MessageID: "id@x.test", Date: time.Now(), From: Address{Addr: "a@x.test"}, To: []Address{{Addr: "b@x.test"}}, Text: c.text.Text(), Rich: &c.text, Images: []InlineImage{one, two}, Attachments: c.files}
		raw, err := o.Build()
		if err != nil {
			t.Fatal(err)
		}
		if got := outline(t, raw); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if strings.Contains(string(raw), "98765432") {
			t.Errorf("%s: it tells the number of the upload", c.name)
		}
		m := Parse(raw)
		if c.name == "both" {
			if len(m.Parts) != 2 || m.Parts[0].Name != "image-1.jpg" || !m.Parts[0].Inline || m.Parts[1].Name != "a.pdf" || m.Parts[1].Inline || !strings.Contains(m.HTML, `src="part:`) {
				t.Errorf("read: %+v %s", m.Parts, m.HTML)
			}
			if !strings.Contains(m.Text, "[A cat]") {
				t.Errorf("plain: %q", m.Text)
			}
		}
	}
}

// Written by hand after drafts of these programs.
func TestDraftsWithImagesOfOtherPrograms(t *testing.T) {
	data := base64.StdEncoding.EncodeToString(picture(t, "png", 30, 20))
	tiff := base64.StdEncoding.EncodeToString([]byte("II*\x00 no browser shows this"))
	const head = "From: a@x.test\nTo: b@x.test\nSubject: x\nMIME-Version: 1.0\n"
	for name, c := range map[string]struct{ raw, want, files string }{
		"Thunderbird": {head + "X-Mozilla-Draft-Info: internal/draft; vcard=0\nContent-Type: multipart/alternative; boundary=\"b1\"\n\n--b1\nContent-Type: text/plain; charset=UTF-8; format=flowed\n\nHi\n\n\n--b1\nContent-Type: multipart/related; boundary=\"b2\"\n\n--b2\nContent-Type: text/html; charset=UTF-8\n\n" +
			"<!DOCTYPE html><html><head></head><body><p>Hi</p><p><img src=\"cid:part1.x@x.test\" moz-do-not-send=\"false\" alt=\"A cat\" width=\"400\" height=\"266\"></p><p>Bye<br></p></body></html>\n--b2\nContent-Type: image/png; name=\"cat.png\"\nContent-Disposition: inline; filename=\"cat.png\"\nContent-Id: <part1.x@x.test>\nContent-Transfer-Encoding: base64\n\n" + data + "\n--b2--\n--b1--\n",
			"Hi\n[A cat]\nBye", ""},
		"Apple Mail": {head + "X-Uniform-Type-Identifier: com.apple.mail-draft\nContent-Type: multipart/alternative; boundary=\"b1\"\n\n--b1\nContent-Type: text/plain; charset=us-ascii\n\nHi\n\n--b1\nContent-Type: multipart/mixed; boundary=\"b2\"\n\n--b2\nContent-Type: multipart/related; type=\"text/html\"; boundary=\"b3\"\n\n--b3\nContent-Type: text/html; charset=us-ascii\n\n" +
			"<html><body style=\"overflow-wrap: break-word;\">Hi<div><br></div><div><img alt=\"IMG_1.png\" src=\"cid:A1@x.test\"></div><div>Bye</div></body></html>\n--b3\nContent-Type: image/png; x-unix-mode=0644; name=\"IMG_1.png\"\nContent-Disposition: inline; filename=IMG_1.png\nContent-Id: <A1@x.test>\nContent-Transfer-Encoding: base64\n\n" + data + "\n--b3--\n--b2\nContent-Type: application/pdf; name=a.pdf\nContent-Disposition: attachment; filename=a.pdf\n\nx\n--b2--\n--b1--\n",
			"Hi\n\n[IMG_1.png]\nBye", "a.pdf"},
		"Outlook": {head + "X-Unsent: 1\nContent-Type: multipart/related; boundary=\"b1\"; type=\"multipart/alternative\"\n\n--b1\nContent-Type: multipart/alternative; boundary=\"b2\"\n\n--b2\nContent-Type: text/plain; charset=\"us-ascii\"\n\nHi\n\n--b2\nContent-Type: text/html; charset=\"us-ascii\"\n\n" +
			"<html xmlns:o=\"urn:schemas-microsoft-com:office:office\"><body><div class=WordSection1><p class=MsoNormal>Hi<o:p></o:p></p><p class=MsoNormal><img width=188 height=125 style='width:1.9583in;height:1.302in' id=\"Picture_1\" src=\"cid:image001.png@01DB\" alt=\"A cat\"><o:p></o:p></p><p class=MsoNormal><img src=\"cid:image002.tif@01DB\">Bye<o:p></o:p></p></div></body></html>\n--b2--\n--b1\nContent-Type: image/png; name=\"image001.png\"\nContent-Description: image001.png\nContent-Disposition: inline; filename=\"image001.png\"; size=1\nContent-ID: <image001.png@01DB>\nContent-Transfer-Encoding: base64\n\n" + data +
			"\n--b1\nContent-Type: image/tiff; name=\"image002.tif\"\nContent-Disposition: inline; filename=\"image002.tif\"\nContent-ID: <image002.tif@01DB>\nContent-Transfer-Encoding: base64\n\n" + tiff + "\n--b1--\n",
			"Hi\n[A cat]\nBye", "image002.tif"},
	} {
		d, err := ReadDraft([]byte(strings.ReplaceAll(c.raw, "\n", "\r\n")))
		if err != nil || d.Rich == nil {
			t.Errorf("%s: %v %+v", name, err, d)
			continue
		}
		var files []string
		for _, a := range d.Attachments {
			files = append(files, a.Name)
		}
		if got := d.Rich.Text(); got != c.want || strings.Join(files, " ") != c.files || len(d.InText) != 1 {
			t.Errorf("%s: %q, files %q, %d images", name, got, files, len(d.InText))
		}
		for _, i := range d.Rich.Images() {
			if d.InText[i.Part].Width != 30 {
				t.Errorf("%s: nothing for %+v", name, i)
			}
		}
	}
}

// What is quoted has a word where an image was, but not for each line and tracker of a newsletter.
func TestQuotedImages(t *testing.T) {
	raw := "From: a@x.test\r\nMessage-ID: <1@x.test>\r\nContent-Type: multipart/related; boundary=b\r\n\r\n--b\r\nContent-Type: text/html\r\n\r\n" +
		`<p><b>Look</b></p><p><img src="cid:1" alt="A cat"></p><p><img src="cid:1"></p><img src="https://track.test/x.gif" alt="logo">` +
		"\r\n--b\r\nContent-Type: image/png\r\nContent-ID: <1>\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(picture(t, "png", 3, 2)) + "\r\n--b--\r\n"
	o := Reply(Parse([]byte(raw)), false, nil, locale.In("en"))
	if got := o.Rich.Text(); !strings.HasSuffix(got, "> *Look*\n> (Image: A cat)\n> (Image)") || len(o.Rich.Images()) != 0 {
		t.Errorf("reply: %q", got)
	}
}

func TestFiftyImages(t *testing.T) {
	o := Outgoing{MessageID: "id@x.test", Date: time.Now(), From: Address{Addr: "a@x.test"}, Rich: &rich.Doc{}, Text: "x"}
	for i := range 50 {
		o.Images = append(o.Images, InlineImage{int64(i + 1), "image/png", i + 1, picture(t, "png", i+1, 1)})
		*o.Rich = append(*o.Rich, rich.Block{Kind: rich.Picture, Image: &rich.Image{Upload: int64(i + 1), Size: rich.Full}})
	}
	raw, err := o.BuildDraft(Recipients{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := ReadDraft(raw)
	if err != nil || len(d.InText) != 50 || len(d.Attachments) != 0 {
		t.Fatalf("%d images, %d attachments, %v", len(d.InText), len(d.Attachments), err)
	}
	for n, i := range d.Rich.Images() { // in the same order
		if d.InText[i.Part].Width != n+1 {
			t.Errorf("image %d is %d pixels wide", n+1, d.InText[i.Part].Width)
		}
	}
}
