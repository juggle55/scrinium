package transfer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/invalid"
)

func zipOf(t *testing.T, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		f, err := w.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(files[i+1])) //nolint:errcheck
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func event(uid, title string, extra ...string) string {
	return "BEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260105T090000Z\r\nSUMMARY:" + title + "\r\n" + strings.Join(append(extra, ""), "\r\n") + "END:VEVENT\r\n"
}

func calendarOf(name string, events ...string) string {
	if name != "" {
		name = "X-WR-CALNAME:" + name + "\r\n"
	}
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\n" + name + strings.Join(events, "") + "END:VCALENDAR\r\n"
}

func contact(uid, name string, extra ...string) string {
	if uid != "" {
		uid = "UID:" + uid + "\r\n"
	}
	return "BEGIN:VCARD\r\nVERSION:3.0\r\n" + uid + "FN:" + name + "\r\nN:" + name + ";;;;\r\n" + strings.Join(append(extra, ""), "\r\n") + "END:VCARD\r\n"
}

func describe(sources []source) string {
	var out []string
	for _, s := range sources {
		var titles []string
		for _, e := range s.Entries {
			titles = append(titles, e.Title)
		}
		out = append(out, fmt.Sprintf("%s %s: %s", s.kind.Name, s.Name, strings.Join(titles, ",")))
	}
	return strings.Join(out, " | ")
}

