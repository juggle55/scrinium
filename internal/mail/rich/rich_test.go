package rich

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// show writes a text in one line, with *bold*, /italic/,
// ~strike~, `code` and [text](link).
func show(d Doc) string {
	var out []string
	for _, b := range d {
		line := string(b.Kind)
		if b.Quote > 0 {
			line += fmt.Sprint(" q", b.Quote)
		}
		if b.Level > 0 {
			line += fmt.Sprint(" l", b.Level)
		}
		line += ":"
		for _, s := range b.Spans {
			text := s.Text
			for _, m := range []struct {
				on   bool
				mark string
			}{{s.Bold, "*"}, {s.Italic, "/"}, {s.Strike, "~"}, {s.Code, "`"}} {
				if m.on {
					text = m.mark + text + m.mark
				}
			}
			if s.Link != "" {
				text = "[" + text + "](" + s.Link + ")"
			}
			line += text
		}
		if b.Image != nil {
			line += fmt.Sprintf("%s%d %q %s", b.Image.Part, b.Image.Upload, b.Image.Alt, b.Image.Size)
		}
		out = append(out, strings.ReplaceAll(line, "\n", "⏎"))
	}
	return strings.Join(out, "|")
}

func line(kind Kind, quote, level int, spans ...Span) Block {
	if spans == nil {
		spans = []Span{}
	}
	return Block{Kind: kind, Quote: quote, Level: level, Spans: spans}
}

var sample = Doc{
	line(Heading, 0, 0, Span{Text: "Plan"}),
	line(Paragraph, 0, 0, Span{Text: "Some "}, Span{Text: "bold", Bold: true}, Span{Text: " and "}, Span{Text: "both", Bold: true, Italic: true}, Span{Text: " words."}),
	line(Paragraph, 0, 0),
	line(Bullet, 0, 0, Span{Text: "one"}),
	line(Number, 0, 1, Span{Text: "first"}),
	line(Number, 0, 1, Span{Text: "second\nline"}),
	line(Bullet, 0, 0, Span{Text: "two"}),
	line(Code, 0, 0, Span{Text: "if a < b {"}),
	line(Code, 0, 0, Span{Text: "    b()"}),
	line(Paragraph, 0, 0, Span{Text: "See "}, Span{Text: "the page", Link: "https://x.test/?a=1&b=2"}, Span{Text: " or "}, Span{Text: "https://y.test", Link: "https://y.test"}),
	line(Paragraph, 1, 0, Span{Text: "Bob wrote", Strike: true}),
	line(Bullet, 1, 0, Span{Text: "quoted"}),
	line(Paragraph, 2, 0, Span{Text: "deeper"}),
}

func TestWriting(t *testing.T) {
	const text = "Plan\nSome *bold* and *_both_* words.\n\n- one\n   1. first\n   2. second\n      line\n- two\n    if a < b {\n        b()\n" +
		"See the page <https://x.test/?a=1&b=2> or https://y.test\n> ~Bob wrote~\n> - quoted\n>> deeper"
	if got := sample.Text(); got != text {
		t.Errorf("text\n%s\nwant\n%s", got, text)
	}
	const html = `<h3 style="margin:0">Plan</h3>
<p style="margin:0">Some <strong>bold</strong> and <strong><em>both</em></strong> words.</p>
<p style="margin:0"><br></p>
<ul style="margin:0 0 0 1.5em;padding:0"><li>one
<ol style="margin:0 0 0 1.5em;padding:0"><li>first
</li><li>second<br>line
</li></ol></li><li>two
</li></ul><pre style="margin:0;font-family:monospace;white-space:pre-wrap">
if a &lt; b {
    b()
</pre>
<p style="margin:0">See <a href="https://x.test/?a=1&amp;b=2">the page</a> or <a href="https://y.test">https://y.test</a></p>
<blockquote type="cite" style="margin:0 0 0 0.8ex;border-left:2px solid #ccc;padding-left:1ex"><p style="margin:0"><s>Bob wrote</s></p>
<ul style="margin:0 0 0 1.5em;padding:0"><li>quoted
</li></ul><blockquote type="cite" style="margin:0 0 0 0.8ex;border-left:2px solid #ccc;padding-left:1ex"><p style="margin:0">deeper</p>
</blockquote></blockquote>`
	if got := sample.HTML(nil); got != html {
		t.Errorf("html\n%s\nwant\n%s", got, html)
	}
	if got := show(FromHTML(html, nil)); got != show(sample) {
		t.Errorf("back\n%s\nwant\n%s", got, show(sample))
	}
	if sample.IsPlain() || !(Doc{line(Paragraph, 1, 0, Span{Text: "x"})}).IsPlain() {
		t.Error("IsPlain")
	}
}

