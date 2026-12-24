package locale

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

// Message is a text in a small part of ICU MessageFormat: {placeholders},
// plural and select. web/src/i18n/message.ts reads the same, and both are
// tested with web/locales/testdata.json.
type Message struct {
	parts []part
	// Args are the names of what has to be passed, with their kinds.
	Args map[string]ArgKind
	// Order has these names as they first appear.
	Order []string
}

// ArgKind is how a message uses an argument.
type ArgKind string

const (
	TextArg   ArgKind = "text"
	SelectArg ArgKind = "select"
	PluralArg ArgKind = "plural" // the only one that has to be a number
)

// Args are the values for a message: strings or ints.
type Args map[string]any

// part is a piece of text, or an argument if it has a name.
type part struct {
	text  string
	name  string
	kind  ArgKind
	cases map[string][]part // by "=1", category or value
}

var (
	argName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	exactCase  = regexp.MustCompile(`^=\d{1,9}$`)
	categories = []string{"zero", "one", "two", "few", "many", "other"}
)

// Parse reads a message.
func Parse(text string) (*Message, error) {
	p := &parser{input: text, args: map[string]ArgKind{}}
	parts, err := p.message("", false)
	if err != nil {
		return nil, err
	}
	return &Message{parts, p.args, p.order}, nil
}

type parser struct {
	input string
	at    int
	args  map[string]ArgKind
	order []string
}

// message reads up to the end, or to the brace that closes a nested one.
// number is the innermost plural, which "#" stands for.
func (p *parser) message(number string, nested bool) (parts []part, err error) {
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			parts = append(parts, part{text: text.String()})
			text.Reset()
		}
	}
	for p.at < len(p.input) {
		c := p.input[p.at]
		p.at++
		switch {
		case c == '\'':
			p.apostrophe(&text, number != "")
		case c == '#' && number != "":
			flush()
			parts = append(parts, part{name: number, kind: TextArg})
		case c == '{':
			flush()
			arg, err := p.argument(number)
			if err != nil {
				return nil, err
			}
			parts = append(parts, arg)
		case c == '}':
			if !nested {
				return nil, errors.New("there is a } without its {")
			}
			flush()
			return parts, nil
		default:
			text.WriteByte(c)
		}
	}
	if nested {
		return nil, errors.New("a { is not closed")
	}
	flush()
	return parts, nil
}

// apostrophe reads what follows one. Two stand for one, and one in front of a
// character with a meaning takes that away, up to the next one.
func (p *parser) apostrophe(text *strings.Builder, inPlural bool) {
	rest := p.input[p.at:]
	switch {
	case strings.HasPrefix(rest, "'"):
		p.at++
		text.WriteByte('\'')
		return
	case rest == "" || !(rest[0] == '{' || rest[0] == '}' || rest[0] == '#' && inPlural):
		text.WriteByte('\'')
		return
	}
	for p.at < len(p.input) {
		c := p.input[p.at]
		p.at++
		if c == '\'' {
			if p.at == len(p.input) || p.input[p.at] != '\'' {
				return
			}
			p.at++
		}
		text.WriteByte(c)
	}
}

func (p *parser) space() {
	for p.at < len(p.input) && strings.IndexByte(" \t\r\n", p.input[p.at]) >= 0 {
		p.at++
	}
}

// word reads up to a space, a comma or a brace.
func (p *parser) word() string {
	p.space()
	start := p.at
	for p.at < len(p.input) && strings.IndexByte(" \t\r\n,{}", p.input[p.at]) < 0 {
		p.at++
	}
	word := p.input[start:p.at]
	p.space()
	return word
}

func (p *parser) take(c byte) bool {
	if p.at < len(p.input) && p.input[p.at] == c {
		p.at++
		return true
	}
	return false
}

