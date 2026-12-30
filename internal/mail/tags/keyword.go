package tags

import (
	"encoding/base64"
	"strings"
	"unicode/utf16"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

// maxKeyword is in bytes. Some servers keep no longer ones.
const maxKeyword = 100

// KeywordOf makes the IMAP keyword for the name of a tag, in the same way as Thunderbird, so that a tag with the same
// name is the same one there: modified UTF-7 (RFC 3501, 5.1.3), in small letters, and "_" for what a keyword cannot have.
func KeywordOf(name string) string {
	var out strings.Builder
	var wide []rune
	flush := func() {
		if len(wide) == 0 {
			return
		}
		var bytes []byte
		for _, u := range utf16.Encode(wide) {
			bytes = append(bytes, byte(u>>8), byte(u))
		}
		out.WriteString("&" + strings.ReplaceAll(base64.RawStdEncoding.EncodeToString(bytes), "/", ",") + "-")
		wide = nil
	}
	for _, r := range name {
		switch {
		case r < ' ' || r > '~':
			wide = append(wide, r)
			continue
		case r == '&':
			flush()
			out.WriteString("&-")
			continue
		}
		flush()
		if strings.ContainsRune(` ()/{%*<>"\]`, r) {
			r = '_'
		}
		out.WriteRune(r)
	}
	flush()
	k := strings.ToLower(out.String())
	if !cache.CanBeTag(k) {
		k = "tag_" + strings.TrimPrefix(k, "$") // a name such as "Junk" means something else to mail programs
	}
	return k
}

// Valid reports whether a keyword can be sent to a server as it is, and belongs to a tag.
func Valid(keyword string) bool {
	return cache.CanBeTag(keyword) && len(keyword) <= maxKeyword && keyword == strings.ToLower(keyword) &&
		!strings.ContainsFunc(keyword, func(r rune) bool { return r <= ' ' || r > '~' || strings.ContainsRune(`(){%*"\]`, r) })
}
