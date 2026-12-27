package vcard

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"
	"time"
)

func card(lines ...string) string {
	return "BEGIN:VCARD\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VCARD\r\n"
}

func parse(t *testing.T, data string) *Card {
	t.Helper()
	c, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testPhoto() string {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 40))) //nolint:errcheck // a Buffer has no errors
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

// withoutIDs removes what differs between two texts with the same content.
func withoutIDs(c *Card) *Card {
	for _, list := range [][]Entry{c.Emails, c.Phones, c.Websites} {
		for i := range list {
			list[i].ID = ""
		}
	}
	for i := range c.Addresses {
		c.Addresses[i].ID = ""
	}
	return c
}

func folded(s string) string {
	var lines []string
	for len(s) > 70 {
		lines, s = append(lines, s[:70]), s[70:]
	}
	return strings.Join(append(lines, s), "\r\n ")
}

type program struct {
	name, data string
	photo      bool
	want       Card
}

// programs returns contacts after the pattern of those that write them.
func programs(photo string) []program {
	return []program{
		{"Apple", card("VERSION:3.0", "PRODID:-//Apple Inc.//iPhone OS 18.1//EN", "N:Muster;Ada;Maria;Dr.;", "FN:Dr. Ada Maria Muster", "NICKNAME:Adi",
			`ORG:Boote \& Co\, KG;Werft`, "TITLE:Chefin", "EMAIL;type=INTERNET;type=HOME;type=pref:ada@example.org", "item1.EMAIL;type=INTERNET:boot@example.org",
			"item1.X-ABLabel:Hausboot", "TEL;type=CELL;type=VOICE:+49 170 1", "item2.TEL:+49 170 2", "item2.X-ABLabel:_$!<Main>!$_", "TEL;type=HOME;type=FAX:+49 170 3",
			`item3.ADR;type=HOME;type=pref:;;Am Hafen 1\nHinterhaus;Kiel;SH;24103;Deutschland`, "item3.X-ABADR:de", "item4.URL;type=pref:https://example.org/?a=1;b",
			"item4.X-ABLabel:_$!<HomePage>!$_", "BDAY;X-APPLE-OMIT-YEAR=1604:1604-12-10", `NOTE:one\ntwo\; three`,
			"PHOTO;ENCODING=b;TYPE=PNG:"+folded(photo), "UID:apple-1", "REV:2026-01-01T00:00:00Z"), true,
			Card{UID: "apple-1", Name: "Dr. Ada Maria Muster", First: "Ada", Last: "Muster", Middle: "Maria", Prefix: "Dr.", Nickname: "Adi", Organization: `Boote \& Co, KG`, Department: "Werft", Title: "Chefin",
				Emails:    []Entry{{Value: "ada@example.org", Label: Label{Home, "", true}}, {Value: "boot@example.org", Label: Label{"", "Hausboot", false}}},
				Phones:    []Entry{{Value: "+49 170 1", Label: Label{Kind: Mobile}}, {Value: "+49 170 2", Label: Label{Kind: Main}}, {Value: "+49 170 3", Label: Label{Kind: Fax}}},
				Websites:  []Entry{{Value: "https://example.org/?a=1;b", Label: Label{Preferred: true}}},
				Addresses: []Address{{Street: "Am Hafen 1\nHinterhaus", City: "Kiel", Region: "SH", Code: "24103", Country: "Deutschland", Label: Label{Home, "", true}}},
				Birthday:  "--12-10", Note: "one\ntwo; three"}},
		{"Google", card("VERSION:3.0", "FN:Bo Beispiel", "N:Beispiel;Bo;;;", "EMAIL;TYPE=INTERNET:bo@example.org", "EMAIL;TYPE=INTERNET;TYPE=WORK:bo@work.example",
			"TEL;TYPE=CELL:0170 1", "item1.TEL:0170 2", "item1.X-ABLabel:Schiff", "item2.URL:https\\://example.org/bo", "item2.X-ABLabel:_$!<HomePage>!$_",
			"item3.ORG:Firma", "BDAY:19901210", "NOTE:x", "CATEGORIES:myContacts"), false,
			Card{Name: "Bo Beispiel", First: "Bo", Last: "Beispiel", Organization: "Firma",
				Emails:   []Entry{{Value: "bo@example.org", Label: Label{}}, {Value: "bo@work.example", Label: Label{Kind: Work}}},
				Phones:   []Entry{{Value: "0170 1", Label: Label{Kind: Mobile}}, {Value: "0170 2", Label: Label{Text: "Schiff"}}},
				Websites: []Entry{{Value: "https://example.org/bo", Label: Label{}}}, Birthday: "1990-12-10", Note: "x"}},
		{"Outlook 2.1", card("VERSION:2.1", "N;LANGUAGE=de;CHARSET=Windows-1252;QUOTED-PRINTABLE:J=FCrgens;Zo=EB", "FN;ENCODING=QUOTED-PRINTABLE;CHARSET=Windows-1252:Zo=EB J=FCr=", "gens",
			"ORG:Firma;Einkauf", `NOTE:C:\new\; x`, "TEL;WORK;VOICE:0431 1", "TEL;CELL;VOICE:0170 1", "TEL;PREF;HOME:0431 2",
			"ADR;WORK;PREF;ENCODING=QUOTED-PRINTABLE:;;Stra=C3=9Fe 1=0D=0AHof;Kiel;;24103;", "EMAIL;PREF;INTERNET:zoe@example.org",
			"PHOTO;TYPE=PNG;ENCODING=BASE64:", " "+folded(photo), "", "BDAY:19850229", "REV:20260101T000000Z"), true,
			Card{Name: "Zoë Jürgens", First: "Zoë", Last: "Jürgens", Organization: "Firma", Department: "Einkauf", Note: `C:\new; x`,
				Phones:    []Entry{{Value: "0431 2", Label: Label{Home, "", true}}, {Value: "0431 1", Label: Label{Kind: Work}}, {Value: "0170 1", Label: Label{Kind: Mobile}}},
				Emails:    []Entry{{Value: "zoe@example.org", Label: Label{Preferred: true}}},
				Addresses: []Address{{Street: "Straße 1\nHof", City: "Kiel", Region: "", Code: "24103", Country: "", Label: Label{Work, "", true}}}}},
		{"Android 2.1", card("VERSION:2.1", "N;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:=C3=96z;=C3=9Cmit;;;", "FN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:=C3=9Cmit =", "  =C3=96z",
			"TEL;X-Boot:1", "EMAIL;HOME:u@example.org", "PHOTO;ENCODING=BASE64;PNG:"+folded(photo), ""), true,
			Card{Name: "Ümit Öz", First: "Ümit", Last: "Öz", Phones: []Entry{{Value: "1", Label: Label{Text: "Boot"}}}, Emails: []Entry{{Value: "u@example.org", Label: Label{Kind: Home}}}}},
		{"Thunderbird 4.0", card("VERSION:4.0", "UID:urn:uuid:1", "N:Vogel;Kim;;;", "FN:Kim Vogel", "EMAIL;PREF=1;TYPE=work:kim@work.example", "EMAIL:kim@example.org",
			`TEL;VALUE=URI;TYPE="cell,voice":tel:+49-170-1;ext=5`, "TEL;TYPE=pager;VALUE=TEXT:7", "BDAY;VALUE=DATE:--1210", "ORG:Verein", "PHOTO;VALUE=URL:data:image/png;base64,"+photo,
			"ADR;TYPE=home:;;Weg 1,Hof;Kiel;;1;", "X-MOZILLA-HTML;VALUE=BOOLEAN:TRUE"), true,
			Card{UID: "urn:uuid:1", Name: "Kim Vogel", First: "Kim", Last: "Vogel", Organization: "Verein", Birthday: "--12-10",
				Emails:    []Entry{{Value: "kim@work.example", Label: Label{Work, "", true}}, {Value: "kim@example.org", Label: Label{}}},
				Phones:    []Entry{{Value: "+49-170-1", Label: Label{Kind: Mobile}}, {Value: "7", Label: Label{Kind: Pager}}},
				Addresses: []Address{{Street: "Weg 1, Hof", City: "Kiel", Region: "", Code: "1", Country: "", Label: Label{Kind: Home}}}}},
		{"DAVx5", card("VERSION:4.0", "PRODID:DAVx5/4.4 ez-vcard/0.12", "UID:5", "FN:Li Wong", "N:Wong;Li;;;", "group1.TEL:12", "group1.X-ABLABEL:Büro 2", "TEL;TYPE=cell;PREF=2:13",
			"TEL;TYPE=home;PREF=1:14", "PHOTO:data:image/png;base64,"+photo, "BDAY:20000229"), true,
			Card{UID: "5", Name: "Li Wong", First: "Li", Last: "Wong", Birthday: "2000-02-29",
				Phones: []Entry{{Value: "14", Label: Label{Home, "", true}}, {Value: "12", Label: Label{Text: "Büro 2"}}, {Value: "13", Label: Label{Kind: Mobile}}}}},
	}
}

