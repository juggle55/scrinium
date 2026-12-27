package transfer

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
)

// The columns of the tables that Google and Outlook write. Outlook translates
// them, so their names are in web/locales, under "recognize". What is not there is
// named before anything is stored.

type field int

const (
	first field = iota + 1
	middle
	last
	prefix
	suffix
	nickname
	shownName
	company
	department
	title
	birthday
	note
	ignored // says nothing about a contact
)

type phoneColumn struct {
	kind vcard.Kind
	text string
}

// addressColumn is a part of a postal address. Those with the same place belong
// together.
type addressColumn struct {
	place string
	part  int
}

const (
	street = iota
	city
	region
	code
	country
)

// columnNames are the names in all languages, in lower case.
type columnNames struct {
	fields       map[string]field
	phones       map[string]phoneColumn
	mails, sites map[string]bool
	addresses    map[string]addressColumn
	labels       map[string]vcard.Kind // what Google calls the kind of an entry
}

var knownColumns = locale.Cached(func(set *locale.Set) columnNames {
	c := columnNames{map[string]field{}, map[string]phoneColumn{}, map[string]bool{}, map[string]bool{}, map[string]addressColumn{}, map[string]vcard.Kind{}}
	for _, r := range set.Recognize() {
		names := func(meaning string) (list []string) {
			for _, name := range r.Contacts[meaning] {
				list = append(list, strings.ToLower(name))
			}
			return list
		}
		for meaning, f := range map[string]field{"firstName": first, "middleName": middle, "lastName": last, "prefix": prefix, "suffix": suffix, "nickname": nickname, "shownName": shownName,
			"company": company, "department": department, "jobTitle": title, "birthday": birthday, "note": note, "ignored": ignored} {
			for _, name := range names(meaning) {
				c.fields[name] = f
			}
		}
		phones := map[string]phoneColumn{"homePhone": {kind: vcard.Home}, "workPhone": {kind: vcard.Work}, "mobilePhone": {kind: vcard.Mobile}, "fax": {kind: vcard.Fax}, "otherPhone": {}, "carPhone": {}}
		if label := r.Contacts["carPhoneLabel"]; len(label) > 0 {
			phones["carPhone"] = phoneColumn{text: label[0]}
		}
		for meaning, phone := range phones {
			for _, name := range names(meaning) {
				c.phones[name] = phone
			}
		}
		for _, name := range names("emails") {
			c.mails[name] = true
		}
		for _, name := range names("websites") {
			c.sites[name] = true
		}
		for _, place := range []string{"home", "work", "other"} {
			for part, meaning := range []string{"Street", "City", "Region", "Code", "Country"} {
				for _, name := range names(place + meaning) {
					c.addresses[name] = addressColumn{place, part}
				}
			}
		}
		for meaning, kind := range map[string]vcard.Kind{"homeLabel": vcard.Home, "workLabel": vcard.Work, "mobileLabel": vcard.Mobile, "otherLabel": vcard.NoKind} {
			for _, name := range names(meaning) {
				c.labels[name] = kind
			}
		}
	}
	return c
})

// numbered are Google's columns, such as "E-mail 2 - Value".
var numbered = regexp.MustCompile(`^(e-mail|phone|address|website) (\d{1,2}) - (type|label|value|formatted|street|city|region|postal code|country|po box|extended address)$`)

// several separates more than one value in one cell of Google.
const several = " ::: "

// column says what to do with a cell.
type column struct {
	name    string
	field   field
	phone   *phoneColumn
	mail    bool
	site    bool
	address *addressColumn
	group   string // "phone 2"
	part    string // "value"
}

func (c column) known() bool {
	return c.field != 0 || c.phone != nil || c.mail || c.site || c.address != nil || c.group != ""
}

