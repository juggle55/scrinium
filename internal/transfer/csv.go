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
	"github.com/juggle55/scrinium/internal/phrase"
)

// The columns of the tables that Google and Outlook write. Outlook translates
// them, so the German ones are here as well. What is not here is named before
// anything is stored.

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

var columnFields = map[string]field{
	"first name": first, "given name": first, "vorname": first,
	"middle name": middle, "additional name": middle, "weitere vornamen": middle, "2. vorname": middle, "zweiter vorname": middle,
	"last name": last, "family name": last, "nachname": last,
	"name prefix": prefix, "title": prefix, "anrede": prefix,
	"name suffix": suffix, "suffix": suffix,
	"nickname": nickname, "spitzname": nickname,
	"name": shownName, "file as": ignored, "display name": shownName, "anzeigename": shownName,
	"organization name": company, "organization 1 - name": company, "company": company, "firma": company,
	"organization department": department, "organization 1 - department": department, "department": department, "abteilung": department,
	"organization title": title, "organization 1 - title": title, "job title": title, "position": title,
	"birthday": birthday, "geburtstag": birthday,
	"notes": note, "notizen": note,
	"labels": ignored, "group membership": ignored, "photo": ignored, "priority": ignored, "priorität": ignored, "private": ignored,
	"privat": ignored, "sensitivity": ignored, "vertraulichkeit": ignored, "gender": ignored, "geschlecht": ignored, "initials": ignored, "initialen": ignored,
	"e-mail type": ignored, "e-mail-typ": ignored, "e-mail 2 type": ignored, "e-mail 3 type": ignored, "e-mail 2: typ": ignored, "e-mail 3: typ": ignored,
	"e-mail display name": ignored, "e-mail 2 display name": ignored, "e-mail 3 display name": ignored,
	"e-mail: angezeigter name": ignored, "e-mail 2: angezeigter name": ignored, "e-mail 3: angezeigter name": ignored,
}

type phoneColumn struct {
	kind vcard.Kind
	text string
}

var columnPhones = map[string]phoneColumn{
	"home phone": {kind: vcard.Home}, "home phone 2": {kind: vcard.Home}, "telefon privat": {kind: vcard.Home}, "telefon (privat)": {kind: vcard.Home}, "telefon (privat 2)": {kind: vcard.Home}, "telefon privat 2": {kind: vcard.Home},
	"business phone": {kind: vcard.Work}, "business phone 2": {kind: vcard.Work}, "telefon geschäftlich": {kind: vcard.Work}, "telefon geschäftlich 2": {kind: vcard.Work}, "telefon (geschäftlich)": {kind: vcard.Work},
	"company main phone": {kind: vcard.Work}, "telefon firma": {kind: vcard.Work},
	"mobile phone": {kind: vcard.Mobile}, "mobiltelefon": {kind: vcard.Mobile}, "mobiltelefon 2": {kind: vcard.Mobile},
	"primary phone": {}, "haupttelefon": {}, "other phone": {}, "weiteres telefon": {}, "car phone": {text: "Car"}, "autotelefon": {text: "Auto"},
	"home fax": {kind: vcard.Fax}, "business fax": {kind: vcard.Fax}, "other fax": {kind: vcard.Fax}, "fax privat": {kind: vcard.Fax}, "fax geschäftlich": {kind: vcard.Fax}, "weiteres fax": {kind: vcard.Fax},
}

var columnMails = map[string]bool{
	"e-mail address": true, "e-mail 2 address": true, "e-mail 3 address": true,
	"e-mail-adresse": true, "e-mail 2: adresse": true, "e-mail 3: adresse": true, "email": true, "e-mail": true,
}

var columnSites = map[string]bool{"web page": true, "personal web page": true, "webseite": true, "website": true}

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

var columnAddresses = map[string]addressColumn{}

func init() {
	for place, names := range map[string][5][]string{
		"home":  {{"home street", "home address", "straße privat"}, {"home city", "ort privat"}, {"home state", "bundesland/kanton privat", "region privat"}, {"home postal code", "postleitzahl privat"}, {"home country/region", "home country", "land/region privat"}},
		"work":  {{"business street", "business address", "straße geschäftlich"}, {"business city", "ort geschäftlich"}, {"business state", "region geschäftlich", "bundesland/kanton geschäftlich"}, {"business postal code", "postleitzahl geschäftlich"}, {"business country/region", "business country", "land/region geschäftlich"}},
		"other": {{"other street", "other address", "weitere straße"}, {"other city", "weiterer ort"}, {"other state", "weitere/r bundesland/kanton"}, {"other postal code", "weitere postleitzahl"}, {"other country/region", "other country", "weitere/s land/region"}},
	} {
		for part, list := range names {
			for _, name := range list {
				columnAddresses[name] = addressColumn{place, part}
			}
		}
	}
}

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
			unknown = append(unknown, cut(c.name, 60))
		}
	}
	return out, unknown, true
}

func toColumn(name string) column {
	c := column{name: contentline.Line(name)}
	key := strings.ToLower(c.name)
	c.field, c.mail, c.site = columnFields[key], columnMails[key], columnSites[key]
	if p, ok := columnPhones[key]; ok {
		c.phone = &p
	}
	if a, ok := columnAddresses[key]; ok {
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
	label := vcard.LabelChange{Text: cut(text, 50)}
	switch strings.ToLower(text) {
	case "home", "privat":
		label = vcard.LabelChange{Kind: vcard.Home}
	case "work", "arbeit", "geschäftlich":
		label = vcard.LabelChange{Kind: vcard.Work}
	case "mobile", "mobil":
		label = vcard.LabelChange{Kind: vcard.Mobile}
	case "other", "sonstige", "sonstiges", "andere":
		label = vcard.LabelChange{}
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