func TestPrograms(t *testing.T) {
	photo := testPhoto()
	for _, tt := range programs(photo) {
		t.Run(tt.name, func(t *testing.T) {
			got := parse(t, tt.data)
			if contentType, data := got.Photo(); got.HasPhoto() != tt.photo || tt.photo && (contentType != "image/png" || base64.StdEncoding.EncodeToString(data) != photo) {
				t.Errorf("photo: %v, %s, %d bytes", got.HasPhoto(), contentType, len(data))
			}
			got.photo = ""
			withoutIDs(got)
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", *got, tt.want)
			}
		})
	}
}

func TestNames(t *testing.T) {
	for _, tt := range []struct{ want, data string }{
		{"Ada", card("FN:Ada", "N:B;C")},
		{"Dr. C D B Jr.", card("FN: ", "N:B;C;D;Dr.;Jr.")},
		{"C B", card("N:B;C")},
		{"Firma", card("N:;;;;", "ORG:Firma", "EMAIL:a@example.org")},
		{"b@example.org", card("EMAIL:a@example.org", "EMAIL;TYPE=pref:b@example.org")},
		{"Adi", card("NICKNAME:Adi")},
		{"5", card("TEL:5")},
		{"", card("NOTE:x")},
		{"A B", card(`FN:A\n` + "\x00\x1b B")},
		{strings.Repeat("ü", maxText), card("FN:" + strings.Repeat("ü", 5000))},
	} {
		if got := parse(t, tt.data).Name; got != tt.want {
			t.Errorf("%.60q: %q, want %q", tt.data, got, tt.want)
		}
	}
}

