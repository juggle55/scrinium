package quote

import (
	"strings"
	"testing"
)

func TestLine(t *testing.T) {
	for in, want := range map[string]string{
		"  Too many\r\n\tconnections ": "Too many connections",
		"a\x00b\u202ec\xff":            "abc",
		"wrong password hunter2":       "",
		strings.Repeat("ä", 301):       strings.Repeat("ä", 300) + "…",
	} {
		if got := Line(in, "", "hunter2"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestShorten(t *testing.T) {
	for _, tt := range []struct{ text, cut, shorten string }{
		{"", "", ""}, {"Käse", "Käse", "Käse"}, {"Käsebrot", "Käse", "Käse…"}, {"🧀🧀🧀🧀🧀", "🧀🧀🧀🧀", "🧀🧀🧀🧀…"},
	} {
		if got := Cut(tt.text, 4); got != tt.cut {
			t.Errorf("Cut(%q) = %q", tt.text, got)
		}
		if got := Shorten(tt.text, 4); got != tt.shorten {
			t.Errorf("Shorten(%q) = %q", tt.text, got)
		}
	}
}