// argument reads what follows after a {.
func (p *parser) argument(number string) (part, error) {
	name := p.word()
	if !argName.MatchString(name) {
		return part{}, fmt.Errorf("%q is no name for a placeholder", name)
	}
	if p.take('}') {
		p.use(name, TextArg)
		return part{name: name, kind: TextArg}, nil
	}
	if !p.take(',') {
		return part{}, fmt.Errorf("{%s is not closed", name)
	}
	kind := ArgKind(p.word())
	if kind != PluralArg && kind != SelectArg || !p.take(',') {
		return part{}, fmt.Errorf("{%s} can only be followed by plural or select, and their cases", name)
	}
	p.use(name, kind)
	if kind == PluralArg {
		number = name
	}
	arg := part{name: name, kind: kind, cases: map[string][]part{}}
	for {
		key := p.word()
		if key == "" {
			break
		}
		if kind == PluralArg && !exactCase.MatchString(key) && !slices.Contains(categories, key) {
			return part{}, fmt.Errorf("{%s} has the unknown plural %q", name, key)
		}
		if _, twice := arg.cases[key]; twice {
			return part{}, fmt.Errorf("{%s} has %q twice", name, key)
		}
		if !p.take('{') {
			return part{}, fmt.Errorf("{%s} has no text for %q", name, key)
		}
		var err error
		if arg.cases[key], err = p.message(number, true); err != nil {
			return part{}, err
		}
	}
	if !p.take('}') {
		return part{}, fmt.Errorf("{%s is not closed", name)
	}
	if _, ok := arg.cases["other"]; !ok {
		return part{}, fmt.Errorf("{%s} needs a text for \"other\"", name)
	}
	return arg, nil
}

// use remembers the strictest kind.
func (p *parser) use(name string, kind ArgKind) {
	old := p.args[name]
	if old == "" {
		p.order = append(p.order, name)
	}
	if old == "" || kind == PluralArg || old == TextArg {
		p.args[name] = kind
	}
}

// Format fills in the values. tag is the language, for its plurals.
func (m *Message) Format(tag language.Tag, args Args) (string, error) {
	var out strings.Builder
	if err := format(&out, m.parts, tag, args); err != nil {
		return "", err
	}
	return out.String(), nil
}

func format(out *strings.Builder, parts []part, tag language.Tag, args Args) error {
	for _, p := range parts {
		if p.name == "" {
			out.WriteString(p.text)
			continue
		}
		value, ok := args[p.name]
		if !ok {
			return fmt.Errorf("{%s} has no value", p.name)
		}
		if p.kind == TextArg {
			fmt.Fprint(out, value)
			continue
		}
		key := fmt.Sprint(value)
		if p.kind == PluralArg {
			n, ok := value.(int)
			if !ok {
				return fmt.Errorf("{%s} has to be a number", p.name)
			}
			if key = "=" + strconv.Itoa(n); p.cases[key] == nil {
				key = category(tag, n)
			}
		}
		chosen, ok := p.cases[key]
		if !ok {
			chosen = p.cases["other"]
		}
		if err := format(out, chosen, tag, args); err != nil {
			return err
		}
	}
	return nil
}

func category(tag language.Tag, n int) string {
	if n < 0 {
		n = -n
	}
	return map[plural.Form]string{plural.Zero: "zero", plural.One: "one", plural.Two: "two", plural.Few: "few", plural.Many: "many"}[plural.Cardinal.MatchPlural(tag, n, 0, 0, 0, 0)]
}

// Misfit says why a translation cannot take the place of an English text, or
// nothing. A number may be shown without its plural, but not the other way round.
func Misfit(english, translated *Message) string {
	for _, name := range slices.Sorted(maps.Keys(translated.Args)) {
		kind, known := english.Args[name]
		switch {
		case !known:
			return fmt.Sprintf("{%s} is not in the English text", name)
		case translated.Args[name] == PluralArg && kind != PluralArg:
			return fmt.Sprintf("{%s} is no number in the English text, so it can have no plural", name)
		}
	}
	return ""
}
