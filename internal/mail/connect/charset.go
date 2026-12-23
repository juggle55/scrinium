package connect

import (
	"fmt"
	"io"
	"strings"
)

// charsetReader lets subjects and names in the two most common legacy
// charsets be decoded. The standard library handles UTF-8, ASCII and
// ISO-8859-1 itself. Task 04 brings the full set for message bodies.
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	var special map[byte]rune
	switch strings.ToLower(charset) {
	case "windows-1252", "cp1252":
		special = windows1252
	case "iso-8859-15", "latin-9", "latin9":
		special = latin9
	default:
		return nil, fmt.Errorf("unsupported charset %q", charset)
	}
	b, err := io.ReadAll(input)
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	for _, c := range b {
		if r, ok := special[c]; ok {
			out.WriteRune(r)
		} else {
			out.WriteRune(rune(c)) // the same as in Unicode
		}
	}
	return strings.NewReader(out.String()), nil
}

// Where the charsets differ from ISO-8859-1.
var (
	windows1252 = map[byte]rune{
		0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡', 0x88: 'ˆ', 0x89: '‰',
		0x8a: 'Š', 0x8b: '‹', 0x8c: 'Œ', 0x8e: 'Ž', 0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•',
		0x96: '–', 0x97: '—', 0x98: '˜', 0x99: '™', 0x9a: 'š', 0x9b: '›', 0x9c: 'œ', 0x9e: 'ž', 0x9f: 'Ÿ',
	}
	latin9 = map[byte]rune{
		0xa4: '€', 0xa6: 'Š', 0xa8: 'š', 0xb4: 'Ž', 0xb8: 'ž', 0xbc: 'Œ', 0xbd: 'œ', 0xbe: 'Ÿ',
	}
)
