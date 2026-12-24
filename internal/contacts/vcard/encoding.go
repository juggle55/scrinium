package vcard

import (
	"io"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-message/charset"
)

// decodeQuoted reads quoted-printable text and keeps what is not valid.
func decodeQuoted(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '=' && i+2 < len(s) {
			high, ok1 := hex(s[i+1])
			low, ok2 := hex(s[i+2])
			if ok1 && ok2 {
				b.WriteByte(high<<4 | low)
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return strings.ReplaceAll(b.String(), "\r\n", "\n")
}

func hex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}

// toUTF8 converts a text from the charset it claims to have. Many claim none:
// what is not UTF-8 then comes from an old Windows.
func toUTF8(s, name string) string {
	if utf8.ValidString(s) && (name == "" || strings.EqualFold(name, "UTF-8")) {
		return s
	}
	for _, name := range []string{name, "windows-1252"} {
		if name == "" || strings.EqualFold(name, "UTF-8") {
			continue
		}
		if r, err := charset.Reader(name, strings.NewReader(s)); err == nil {
			if text, err := io.ReadAll(r); err == nil {
				return string(text)
			}
		}
	}
	return s
}
