package contacts

import (
	"strings"
	"unicode"
)

// digitsOf returns the digits of each phone number in a line of its own.
func digitsOf(numbers []string) string {
	out := make([]string, len(numbers))
	for i, n := range numbers {
		out[i] = digits(n)
	}
	return strings.Join(out, "\n")
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII || !unicode.IsDigit(r) {
			return -1
		}
		return r
	}, s)
}
