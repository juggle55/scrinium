package vcard

import (
	"strings"
	"testing"
)

func TestReadFile(t *testing.T) {
	file := strings.Join([]string{
		"BEGIN:VCARD\r\nVERSION:3.0\r\nUID:a\r\nFN:Ann\r\nN:;Ann;;;\r\nitem1.TEL:1\r\nitem1.X-ABLabel:Boat\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\r\nVERSION:2.1\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:M=C3=BCller;J=C3=B6rg\r\nTEL;CELL:0171 1234567\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\nVERSION:3.0\nFN:\nN:;;;;\nTEL:0301234567\nEND:VCARD\n",
		"BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Lost\r\n",
		"BEGIN:VCARD\r\nVERSION:3.0\r\nFN:\r\nNOTE:nobody\r\nEND:VCARD\r\n",
		"begin:vcard\r\nVERSION:4.0\r\nUID:g\r\nKIND:group\r\nFN:Friends\r\nMEMBER:urn:uuid:a\r\nend:vcard\r\n",
		"BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Damaged\r\nno property\r\nEND:VCARD\r\n",
	}, "")
	c := ReadFile(file)
	var titles, problems []string
	for _, e := range c.Entries {
		titles = append(titles, e.Title)
	}
	for _, p := range c.Problems {
		problems = append(problems, p.Title)
	}
	if got := strings.Join(titles, ","); got != "Ann,Jörg Müller,0301234567,Friends" {
		t.Errorf("entries %s", got)
	}
	if got := strings.Join(problems, ","); got != "Lost,,Damaged" {
		t.Errorf("problems %s", got)
	}
	if got := c.Entries[0].Text; !strings.Contains(got, "item1.X-ABLabel:Boat") {
		t.Error(got)
	}
	jorg := c.Entries[1]
	if !jorg.Invented || !strings.Contains(jorg.Text, "VERSION:3.0") || !strings.Contains(jorg.Text, "FN:Jörg Müller") || !strings.Contains(jorg.Text, "UID:"+jorg.UID) {
		t.Error(jorg.Text)
	}
	if again := ReadFile(file).Entries[1]; again.UID != jorg.UID {
		t.Error("another UID for the same contact")
	}
}

func TestTraits(t *testing.T) {
	a := Traits(card("FN:Ann Lee", "N:Lee;Ann;;;", "TEL:+49 30 1234567", "EMAIL:Ann@example.org"))
	b := Traits(card("FN:Lee, Ann", "N:lee;ann;;;", "TEL:030/1234567"))
	if len(a) != 2 || len(b) != 1 || a[1] != b[0] {
		t.Errorf("%q %q", a, b)
	}
}

func FuzzReadFile(f *testing.F) {
	f.Add("BEGIN:VCARD\r\nVERSION:2.1\r\nN;QUOTED-PRINTABLE:M=\r\n=C3;x\r\nAGENT:\r\nBEGIN:VCARD\r\nEND:VCARD\r\nEND:VCARD\r\n")
	f.Add("BEGIN:VCARD\nVERSION:2.1\nN;0\"0:0\nEND:VCARD\n")
	f.Add("BEGIN:VCARD\nFN:a\nTEL;TYPE=\"a,b\":1\nEND:VCARD\nBEGIN:VCARD\n")
	f.Fuzz(func(t *testing.T, data string) {
		for _, e := range ReadFile(data).Entries {
			again := ReadFile(ForFile(e.Text)).Entries
			if len(again) != 1 {
				t.Fatalf("%q became %d", e.Text, len(again))
			}
			if again[0].Print != e.Print {
				t.Fatalf("%q is another one after an export", e.Text)
			}
		}
	})
}
