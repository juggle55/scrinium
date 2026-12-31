// Package locale has the languages: every text and every word that belongs to
// one is in web/locales, or in the data directory of whoever runs Scrinium. See
// docs/architecture/languages.md and docs/translating.md.
package locale

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/text/language"

	"github.com/juggle55/scrinium/web"
)

// Source is the language that all others are translated from. It has every text.
const Source = "en"

// Language is one file, or two that were merged.
type Language struct {
	Code string
	// Name is what the language calls itself. Without one, it is not offered, and
	// only its lists for recognising count.
	Name     string
	messages map[string]*Message
	tag      language.Tag
	source   *Language // English, for what is missing; nil in English itself
	content  map[string]any
	json     []byte
	etag     string
	gzipped  func() []byte
}

// Set has all languages.
type Set struct {
	languages map[string]*Language
	builtIn   *Language // English as it comes with Scrinium
	recognize []Recognize
}

// Info is a language that users can choose.
type Info struct {
	Code string `json:"code"`
	Name string `json:"name"` // in the language itself
}

// Codes are what the files are called: "de", "pt-BR", "zh-Hant".
var codes = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

var (
	builtIn = sync.OnceValues(func() (*Set, error) { return read(web.Locales(), "") })
	current atomic.Pointer[Set]
)

// Load reads the languages at the start: those that are built in, and those in
// a directory, which may not exist. Only a mistake in the first is an error. A
// file in the directory that cannot be read is left out, with a warning.
func Load(dir string) error {
	set, err := read(web.Locales(), dir)
	if err != nil {
		return err
	}
	current.Store(set)
	return nil
}

// Current returns the languages in use, which are those that are built in until
// Load was called.
func Current() *Set {
	if set := current.Load(); set != nil {
		return set
	}
	set, err := builtIn()
	if err != nil {
		panic(err) // the tests read every file
	}
	return set
}

// Cached returns a function that builds something from the languages in use, but
// only once for each set of them.
func Cached[T any](build func(*Set) T) func() T {
	type result struct {
		set   *Set
		value T
	}
	var last atomic.Pointer[result]
	return func() T {
		set := Current()
		if r := last.Load(); r != nil && r.set == set {
			return r.value
		}
		r := &result{set, build(set)}
		last.Store(r)
		return r.value
	}
}

func read(files fs.FS, dir string) (*Set, error) {
	content := map[string]map[string]any{}
	names, err := fs.Glob(files, "*.json")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		code := strings.TrimSuffix(name, ".json")
		if !codes.MatchString(code) {
			continue // testdata.json
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		var c map[string]any
		if err := json.Unmarshal(data, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		content[code] = c
	}
	set := &Set{languages: map[string]*Language{}}
	if set.builtIn, err = newLanguage(Source, content[Source], nil); err != nil {
		return nil, err
	}
	for code, c := range content {
		if set.languages[code], err = newLanguage(code, c, set.builtIn); err != nil {
			return nil, err
		}
	}
	if dir != "" {
		set.readDir(dir)
	}
	for _, l := range set.languages {
		if l.Code != Source {
			l.source = set.languages[Source]
		}
		if l.json, err = json.Marshal(l.content); err != nil {
			return nil, err
		}
		l.etag = fmt.Sprintf(`"%x"`, sha256.Sum256(l.json))
		l.gzipped = sync.OnceValue(func() []byte { return zip(l.json) })
	}
	// English first, so that the order is always the same.
	others := slices.DeleteFunc(slices.Sorted(maps.Keys(set.languages)), func(code string) bool { return code == Source })
	for _, code := range append([]string{Source}, others...) {
		r, err := toRecognize(set.languages[code])
		if err != nil {
			return nil, err
		}
		set.recognize = append(set.recognize, r)
	}
	return set, nil
}

// readDir adds the files of whoever runs Scrinium.
func (s *Set) readDir(dir string) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		slog.Warn("cannot look for languages", "dir", dir, "err", err)
	}
	for _, path := range paths {
		if err := s.add(path); err != nil {
			slog.Warn("a file with a language was left out", "file", path, "err", err)
		}
	}
}