func TestPlainTextStaysTheSame(t *testing.T) {
	for _, text := range []string{"", "a", "a\n", "\n\nBob wrote:\n> Hi\n>\n>> older\n> > strange\n\n-- \nAda", "  two  spaces  ", "> \n>x"} {
		d := FromText(text)
		if !d.IsPlain() {
			t.Errorf("%q is formatted", text)
		}
		want := strings.NewReplacer("> > ", ">> ", ">x", "> x", "> \n", ">\n").Replace(text)
		if got := d.Text(); got != want {
			t.Errorf("%q becomes %q", text, got)
		}
	}
}

// Whatever a browser sends, only what the package knows is left.
func TestClean(t *testing.T) {
	var d Doc
	err := json.Unmarshal([]byte(`[{"kind":"script","quote":-3,"level":9,"spans":[{"text":"a\u0000b\r\nc\td","link":"javascript:alert(1)","bold":true}]},
		{"kind":"bullet","quote":99,"level":7,"spans":null},{"kind":"bullet","quote":10,"level":7,"spans":[{"text":""},{"text":" ","bold":true}]},
		{"kind":"code","spans":[{"text":"x\ny","italic":true}]}]`), &d)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := show(Clean(d)), "text:*ab*⏎*c    d*|bullet q10:|bullet q10 l1: |code:x|code:y"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for link, ok := range map[string]bool{"https://x.test": true, "http://x.test/a b": false, "mailto:a@x.test": true, "javascript:x": false, " JavaScript:x": false,
		"java\nscript:x": false, "data:text/html,x": false, "//x.test": false, "/api/v1": false, "https:": false, "vbscript:x": false, "": false, "https://" + strings.Repeat("x", 3000): false} {
		if (CleanLink(link) != "") != ok {
			t.Errorf("%.40q: %v", link, !ok)
		}
	}
}