func TestBirthdays(t *testing.T) {
	for line, want := range map[string]string{
		"BDAY:19901210": "1990-12-10", "BDAY:1990-12-10": "1990-12-10", "BDAY;VALUE=DATE-TIME:1990-12-10T23:30:00-08:00": "1990-12-10",
		"BDAY:1990-12-10 00:00:00": "1990-12-10", "BDAY:--1210": "--12-10", "BDAY:--12-10": "--12-10", "BDAY:--0229": "--02-29",
		"BDAY;X-APPLE-OMIT-YEAR=1604:1604-02-29": "--02-29", "BDAY;X-APPLE-OMIT-YEAR=1604:1990-02-01": "1990-02-01",
		"BDAY;VALUE=text:circa 1800": "", "BDAY:1990-13-01": "", "BDAY:--1301": "", "BDAY:1990": "", "BDAY:": "", "BDAY:---10": "",
	} {
		if got := parse(t, card("FN:x", line)).Birthday; got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}

func TestGroups(t *testing.T) {
	for line, want := range map[string]bool{"KIND:group": true, "X-ADDRESSBOOKSERVER-KIND:Group": true, "KIND:org": false, "KIND:individual": false, "NOTE:group": false} {
		if got := parse(t, card("FN:x", line)).Group; got != want {
			t.Errorf("%s: %v", line, got)
		}
	}
}

func TestPhotos(t *testing.T) {
	encode := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	for name, line := range map[string]string{
		"link": "PHOTO;VALUE=uri:https://example.org/a.png", "link in 2.1": "PHOTO;VALUE=URL:https://example.org/a.png", "nothing": "PHOTO:",
		"SVG": "PHOTO;ENCODING=b;TYPE=JPEG:" + encode(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "HTML": "PHOTO:data:image/jpeg;base64," + encode("<html><script>"),
		"not base64": "PHOTO;ENCODING=b:!!!!", "text": "PHOTO:data:image/png,abc",
	} {
		c := parse(t, card("FN:x", line))
		if contentType, data := c.Photo(); c.HasPhoto() || contentType != "" || data != nil {
			t.Errorf("%s: %s", name, contentType)
		}
	}
}

// Radicale 3.9.4 escapes the address of a photo as if it were a text.
func TestPhotoOfRadicale(t *testing.T) {
	c := parse(t, card("VERSION:4.0", "FN:x", `PHOTO:data:image/png\;base64\,`+testPhoto()))
	if contentType, data := c.Photo(); !c.HasPhoto() || contentType != "image/png" || base64.StdEncoding.EncodeToString(data) != testPhoto() {
		t.Errorf("%s, %d bytes", contentType, len(data))
	}
}

func TestLimits(t *testing.T) {
	start := time.Now()
	c := parse(t, card("FN:x", strings.TrimSuffix(strings.Repeat("EMAIL:a\r\nEMAIL:b@example.org\r\n", 100_000), "\r\n"), "N:"+strings.Repeat(";", 1_000_000),
		"TEL"+strings.Repeat(";X", 500_000)+":1", "NOTE;QUOTED-PRINTABLE:"+strings.Repeat("=\r\n", 500_000), "PHOTO;ENCODING=b:"+strings.Repeat("AAAA\r\n ", 300_000)))
	if len(c.Emails) != 2 || len(c.Phones) != 1 {
		t.Errorf("%d addresses, %d numbers", len(c.Emails), len(c.Phones))
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
	if _, err := Parse(card("FN:x", "NOTE:"+strings.Repeat("x", maxSize))); err != ErrTooLarge {
		t.Error(err)
	}
	for _, data := range []string{"", "BEGIN:VCARD\r\nFN:x", "BEGIN:VCALENDAR\r\nEND:VCALENDAR"} {
		if _, err := Parse(data); err == nil {
			t.Errorf("%q can be read", data)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(card("VERSION:2.1", "TEL;CELL:1", "NOTE;QUOTED-PRINTABLE;CHARSET=ISO-8859-1:=E4=", "=", "AGENT:", "BEGIN:VCARD", "FN:y", "END:VCARD"))
	f.Add(card("VERSION:3.0", "item1.ADR;TYPE=\"a,b\":;;a\\nb,c;d", "item1.X-ABLabel:_$!<Home>!$_", "BDAY;X-APPLE-OMIT-YEAR=1604:1604-01-01"))
	f.Add(card("VERSION:4.0", "TEL;PREF=1:tel:1;ext=2", "PHOTO:data:image/png;base64,iVBORw0KGgo="))
	f.Fuzz(func(t *testing.T, data string) {
		c, err := Parse(data)
		if err != nil {
			return
		}
		if c.HasPhoto() {
			c.Photo()
		}
		texts := []string{c.UID, c.Name, c.First, c.Last, c.Nickname, c.Organization, c.Department, c.Title}
		for _, list := range [][]Entry{c.Emails, c.Phones, c.Websites} {
			for i, e := range list {
				if e.Preferred && i > 0 {
					t.Error("a preferred entry is not the first")
				}
				texts = append(texts, e.Value, e.Text)
			}
		}
		for _, s := range texts {
			if s != strings.ToValidUTF8(s, "") || strings.ContainsAny(s, "\r\n\x00") || len(s) > 4*maxEntry {
				t.Errorf("text %.80q", s)
			}
		}
	})
}