func (s *Set) add(path string) error {
	code := strings.TrimSuffix(filepath.Base(path), ".json")
	if !codes.MatchString(code) {
		return errors.New("the name of the file has to be the code of a language, such as fr.json or pt-BR.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var content map[string]any
	if err := json.Unmarshal(data, &content); err != nil {
		return err
	}
	base := map[string]any{}
	if l := s.languages[code]; l != nil {
		base = l.content
	}
	l, err := newLanguage(code, merge(base, content), s.builtIn)
	if err != nil {
		return err
	}
	if _, err := toRecognize(l); err != nil {
		return err
	}
	s.languages[code] = l
	return nil
}

func merge(base, change map[string]any) map[string]any {
	out := maps.Clone(base)
	for key, value := range change {
		a, areBoth := out[key].(map[string]any)
		if b, ok := value.(map[string]any); ok && areBoth {
			value = merge(a, b)
		}
		out[key] = value
	}
	return out
}

// newLanguage reads the content of a file. Its texts have to fit to the English
// ones that are built in, because the code passes the values for those.
func newLanguage(code string, content map[string]any, english *Language) (*Language, error) {
	fail := func(key string, err any) (*Language, error) {
		return nil, fmt.Errorf("%s.json: %s: %v", code, key, err)
	}
	l := &Language{Code: code, messages: map[string]*Message{}, content: content}
	l.tag, _ = language.Parse(code) // otherwise it has the plurals of no language: other
	texts := map[string]string{}
	for area, value := range content {
		switch area {
		case "recognize":
		case "meta":
			meta, _ := value.(map[string]any)
			for key, v := range meta {
				if _, ok := v.(string); !ok {
					return fail("meta."+key, "this has to be a text")
				}
			}
			l.Name, _ = meta["name"].(string)
		default:
			if key := flatten(texts, area, value); key != "" {
				return fail(key, "this has to be a text or an object")
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(texts)) {
		m, err := Parse(texts[key])
		if err != nil {
			return fail(key, err)
		}
		if english != nil {
			original := english.messages[key]
			if original == nil {
				continue // from another version
			}
			if misfit := Misfit(original, m); misfit != "" {
				return fail(key, misfit)
			}
		}
		l.messages[key] = m
	}
	return l, nil
}

// flatten collects the texts by their path, and returns that of a value that is
// none.
func flatten(texts map[string]string, path string, value any) (wrong string) {
	switch v := value.(type) {
	case string:
		texts[path] = v
	case map[string]any:
		for key, inner := range v {
			if wrong := flatten(texts, path+"."+key, inner); wrong != "" {
				return wrong
			}
		}
	default:
		return path
	}
	return ""
}

// In returns a language, or English if there is none with this code.
func In(code string) *Language { return Current().In(code) }

// In returns a language, or English if there is none with this code.
func (s *Set) In(code string) *Language {
	if l := s.languages[code]; l != nil && l.Name != "" {
		return l
	}
	return s.languages[Source]
}

// BuiltIn returns English as it comes with Scrinium, without corrections.
func (s *Set) BuiltIn() *Language { return s.builtIn }

// Known reports whether users can choose a language.
func Known(code string) bool { l := Current().languages[code]; return l != nil && l.Name != "" }

// List returns the languages that users can choose, by name.
func List() []Info {
	list := []Info{}
	for _, l := range Current().languages {
		if l.Name != "" {
			list = append(list, Info{l.Code, l.Name})
		}
	}
	slices.SortFunc(list, func(a, b Info) int { return strings.Compare(a.Name+a.Code, b.Name+b.Code) })
	return list
}

// JSON returns a language for the browser, and what identifies this version.
func (l *Language) JSON() (data []byte, etag string) { return l.json, l.etag }

// Gzip returns the same as JSON, compressed when it is asked for the first time. It is another
// answer to a browser, so it has another etag.
func (l *Language) Gzip() (data []byte, etag string) {
	return l.gzipped(), strings.TrimSuffix(l.etag, `"`) + `-gzip"`
}

func zip(data []byte) []byte {
	var out bytes.Buffer
	w, _ := gzip.NewWriterLevel(&out, gzip.BestCompression) // the level is right
	w.Write(data)                                           //nolint:errcheck // a buffer takes everything
	w.Close()                                               //nolint:errcheck
	return out.Bytes()
}

// Text returns a text in this language, otherwise in English.
func (l *Language) Text(key string, args Args) string {
	if m := l.messages[key]; m != nil {
		if text, err := m.Format(l.tag, args); err == nil {
			return text
		}
	}
	if l.source != nil {
		return l.source.Text(key, args)
	}
	slog.Error("a text is missing", "key", key)
	return key
}

// Message returns the parsed text, or nil if this language does not have it.
func (l *Language) Message(key string) *Message { return l.messages[key] }

// Keys returns the paths of all texts, in order.
func (l *Language) Keys() []string { return slices.Sorted(maps.Keys(l.messages)) }

// Names returns the names of a folder with a purpose in all languages, in lower
// case. The search accepts them all.
func (s *Set) Names(folder string) (names []string) {
	for _, l := range s.languages {
		if m := l.messages["folders."+folder]; m != nil {
			if name, err := m.Format(l.tag, nil); err == nil {
				names = append(names, strings.ToLower(name))
			}
		}
	}
	return names
}