// readCSV reads a table of contacts. ok is false if it is something else.
func readCSV(text string, now time.Time) (out contentline.Contents, unknown []string, ok bool) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	firstLine, _, _ := strings.Cut(text, "\n")
	for _, separator := range []rune{';', '\t'} {
		if strings.Count(firstLine, string(separator)) > strings.Count(firstLine, string(r.Comma)) {
			r.Comma = separator
		}
	}
	head, err := r.Read()
	if err != nil {
		return out, nil, false
	}
	t := table{now: now, columns: make([]column, len(head)), used: make([]bool, len(head))}
	known := 0
	for i, name := range head {
		t.columns[i] = toColumn(name)
		if c := t.columns[i]; c.known() && c.field != ignored {
			known++
		}
	}
	if known < 2 {
		return out, nil, false
	}
	type row struct {
		line  int
		cells []string
	}
	var rows []row
	for {
		cells, err := r.Read()
		if err == io.EOF {
			break
		}
		line, _ := r.FieldPos(0)
		if err != nil {
			out.Problems = append(out.Problems, contentline.Problem{Line: line, Reason: phrase.ImportDamaged.Say()})
			break // nobody knows where the next one begins
		}
		rows = append(rows, row{line, cells})
		for i, cell := range cells {
			if i < len(t.columns) && strings.TrimSpace(cell) != "" {
				t.used[i] = true
				if t.columns[i].field == birthday {
					t.dates.look(cell)
				}
			}
		}
	}
	for _, row := range rows {
		card, name, err := t.contact(row.cells)
		if err == nil && card == "" {
			continue // an empty line
		}
		if err == nil {
			// The same way as a contact without a UID in another file.
			if read := vcard.ReadFile(card); len(read.Entries) == 1 {
				out.Entries = append(out.Entries, read.Entries[0])
				continue
			}
		}
		out.Problems = append(out.Problems, contentline.Problem{Title: name, Line: row.line, Reason: reason(err, phrase.ImportEmpty)})
	}
	for i, c := range t.columns {
		if !c.known() && t.used[i] && c.name != "" {
			unknown = append(unknown, quote.Cut(c.name, 60))
		}
	}
	return out, unknown, true
}

func toColumn(name string) column {
	c := column{name: contentline.Line(name)}
	key := strings.ToLower(c.name)
	known := knownColumns()
	c.field, c.mail, c.site = known.fields[key], known.mails[key], known.sites[key]
	if p, ok := known.phones[key]; ok {
		c.phone = &p
	}
	if a, ok := known.addresses[key]; ok {
		c.address = &a
	}
	if m := numbered.FindStringSubmatch(key); m != nil {
		c.group, c.part = m[1]+" "+m[2], m[3]
	}
	return c
}

type table struct {
	now     time.Time
	columns []column
	used    []bool
	dates   dateOrder
}

// contact turns a row into a vCard, without a UID. It is empty for an empty row.
func (t *table) contact(cells []string) (card, name string, err error) {
	texts := map[field]string{}
	groups := map[string]map[string]string{}
	addresses := map[string]*vcard.AddressChange{}
	var order, places []string
	var c vcard.Change
	for i, cell := range cells {
		if i >= len(t.columns) {
			break
		}
		cell = strings.TrimSpace(cell)
		col := t.columns[i]
		switch {
		case cell == "":
		case col.group != "":
			if groups[col.group] == nil {
				groups[col.group] = map[string]string{}
				order = append(order, col.group)
			}
			groups[col.group][col.part] = cell
		case col.phone != nil:
			c.Phones = append(c.Phones, vcard.EntryChange{Value: cell, LabelChange: vcard.LabelChange{Kind: col.phone.kind, Text: col.phone.text}})
		case col.mail:
			c.Emails = append(c.Emails, vcard.EntryChange{Value: cell})
		case col.site:
			c.Websites = append(c.Websites, vcard.EntryChange{Value: cell})
		case col.address != nil:
			a := addresses[col.address.place]
			if a == nil {
				a = &vcard.AddressChange{LabelChange: vcard.LabelChange{Kind: map[string]vcard.Kind{"home": vcard.Home, "work": vcard.Work}[col.address.place]}}
				addresses[col.address.place] = a
				places = append(places, col.address.place)
			}
			*[]*string{&a.Street, &a.City, &a.Region, &a.Code, &a.Country}[col.address.part] = cell
		case col.field != 0 && texts[col.field] == "":
			texts[col.field] = cell
		}
	}
	for _, place := range places {
		c.Addresses = append(c.Addresses, *addresses[place])
	}
	for _, key := range order {
		addGroup(&c, strings.Fields(key)[0], groups[key])
	}

	if d := texts[birthday]; d != "" {
		if date := t.dates.read(d); date != "" {
			c.Birthday = &date
		} else if d != "0/0/00" { // Outlook's way to say none
			// Rather a note than a wrong date.
			texts[note] = strings.TrimSpace(texts[note] + "\n" + t.nameOf(birthday) + ": " + d)
		}
	}
	if texts[shownName] != "" && texts[first]+texts[last]+texts[middle] == "" {
		texts[last] = texts[shownName]
	}
	for field, target := range map[field]**string{first: &c.FirstName, middle: &c.MiddleName, last: &c.LastName, prefix: &c.Prefix, suffix: &c.Suffix, nickname: &c.Nickname,
		company: &c.Organization, department: &c.Department, title: &c.Title, note: &c.Note} {
		if s := texts[field]; s != "" {
			*target = &s
		}
	}
	name = contentline.Line(strings.Join([]string{texts[first], texts[last]}, " "))
	if len(texts) == 0 && len(c.Emails)+len(c.Phones)+len(c.Addresses)+len(c.Websites) == 0 {
		return "", "", nil
	}
	if name == "" && texts[company] == "" && len(c.Emails) == 0 && len(c.Phones) > 0 {
		c.LastName = &c.Phones[0].Value // otherwise nothing could be shown
	}
	card, err = vcard.Create("", c, t.now)
	return card, name, err
}