func TestRead(t *testing.T) {
	archive := zipOf(t, "Takeout/Calendar/work.ics", calendarOf("Work", event("a", "A")), "Takeout/readme.html", "BEGIN:VCALENDAR",
		"__MACOSX/._x.ics", "junk", `..\..\evil.ics`, calendarOf("", event("b", "B"), event("c", "C")),
		"p/one.vcf", contact("1", "One"), "p/two.vcf", contact("2", "Two"), "inner.zip", "PK\x03\x04")
	sources, err := read([]Upload{{"all.zip", archive}, {"C:\\files\\more.vcf", []byte("\xef\xbb\xbf" + contact("3", "Three") + contact("4", "Four"))}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := describe(sources); got != "calendar Work: A | calendar evil: B,C | addressbook : One,Two | addressbook more: Three,Four" {
		t.Error(got)
	}
	if sources[0].kind != calendar.Kind || sources[2].kind != contacts.Kind {
		t.Error("wrong kinds")
	}
}

func TestReadLimits(t *testing.T) {
	var many strings.Builder
	many.WriteString("BEGIN:VCALENDAR\r\n")
	for i := range maxEntries + 1 {
		many.WriteString(event(fmt.Sprint(i), "x"))
	}
	bomb := make([]string, 0, 10)
	for i := range 5 {
		bomb = append(bomb, fmt.Sprint(i, ".ics"), strings.Repeat(" ", 50<<20))
	}
	files := make([]string, 0, 2*maxFiles+2)
	for i := range maxFiles + 1 {
		files = append(files, fmt.Sprint(i), "")
	}
	for name, data := range map[string][]byte{
		"nothing": []byte("hello"), "empty": nil, "too many": []byte(many.String()), "bomb": zipOf(t, bomb...), "files": zipOf(t, files...), "half a zip": zipOf(t, "a.ics", calendarOf("", event("a", "A")))[:60],
	} {
		var wrong *invalid.Error
		if _, err := read([]Upload{{name, data}}, time.Now()); !errors.As(err, &wrong) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDecode(t *testing.T) {
	want := "FN:Jörg €"
	var little bytes.Buffer
	little.WriteString("\xff\xfe")
	for _, u := range utf16.Encode([]rune(want)) {
		little.Write([]byte{byte(u), byte(u >> 8)})
	}
	for name, data := range map[string]string{"utf-8": want, "mark": "\xef\xbb\xbf" + want, "utf-16": little.String(), "windows": "FN:J\xf6rg \x80", "control": "FN:J\x0börg\x00 €"} {
		if got := decode([]byte(data)); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := decode([]byte("a\rb")); got != "a\nb" {
		t.Errorf("%q", got)
	}
}

const googleTable = `First Name,Middle Name,Last Name,Birthday,Notes,Photo,Labels,E-mail 1 - Label,E-mail 1 - Value,Phone 1 - Label,Phone 1 - Value,Address 1 - Label,Address 1 - Formatted,Address 1 - Street,Address 1 - City,Address 1 - Postal Code,Address 1 - Country,Organization Name,Custom Field 1 - Value
Ann,,Lee, --12-10,"Two
lines",https://example.org/a.jpg,* myContacts,* Work,ann@example.org ::: a@example.org,Boat,+49 30 1,Home,"x","Street 1",Berlin,10115,DE,,Blue
,,,,,,,,,Mobile,0171 1234567,,,,,,,,
,,,,,,,,,,,,,,,,,,
,,,,,,,,,,,,,,,,,=HYPERLINK("x"),
`

func TestCSV(t *testing.T) {
	c, unknown, ok := readCSV(googleTable, time.Now())
	if !ok || strings.Join(unknown, ",") != "Custom Field 1 - Value" || len(c.Entries) != 3 || len(c.Problems) > 0 {
		t.Fatalf("%v %q %d %v", ok, unknown, len(c.Entries), c.Problems)
	}
	ann, err := vcard.Parse(c.Entries[0].Text)
	if err != nil {
		t.Fatal(err)
	}
	if ann.Name != "Ann Lee" || ann.Birthday != "--12-10" || ann.Note != "Two\nlines" || len(ann.Emails) != 2 || ann.Emails[0].Label.Kind != vcard.Work ||
		ann.Phones[0].Label.Text != "Boat" || ann.Addresses[0].City != "Berlin" || ann.Addresses[0].Label.Kind != vcard.Home {
		t.Errorf("%+v", ann)
	}
	if c.Entries[1].Title != "0171 1234567" || c.Entries[2].Title != `=HYPERLINK("x")` {
		t.Errorf("%q %q", c.Entries[1].Title, c.Entries[2].Title)
	}
	if again, _, _ := readCSV(googleTable, time.Now().Add(time.Hour)); again.Entries[0].UID != c.Entries[0].UID {
		t.Error("another UID for the same row")
	}

	german := "Vorname;Nachname;Mobiltelefon;E-Mail-Adresse;Geburtstag;Ort privat;Fax privat;Lieblingsfarbe\r\nJörg;Müller;0171;j@example.org;10.12.1990;Köln;030;blau\r\n"
	c, unknown, ok = readCSV(german, time.Now())
	jorg, err := vcard.Parse(c.Entries[0].Text)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || jorg.Name != "Jörg Müller" || jorg.Birthday != "1990-12-10" || jorg.Addresses[0].City != "Köln" || jorg.Phones[1].Label.Kind != vcard.Fax || unknown[0] != "Lieblingsfarbe" {
		t.Errorf("%+v %q", jorg, unknown)
	}
	if _, _, ok := readCSV("Date,Amount\n1,2\n", time.Now()); ok {
		t.Error("a table without contacts")
	}
}

func TestDates(t *testing.T) {
	for in, want := range map[string]string{"3/4/1990": "", "3/4/1990 13/1/1990": "1990-04-03", "3/4/1990 1/13/1990": "1990-03-04", "3/4/1990 13/1/1990 1/13/1990": "", "5/5/1990": "1990-05-05", "31.2.1990": "", "x": ""} {
		var o dateOrder
		for d := range strings.FieldsSeq(in) {
			o.look(d)
		}
		if got := o.read(strings.Fields(in)[0]); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
	c, _, _ := readCSV("First Name,Last Name,Birthday\nA,B,3/4/1990\nC,D,0/0/00\n", time.Now())
	a, _ := vcard.Parse(c.Entries[0].Text)
	d, _ := vcard.Parse(c.Entries[1].Text)
	if a.Birthday != "" || a.Note != "Birthday: 3/4/1990" || d.Note != "" {
		t.Errorf("%q %q %q", a.Birthday, a.Note, d.Note)
	}
}

func TestFileName(t *testing.T) {
	used := map[string]bool{}
	for _, c := range [][2]string{{"a/b:c", "a_b_c.ics"}, {"A/B:C", "A_B_C (2).ics"}, {"..", "_.ics"}, {" Ä ", "Ä.ics"}} {
		if got := fileName(c[0], used, ".ics"); got != c[1] {
			t.Errorf("%q: %q", c[0], got)
		}
	}
}
