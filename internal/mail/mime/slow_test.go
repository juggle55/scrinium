package mime

import (
	"strings"
	"testing"
	"time"
)

// Strangers choose the input, so nothing may take much longer than its size
// suggests.
func TestHostileInputIsNotSlow(t *testing.T) {
	const size = maxText
	fill := func(s string) string { return strings.Repeat(s, size/len(s)) }
	for name, body := range map[string]string{
		"open tags":      fill("<div>"),
		"angle brackets": fill("<"),
		"attributes":     "<p " + fill("a=b ") + ">",
		"titles":         "<p " + fill("title=x ") + ">",
		"declarations":   `<p style="` + fill("color:red;") + `">`,
		"parentheses":    `<p style="color:` + fill("(") + `">`,
		"css escapes":    `<p style="color:` + fill(`\72 `) + `">`,
		"many styles":    fill(`<p style="color:red">`),
		"images":         fill(`<img src="http://x.example/a">`),
		"other images":   strings.Repeat(`<img src="http://x.example/a">`, 10) + numbered(size/40),
		"entities":       fill("&lt;"),
		"comments":       fill("<!--"),
		"line breaks":    fill("<br>\n"),
		"spaces":         fill(" "),
		"meta":           fill("<meta "),
	} {
		start := time.Now()
		Parse([]byte("Content-Type: text/html\r\n\r\n" + body))
		took := time.Since(start)
		t.Logf("%-15s %v", name, took.Round(time.Millisecond))
		if took > 10*time.Second {
			t.Errorf("%s: took %v", name, took)
		}
	}
	for name, raw := range map[string]string{
		"header lines":    fill("X: y\r\n") + "\r\n",
		"long header":     "Subject: " + fill("=?utf-8?Q?x?= ") + "\r\n\r\n",
		"addresses":       "To: " + fill("a@b.c, ") + "\r\n\r\n",
		"comments in to":  "To: " + fill("(") + "\r\n\r\n",
		"folded":          "Subject: x\r\n" + fill(" y\r\n") + "\r\n",
		"no header":       fill("nonsense\r\n") + "\r\n",
		"boundary lines":  "Content-Type: multipart/mixed; boundary=b\r\n\r\n" + fill("--b\r\n"),
		"type parameters": "Content-Type: text/plain" + fill(";a=b") + "\r\n\r\n",
	} {
		start := time.Now()
		Parse([]byte(raw))
		took := time.Since(start)
		t.Logf("%-15s %v", name, took.Round(time.Millisecond))
		if took > 10*time.Second {
			t.Errorf("%s: took %v", name, took)
		}
	}
	for _, piece := range []string{"<blockquote>", "<div id=appendonsend>", "<blockquote></blockquote>", "<div class=gmail_quote><blockquote>",
		"a:<blockquote type=cite>b</blockquote>", "> a\n\nb:\n", "&", "<"} {
		start := time.Now()
		Preview([]byte(fill(piece)), TextPart{HTML: strings.Contains(piece, "<"), Cut: true})
		took := time.Since(start)
		t.Logf("preview of %-15.15s %v", piece, took.Round(time.Millisecond))
		if took > 10*time.Second {
			t.Errorf("preview of %s: took %v", piece, took)
		}
	}
}

func numbered(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(`<img src="http://x.example/` + strings.Repeat("a", i%50) + `">`)
	}
	return b.String()
}