func (t *table) nameOf(f field) string {
	for _, c := range t.columns {
		if c.field == f {
			return c.name
		}
	}
	return ""
}

// addGroup adds what Google's columns with the same number say.
func addGroup(c *vcard.Change, sort string, cells map[string]string) {
	text := strings.TrimSpace(strings.TrimPrefix(cells["label"]+cells["type"], "* ")) // the star marks the preferred one
	label := vcard.LabelChange{Text: quote.Cut(text, 50)}
	if kind, known := knownColumns().labels[strings.ToLower(text)]; known {
		label = vcard.LabelChange{Kind: kind}
	}
	if sort == "address" {
		if len(cells) == 1 && cells["label"]+cells["type"] != "" {
			return
		}
		a := vcard.AddressChange{Street: cells["street"], City: cells["city"], Region: cells["region"], Code: cells["postal code"], Country: cells["country"], LabelChange: label}
		for _, more := range []string{cells["extended address"], cells["po box"]} {
			if more != "" {
				a.Street = strings.TrimSpace(a.Street + "\n" + more)
			}
		}
		if a.Street+a.City+a.Region+a.Code+a.Country == "" {
			a.Street = cells["formatted"]
		}
		c.Addresses = append(c.Addresses, a)
		return
	}
	if sort != "phone" && label.Kind == vcard.Mobile {
		label = vcard.LabelChange{Text: text}
	}
	for value := range strings.SplitSeq(cells["value"], several) {
		if value = strings.TrimSpace(value); value == "" {
			continue
		}
		list := map[string]*[]vcard.EntryChange{"e-mail": &c.Emails, "phone": &c.Phones, "website": &c.Websites}[sort]
		*list = append(*list, vcard.EntryChange{Value: value, LabelChange: label})
	}
}

// --- dates ---------------------------------------------------------------------------

// dateOrder finds out from all dates of a file whether 3/4/1990 is in March or
// in April.
type dateOrder struct{ dayFirst, monthFirst bool }

var (
	isoDate   = regexp.MustCompile(`^(\d{4}|-)-(\d{2})-(\d{2})$`)
	pointDate = regexp.MustCompile(`^(\d{1,2})\.(\d{1,2})\.(\d{4})$`)
	slashDate = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)
)

func (o *dateOrder) look(s string) {
	if m := slashDate.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		o.dayFirst = o.dayFirst || a > 12
		o.monthFirst = o.monthFirst || b > 12
	}
}

// read returns a date as vcard.Change wants it, or nothing if it is not clear.
func (o dateOrder) read(s string) string {
	if isoDate.MatchString(s) {
		return s
	}
	if m := pointDate.FindStringSubmatch(s); m != nil {
		return date(m[3], m[2], m[1])
	}
	m := slashDate.FindStringSubmatch(s)
	switch {
	case m == nil:
		return ""
	case m[1] == m[2] || o.monthFirst && !o.dayFirst:
		return date(m[3], m[1], m[2])
	case o.dayFirst && !o.monthFirst:
		return date(m[3], m[2], m[1])
	}
	return ""
}

func date(year, month, day string) string {
	t, err := time.Parse("2006-1-2", fmt.Sprintf("%s-%s-%s", year, month, day))
	if err != nil {
		return ""
	}
	return t.Format("2006-01-02")
}
