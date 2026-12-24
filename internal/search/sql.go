package search

import (
	"slices"
	"strings"
	"unicode"
)

// The indexes are FTS5 tables with trigrams: they find parts of words from
// three characters on, without regard to case and accents.

// Indexed reports whether an index can find a text: it needs three characters,
// and drops accents that are characters of their own.
func Indexed(text string) bool {
	n := 0
	for _, r := range text {
		if !unicode.Is(unicode.Mn, r) {
			n++
		}
	}
	return n >= 3
}

// Term writes a text in the language of FTS5. Inside quotes, nothing has a
// special meaning.
func Term(text string) string { return `"` + strings.ReplaceAll(text, `"`, `""`) + `"` }

// Patterns returns what LIKE ... ESCAPE '\' has to look for to find a text
// anywhere. LIKE only ignores the case of ASCII letters, so other ones are
// tried both ways.
func Patterns(text string) []string {
	out := []string{contains(text)}
	for _, p := range []string{strings.ToLower(text), strings.ToUpper(text)} {
		if strings.ContainsFunc(p, func(r rune) bool { return r > unicode.MaxASCII }) && !slices.Contains(out, contains(p)) {
			out = append(out, contains(p))
		}
	}
	return out
}

var likeEscapes = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func contains(text string) string { return "%" + likeEscapes.Replace(text) + "%" }

// Find returns the condition that an index has a text in one of its columns.
// row is the row id of what is searched. Short texts need an index that keeps
// its texts.
func Find(index, row, text string, columns ...string) (sql string, args []any) {
	if Indexed(text) {
		return row + " IN (SELECT rowid FROM " + index + " WHERE " + index + " MATCH ?)", []any{"{" + strings.Join(columns, " ") + "} : " + Term(text)}
	}
	var parts []string
	for _, column := range columns {
		for _, p := range Patterns(text) {
			parts, args = append(parts, column+` LIKE ? ESCAPE '\'`), append(args, p)
		}
	}
	return row + " IN (SELECT rowid FROM " + index + " WHERE " + strings.Join(parts, " OR ") + ")", args
}