func TestReading(t *testing.T) {
	for name, tt := range map[string][2]string{
		"paragraphs":     {"<p>a</p><p>b <b>c</b></p>", "text:a|text:b *c*"},
		"spaces":         {"<div>  a \n b </div>\n <div>c&nbsp; d</div>", "text:a b|text:c  d"},
		"breaks":         {"a<br>b<br><br>c<br>", "text:a⏎b⏎⏎c"},
		"nested":         {"<div><div><div>a</div></div>b<div>c</div></div>", "text:a|text:b|text:c"},
		"styles":         {`<span style="font-weight:700">a</span><span style="font-style:italic">b</span><span style="text-decoration:line-through">c</span>`, "text:*a*/b/~c~"},
		"links":          {`<a href="https://x.test">a <b>b</b></a> <a href="javascript:x">c</a> <a name=x>d</a>`, "text:[a ](https://x.test)[*b*](https://x.test) c d"},
		"lists":          {"<ul><li>a<ol><li>b</li></ol></li><li><p>c</p><p>d</p></li></ul>", "bullet:a|number l1:b|bullet:c|text:d"},
		"wild list":      {"<ul><ul><li>a</li></ul></ul><li>b", "bullet:a|bullet:b"},
		"table":          {"<table><tr><td>a</td><td>b</td></tr><tr><td>c</td></tr></table>", "text:a b|text:c"},
		"image":          {`<p>a<img src="https://track.test/x.png" alt="logo">b</p>`, "text:ab"},
		"quote":          {`<p>x</p><blockquote><p>a</p><blockquote>b</blockquote></blockquote><p>y</p>`, "text:x|text q1:a|text q2:b|text:y"},
		"code":           {"<pre>a\n  b</pre><p>x <code>y</code></p>", "code:a|code:  b|text:x `y`"},
		"dangerous":      {`<script>a</script><style>b</style><svg><text>c</text></svg><p onclick="x">d</p><iframe srcdoc="e"></iframe><template>f</template>`, "text:d"},
		"hidden":         {`<div style="display:none">preview</div><p>a</p>`, "text:a"},
		"earlier folded": {`<p>a</p><details><summary data-earlier></summary><blockquote>b</blockquote></details>`, "text:a|text q1:b"},
		"nothing":        {"<p></p><div> </div>", ""},
		// Written by hand after what these programs put on the clipboard.
		"Google Docs": {`<meta charset='utf-8'><b style="font-weight:normal;" id="docs-internal-guid-1"><p dir="ltr" style="line-height:1.38"><span style="font-size:11pt;font-weight:400">a </span><span style="font-weight:700">b</span></p><br><ul style="margin-top:0"><li dir="ltr" aria-level="1"><p dir="ltr" role="presentation"><span style="font-weight:400">c</span></p></li></ul></b><br class="Apple-interchange-newline">`,
			"text:a *b*|text:|bullet:c"},
		"Word": {`<html xmlns:o="urn:schemas-microsoft-com:office:office"><head><style><!-- p.MsoNormal {margin:0} --></style></head><body lang=DE><!--StartFragment--><p class=MsoNormal>a <b>b</b><o:p></o:p></p><p class=MsoListParagraph style='text-indent:-18.0pt;mso-list:l0 level1 lfo1'><![if !supportLists]><span style='font-family:Symbol'><span style='mso-list:Ignore'>·<span style='font:7.0pt "Times New Roman"'>&nbsp;&nbsp; </span></span></span><![endif]>c<o:p></o:p></p><p class=MsoListParagraph style='mso-list:l1 level2 lfo2'><span style='mso-list:Ignore'>1.<span>&nbsp; </span></span>d</p><!--EndFragment--></body></html>`,
			"text:a *b*|bullet:c|number l1:d"},
		"LibreOffice": {`<html><head><style type="text/css">p { x }</style></head><body lang="de-DE"><p style="line-height: 100%">a <i>b</i></p><ol><li><p style="x">c</p></li></ol></body></html>`, "text:a /b/|number:c"},
	} {
		if got := show(FromHTML(tt[0], nil)); got != tt[1] {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, tt[1])
		}
	}
}

func randomDoc(r *rand.Rand) Doc {
	words := []string{"a", "word", " ", "  ", "<b>", "&amp;", "\n", "ä😀", "> x", "- ", "*", "-- "}
	d := Doc{}
	for range 1 + r.Intn(12) {
		b := Block{Kind: []Kind{Paragraph, Paragraph, Heading, Code, Bullet, Bullet, Number, Number}[r.Intn(8)], Quote: max(0, r.Intn(6)-3), Level: r.Intn(4)}
		for range r.Intn(5) {
			s := Span{Text: words[r.Intn(len(words))] + words[r.Intn(len(words))], Bold: r.Intn(4) == 0, Italic: r.Intn(4) == 0, Strike: r.Intn(6) == 0, Code: r.Intn(6) == 0}
			if r.Intn(5) == 0 {
				s.Link = []string{"https://x.test/?a=1&b=\"2\"", "mailto:a@x.test"}[r.Intn(2)]
			}
			b.Spans = append(b.Spans, s)
		}
		if r.Intn(6) == 0 {
			b.Kind, b.Image = Picture, &Image{Upload: int64(1 + r.Intn(3)), Alt: words[r.Intn(len(words))], Size: []Size{Small, Medium, Full}[r.Intn(3)]}
		}
		d = append(d, b)
	}
	return Clean(d)
}

