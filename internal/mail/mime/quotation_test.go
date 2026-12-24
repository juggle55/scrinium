package mime

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

func htmlMail(subject, body string) *Message {
	return Parse([]byte("Subject: " + subject + "\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + body))
}

// The HTML follows the pattern of the programs, but is written by hand.
func TestFoldingHTML(t *testing.T) {
	const (
		gmail = `<div dir="ltr">Answer</div><br><div class="gmail_quote gmail_quote_container"><div dir="ltr" class="gmail_attr">Am Mo., 2. Feb. 2026 um 10:00 Uhr schrieb Ann &lt;<a href="mailto:a@x.test">a@x.test</a>&gt;:<br></div>` +
			`<blockquote class="gmail_quote" style="margin:0px 0px 0px 0.8ex">Earlier</blockquote></div>`
		outlookWeb = `<div class="elementToProof">Answer</div><div id="appendonsend"></div><hr style="width:98%"><div id="divRplyFwdMsg" dir="ltr"><font><b>Von:</b> Ann<br><b>Betreff:</b> x</font><div>&nbsp;</div></div><div>Earlier</div>`
		outlook    = `<div class="WordSection1"><p class="MsoNormal">Answer<o:p></o:p></p><div><div style="border:none;border-top:solid #E1E1E1 1.0pt;padding:3.0pt 0cm 0cm 0cm"><p class="MsoNormal"><b>From:</b> Ann<br><b>Sent:</b> Monday</p></div></div>` +
			`<p class="MsoNormal">Earlier</p></div>`
		apple       = `<body>Answer<div><br><blockquote type="cite"><div>On 2. Feb 2026, at 10:00, Ann wrote:</div><br><div>Earlier</div></blockquote></div><br></body>`
		thunderbird = `<p>Answer</p><div class="moz-cite-prefix">Am 02.02.26 um 10:00 schrieb Ann:<br></div><blockquote type="cite" cite="mid:x"><p>Earlier</p></blockquote><br>`
		scrinium    = `<p>Answer</p>On Monday, Ann wrote:<br><blockquote>Earlier</blockquote>`
	)
	for _, c := range []struct {
		name, subject, body string
		before, inside      string // folded, empty if nothing is
	}{
		{"Gmail", "Re: x", gmail, "Answer", "Ann|Earlier"},
		{"Outlook on the web", "Re: x", outlookWeb, "Answer", "Von:|Earlier"},
		{"Outlook", "Re: x", outlook, "Answer", "From:|Earlier"},
		{"Outlook, answered again", "Re: x", `<div class="WordSection1"><p>New</p>` + outlook + `</div>`, "New", "From:|Earlier"},
		{"Apple Mail", "Re: x", apple, "Answer", "Ann wrote|Earlier"},
		{"Thunderbird", "Re: x", thunderbird, "Answer", "schrieb Ann|Earlier"},
		{"introduced by a line", "Re: x", scrinium, "Answer", "Ann wrote|Earlier"},
		{"nested", "Re: x", `<p>Answer</p><blockquote type="cite">` + strings.Repeat(`<blockquote type="cite">`, 10) + "Earlier" + strings.Repeat("</blockquote>", 11), "Answer", "Earlier"},
		{"an image as the answer", "Re: x", `<img src="cid:x"><blockquote type="cite">Earlier</blockquote>`, "", "Earlier"},
		{"broken", "Re: x", `<div>Answer<blockquote type="cite"><div><p>Earlier`, "Answer", "Earlier"},

		{"answer below", "Re: x", `<blockquote type="cite">Earlier</blockquote><p>Answer</p>`, "", ""},
		{"answers between", "Re: x", `<p>Hi</p><blockquote type="cite">One</blockquote><p>Answer</p><blockquote type="cite">Two</blockquote>`, "", ""},
		{"answers between in Gmail", "Re: x", strings.Replace(gmail, "</blockquote></div>", "</blockquote><div>Between</div><blockquote>More</blockquote></div>", 1), "", ""},
		{"below in Gmail", "Re: x", gmail + "<div>Below</div>", "", ""},
		{"below in Outlook", "Re: x", "<div>" + outlookWeb + "</div><p>Below</p>", "", ""},
		{"only a quotation", "Re: x", `<br>&nbsp;<blockquote type="cite">Earlier</blockquote>`, "", ""},
		{"only a quotation in Gmail", "Re: x", gmail[strings.Index(gmail, "<br>"):], "", ""},
		{"forwarded by Gmail", "x", `<div>Look</div><div class="gmail_quote"><div class="gmail_attr">---------- Forwarded message ---------<br>Von: Ann</div>Earlier</div>`, "", ""},
		{"forwarded by Outlook", "WG: x", outlookWeb, "", ""},
		{"forwarded, English", "Fwd: x", thunderbird, "", ""},
		{"forwarded by Apple", "x", `<p>Look</p><blockquote type="cite"><div>Begin forwarded message:</div>Earlier</blockquote>`, "", ""},
		{"an author is quoted", "x", `<p>As Goethe said</p><blockquote>Mehr Licht</blockquote>`, "", ""},
		{"no quotation", "x", `<p>Hello</p>`, "", ""},
	} {
		m := htmlMail(c.subject, c.body)
		begin := strings.Index(m.HTML, Folded)
		if (begin >= 0) != (c.inside != "") {
			t.Errorf("%s: folded %v\n%s", c.name, begin >= 0, m.HTML)
			continue
		}
		if begin >= 0 {
			end := strings.Index(m.HTML, foldedEnd)
			if end < begin || !strings.Contains(m.HTML[:begin], c.before) {
				t.Fatalf("%s:\n%s", c.name, m.HTML)
			}
			for want := range strings.SplitSeq(c.inside, "|") {
				if !strings.Contains(m.HTML[begin:end], want) || strings.Contains(m.HTML[:begin], want) {
					t.Errorf("%s: %q is not inside\n%s", c.name, want, m.HTML)
				}
			}
		}
		if strings.ContainsAny(m.HTML+m.Text, "\uE001\uE002") {
			t.Errorf("%s: a mark is left\n%s", c.name, m.HTML)
		}
		if !strings.Contains(m.Text, "Earlier") && strings.Contains(c.body, "Earlier") {
			t.Errorf("%s: the text for answers is not complete: %q", c.name, m.Text)
		}
	}
}

func TestFoldingText(t *testing.T) {
	for _, c := range []struct{ name, subject, text, visible string }{
		{"English", "Re: x", "Yes\n\nOn Monday, Ann wrote:\n> Hi\n>> Hello\n", "Yes"},
		{"German", "Re: x", "Ja\n\nAm Montag schrieb\nAnn <a@x.test>:\n\n> Hi\n\n> Ho", "Ja"},
		{"no introduction", "Re: x", "Yes\n\n> Hi", "Yes"},
		{"Outlook", "Re: x", "Yes\n\n-----Original Message-----\nFrom: Ann\n\nHi\n> Hello\nBye", "Yes"},
		{"Outlook, German", "AW: x", "Ja\n\n-----Ursprüngliche Nachricht-----\nVon: Ann\n\nHi", "Ja"},
		{"below", "Re: x", "Ann wrote:\n> Hi\n\nYes", ""},
		{"between", "Re: x", "Hi\n> One\nYes\n> Two", ""},
		{"with a signature below", "Re: x", "Yes\n> Hi\n-- \nBob", ""},
		{"only a quotation", "Re: x", "\n> Hi\n", ""},
		{"only an original", "Re: x", "-----Original Message-----\nHi", ""},
		{"forwarded", "Fwd: x", "Look\n> Hi", ""},
		{"forwarded without a prefix", "x", "Look\n---------- Forwarded message ----------\n> Hi", ""},
		{"nothing", "x", "Hello", ""},
		{"empty", "x", "", ""},
	} {
		m := Message{Subject: c.subject, Text: c.text}
		text, earlier := m.Earlier()
		if c.visible == "" {
			if text != c.text || earlier != "" {
				t.Errorf("%s: folds %q", c.name, earlier)
			}
			continue
		}
		if text != c.visible || !strings.Contains(c.text, earlier) || !strings.Contains(earlier, "Hi") {
			t.Errorf("%s: %q, %q", c.name, text, earlier)
		}
	}
}

// Messages cannot write the mark themselves, whatever they try.
func TestFoldingCannotBeForged(t *testing.T) {
	for _, body := range []string{
		Folded + "hidden" + foldedEnd, `<details><summary data-earlier="">x</summary>hidden</details>`, `<p title='` + Folded + `'>x</p>`,
		`<a href="https://x.test/<summary data-earlier></summary>">x</a>`, "&lt;details&gt;&lt;summary data-earlier&gt;&lt;/summary&gt;",
		"\uE001AAAA\uE001hidden\uE002AAAA\uE002",
		`<p>x</p><blockquote type="cite"><style></blockquote>` + Folded + `</style>x</blockquote>`,
	} {
		m := htmlMail("Re: x", body)
		if n := len(regexp.MustCompile(`<[^>]*data-earlier`).FindAllString(m.HTML, -1)); n > strings.Count(m.HTML, Folded) || (n > 0 && !strings.Contains(body, "blockquote")) || n > 1 {
			t.Errorf("%s became\n%s", body, m.HTML)
		}
	}
	// What is inside is as clean as the rest.
	m := htmlMail("Re: x", `<p>Answer</p><blockquote type="cite" onclick="evil()"><script>evil()</script><img src="http://x.test/a.png" onerror="evil()"><svg><style><a title="</style><img src=x onerror=evil()>"></blockquote>`)
	if !strings.Contains(m.HTML, Folded) || regexp.MustCompile(`<[^>]*(script|onclick|onerror|http://x)`).MatchString(m.HTML) || len(m.RemoteImages) == 0 {
		t.Errorf("%q\n%s", m.RemoteImages, m.HTML)
	}
}

func TestFoldingIsNotSlow(t *testing.T) {
	fill := func(s string) string { return strings.Repeat(s, (maxFoldable-100)/len(s)) }
	for i, body := range []string{fill("<b>"), fill("<blockquote>"), fill("<a><b><i>x"), fill("<p>x</p>"), fill("<table><tr><td>"), fill(`<div style="border-top:solid">`),
		fill(`<div style="border-top:solid">x</div>`), fill("<br>"), fill("<font><p>")} {
		start := time.Now()
		htmlMail("Re: x", "<p>x</p>"+body+`<blockquote type="cite">x</blockquote>`)
		if took := time.Since(start); took > 8*time.Second {
			t.Errorf("%s: %v", fmt.Sprintf("%d %.20s", i, body), took)
		} else {
			t.Logf("%d %.30s %v", i, body, took.Round(time.Millisecond))
		}
	}
}
