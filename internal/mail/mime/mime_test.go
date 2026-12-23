package mime

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden files; check the diff afterwards")

// sample reads a test message. The files have LF line ends to be readable.
func sample(t testing.TB, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name+".eml"))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
}

func TestGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.eml")
	if len(files) < 9 {
		t.Fatalf("found only %d samples", len(files))
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".eml")
		t.Run(name, func(t *testing.T) {
			m := Parse(sample(t, name))
			var got strings.Builder
			fmt.Fprintf(&got, "subject: %s\nfrom: %s\nto: %s\ncc: %s\ndate: %s\nincomplete: %v\nsnippet: %s\n",
				m.Subject, show(m.From), show(m.To), show(m.Cc), m.Date.UTC().Format(time.RFC3339), m.Incomplete, m.Snippet())
			for i, u := range m.RemoteImages {
				fmt.Fprintf(&got, "remote %d: %s\n", i, u)
			}
			for _, p := range m.Parts {
				typ, image := TypeOf(p.Data)
				fmt.Fprintf(&got, "part %s: name=%q type=%s served=%s image=%v inline=%v data=%.40q\n", p.ID, p.Name, p.Type, typ, image, p.Inline, p.Data)
			}
			fmt.Fprintf(&got, "\n--- text ---\n%s\n\n--- html ---\n%s\n", m.Text, m.HTML)

			golden := filepath.Join("testdata", name+".golden")
			if *update {
				if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got.String() != string(want) {
				t.Errorf("differs from %s, run with -update and check the diff. Got:\n%s", golden, got.String())
			}
		})
	}
}

func show(list []Address) string {
	b, _ := json.Marshal(list)
	return string(b)
}

func TestHostileHTML(t *testing.T) {
	m := Parse(sample(t, "xss"))
	if !strings.Contains(m.HTML, "visible text") || !strings.Contains(m.HTML, `href="https://ok.example/path"`) {
		t.Errorf("harmless content is gone:\n%s", m.HTML)
	}
	quoted := regexp.MustCompile(`"[^"]*"`)
	// Look at tags only: the text may mention anything.
	for _, tag := range regexp.MustCompile(`<[^>]*>`).FindAllString(m.HTML, -1) {
		lower := strings.ToLower(tag)
		names := quoted.ReplaceAllString(lower, `""`) // without the values, which are only text
		if regexp.MustCompile(`^</?(script|style|iframe|object|embed|form|input|button|svg|math|base|meta|link|video|audio)\b`).MatchString(lower) {
			t.Errorf("forbidden element: %s", tag)
		}
		if regexp.MustCompile(`\s(on\w+|srcset|background|poster|ping|action|formaction|srcdoc|lowsrc)=`).MatchString(names) {
			t.Errorf("forbidden attribute: %s", tag)
		}
		for _, bad := range []string{"evil.example", "tracker.example", "javascript:", "url(", `\`, "expression", "data:"} {
			if strings.Contains(lower, bad) {
				t.Errorf("%q in %s", bad, tag)
			}
		}
	}
	if len(m.RemoteImages) != 2 {
		t.Errorf("remote images = %q", m.RemoteImages)
	}
}

func TestLimits(t *testing.T) {
	deep := "x"
	for i := range 50 {
		deep = fmt.Sprintf("Content-Type: multipart/mixed; boundary=b%d\r\n\r\n--b%d\r\n%s\r\n--b%d--\r\n", i, i, deep, i)
	}
	if m := Parse([]byte(deep)); !m.Incomplete {
		t.Error("deep nesting is not limited")
	}
	many := "Content-Type: multipart/mixed; boundary=b\r\n\r\n" +
		strings.Repeat("--b\r\nContent-Type: image/png\r\n\r\nx\r\n", 5000) + "--b--\r\n"
	if m := Parse([]byte(many)); !m.Incomplete || len(m.Parts) > maxParts {
		t.Errorf("%d parts, incomplete=%v", len(m.Parts), m.Incomplete)
	}
	if m := Parse([]byte("\r\n" + strings.Repeat("ä", maxText))); !m.Incomplete || len(m.Text) > maxText+3 {
		t.Errorf("%d bytes of text, incomplete=%v", len(m.Text), m.Incomplete)
	}
}

// go test -fuzz=FuzzParse ./internal/mail/mime
func FuzzParse(f *testing.F) {
	files, _ := filepath.Glob("testdata/*.eml")
	for _, file := range files {
		f.Add(sample(f, strings.TrimSuffix(filepath.Base(file), ".eml")))
	}
	tag := regexp.MustCompile(`(?i)<(script|style|iframe|object|embed|form|svg|base|meta|link)\b|<[^>]*(\ssrc="(https?|cid):)`)
	f.Fuzz(func(t *testing.T, raw []byte) {
		m := Parse(raw)
		if bad := tag.FindString(m.HTML); bad != "" {
			t.Errorf("found %q in %q", bad, m.HTML)
		}
		m.Snippet()
	})
}