func source(i *Image) (string, int) { return fmt.Sprint("cid:", i.Upload), 3000 }

func find(address, alt string) (*Image, string) {
	id, _ := strconv.ParseInt(strings.TrimPrefix(address, "cid:"), 10, 64)
	return &Image{Upload: id, Alt: alt}, ""
}

// What is written comes back the same, also through the sanitizer of others.
func TestThereAndBack(t *testing.T) {
	for seed := range int64(20_000) {
		d := Clean(randomDoc(rand.New(rand.NewSource(seed))).trimmed())
		if again := Clean(d); !reflect.DeepEqual(again, d) && show(again) != show(d) {
			t.Fatalf("seed %d: cleaning changes\n%s\nto\n%s", seed, show(d), show(again))
		}
		if back := FromHTML(d.HTML(source), find); show(back) != show(d) {
			t.Fatalf("seed %d:\n%s\nbecomes\n%s\nhtml %s", seed, show(d), show(back), d.HTML(source))
		}
		if d.IsPlain() && !strings.Contains(d.Text(), ">") {
			if back := FromText(d.Text()); back.Text() != d.Text() {
				t.Fatalf("seed %d: %q", seed, d.Text())
			}
		}
	}
}

func FuzzFromHTML(f *testing.F) {
	f.Add("<p>a<b>b</b></p><ul><li>c")
	f.Add(sample.HTML(nil))
	f.Add(`<ul><li>a<img src="cid:1" alt="x" width="200"><br>b<li><img src="cid:2"></ul><blockquote><p><img src="cid:3" style="width:100%">c</p></blockquote>`)
	f.Fuzz(func(t *testing.T, text string) {
		d := FromHTML(text, find)
		once := d.HTML(source)
		if back := FromHTML(once, find); show(back) != show(d) {
			t.Errorf("%q:\n%s\nbecomes\n%s", text, show(d), show(back))
		}
		d.Text()
	})
}

func TestWithoutSignature(t *testing.T) {
	for text, want := range map[string]string{
		"a\n-- \nAda\nCompany":                        "a",
		"a\n\n-- \nAda\n\nOn Monday, Bob wrote:\n> b": "a\n\nOn Monday, Bob wrote:\n> b",
		"a\nOn Monday, Bob wrote:\n> b\n> -- \n> Bob": "a\nOn Monday, Bob wrote:\n> b\n> -- \n> Bob",
		"-- \nonly": "-- \nonly",
		"a\nb":      "a\nb",
	} {
		if got := FromText(text).WithoutSignature().Text(); got != want {
			t.Errorf("%q becomes %q", text, got)
		}
	}
}

// Strangers write what is quoted. Nothing may take very long.
func TestHostileHTML(t *testing.T) {
	for _, part := range []string{"<b><p>", "<div>", "<a href='https://x.test'><b><i>", "<table><tr><td>", "<ul><li>", "<blockquote>", "<p style='mso-list:l0 level1'><span>", "<br>", "<pre>\n", "&nbsp; "} {
		start := time.Now()
		d := FromHTML(strings.Repeat(part, 1_000_000/len(part))+"x", nil)
		size := len(d.HTML(nil)) + len(d.Text())
		if took := time.Since(start); took > 3*time.Second || size > 20<<20 {
			t.Errorf("%q: %v, %d bytes", part, took, size)
		} else if took > 300*time.Millisecond {
			t.Logf("%q: %v", part, took)
		}
	}
}

