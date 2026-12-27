// Package quote prepares what other servers say for showing it to the user.
package quote

import (
	"strings"
	"unicode"
)

const maxLength = 300

// Line returns text as one short line without control characters. It is empty
// if the text repeats one of the secrets.
func Line(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret != "" && strings.Contains(text, secret) {
			return ""
		}
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	text = strings.Join(strings.Fields(text), " ")
	return Shorten(text, maxLength)
}

// Shorten cuts a text that has more letters than that, and shows that something is missing.
func Shorten(text string, length int) string {
	if short := Cut(text, length); short != text {
		return short + "…"
	}
	return text
}

// Cut is Shorten for what is stored: nothing shows that there was more.
func Cut(text string, length int) string {
	n := 0
	for i := range text {
		if n == length {
			return text[:i]
		}
		n++
	}
	return text
}