func TestImages(t *testing.T) {
	for name, tt := range map[string][2]string{
		"between lines":    {`<p>a</p><p><img src="cid:1" alt="A  cat" width="200"></p><p>b</p>`, `text:a|image:1 "A cat" small|text:b`},
		"inside of a line": {`<p>a <img src="cid:1" width=400> b</p>`, `text:a|image:1 "" medium|text:b`},
		"Thunderbird":      {`<p>a<br></p><p><img src="cid:1" alt="" width="1200" height="800"><br></p><p>b</p>`, `text:a|image:1 "" full|text:b`},
		"Apple Mail":       {`<div>a<br><br><img id="x" src="cid:1" apple-inline="yes"><br><br>b</div>`, `text:a⏎|image:1 "" full|text:⏎b`},
		"Outlook":          {`<p class=MsoNormal><span style='mso-no-proof:yes'><img width=192 height=100 style='width:2.0in' src="cid:1" alt="Logo"></span><o:p></o:p></p><p class=MsoNormal>b</p>`, `image:1 "Logo" small|text:b`},
		"in a list":        {`<ul><li>a<img src="cid:1"></li><li><img src="cid:2"></li><li>b</li></ul>`, `bullet:a|image:1 "" full|image:2 "" full|bullet:b`},
		"quoted":           {`<blockquote><img src="cid:1" style="width:100%"></blockquote>x`, `image q1:1 "" full|text:x`},
		"in a table":       {`<table><tr><td><img src="cid:1"></td><td>a</td></tr></table>`, `image:1 "" full|text:a`},
		"two in a line":    {`<p><img src="cid:1"><img src="cid:2"></p>`, `image:1 "" full|image:2 "" full`},
		"only a break":     {`<p><br><img src="cid:1"></p>`, `image:1 "" full`},
	} {
		if got := show(FromHTML(tt[0], find)); got != tt[1] {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, tt[1])
		}
	}
	d := Doc{line(Paragraph, 0, 0, Span{Text: "a"}), {Kind: Picture, Image: &Image{Upload: 1, Alt: `"A" <cat>`, Size: Medium}}, {Kind: Picture, Quote: 1, Image: &Image{Upload: 2, Size: Full}}}
	if got := d.Text(); got != "a\n[\"A\" <cat>]\n> [image-2]" {
		t.Errorf("plain: %q", got)
	}
	small := func(i *Image) (string, int) {
		if i.Upload == 2 {
			return "", 0
		}
		return "cid:x", 300
	}
	if got, want := d.HTML(small), `<p style="margin:0">a</p>
<p style="margin:0"><img src="cid:x" alt="&#34;A&#34; &lt;cat&gt;" width="300" style="width:300px;max-width:100%;height:auto"></p>
<blockquote type="cite" style="margin:0 0 0 0.8ex;border-left:2px solid #ccc;padding-left:1ex"><p style="margin:0"><br></p>
</blockquote>`; got != want {
		t.Errorf("html\n%s\nwant\n%s", got, want)
	}
	if d.IsPlain() || len(d.Images()) != 2 || len(d.KeepImages(func(i *Image) bool { return i.Upload == 2 })) != 2 {
		t.Error("the images are not found")
	}

	// Whatever a browser sends.
	var wild Doc
	if err := json.Unmarshal([]byte(`[{"kind":"image","spans":[{"text":"x"}],"level":3,"image":{"upload":7,"alt":" a\n\u0000b ","size":"huge","Part":"1.2"}},
		{"kind":"image"},{"kind":"image","image":{"upload":-1}},{"kind":"text","image":{"upload":1},"spans":[]}]`), &wild); err != nil {
		t.Fatal(err)
	}
	if got := show(Clean(wild)); got != `image:7 "a b" medium|text:` {
		t.Errorf("clean: %s", got)
	}
	long := Clean(Doc{{Kind: Picture, Image: &Image{Upload: 1, Alt: strings.Repeat("ä", 600)}}})
	if n := len([]rune(long[0].Image.Alt)); n != maxAlt {
		t.Errorf("a description of %d characters", n)
	}
}
