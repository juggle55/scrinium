package contentline

import (
	"strings"
	"testing"
)

func TestFold(t *testing.T) {
	for _, s := range []string{"", strings.Repeat("a", 75), strings.Repeat("a", 76), strings.Repeat("ü", 200), "a" + strings.Repeat("ü", 200), strings.Repeat("🧀", 100)} {
		folded := fold(s)
		if strings.ReplaceAll(folded, "\r\n ", "") != s {
			t.Errorf("%.20q changed", s)
		}
		for l := range strings.SplitSeq(folded, "\r\n") {
			if len(l) > 75 || strings.ToValidUTF8(l, "") != l {
				t.Errorf("bad line %q", l)
			}
		}
	}
}

// A vCard keeps its groups, bare parameters and other ways to break lines.
func TestCard(t *testing.T) {
	text := strings.Join([]string{"BEGIN:VCARD", "VERSION:2.1", "item1.TEL;CELL;TYPE=pref:1", "item1.X-ABLabel:Boat",
		"NOTE;ENCODING=QUOTED-PRINTABLE:a=", "b=C3=", "=A4", "X;Y=\"a;b\":", " folded", "END:VCARD", ""}, "\r\n")
	c, err := Read(text, Card)
	if err != nil {
		t.Fatal(err)
	}
	if c.String() != text {
		t.Errorf("changed to\n%s", c)
	}
	tel := c.Parts[1]
	if tel.Group != "item1" || tel.Prop.Name != "TEL" || tel.Prop.Params.Get("") != "CELL" || tel.Prop.Params.Get("TYPE") != "pref" {
		t.Errorf("%+v %+v", tel, tel.Prop)
	}
	if note := c.Value("NOTE"); note != "ab=C3=A4" {
		t.Errorf("note %q", note)
	}
	if x := c.Get("X"); x.Value != "folded" || x.Params.Get("Y") != "a;b" {
		t.Errorf("%+v", x)
	}
	c.Set(TextProp("TEL", "2;3"))
	if !strings.Contains(c.String(), "\r\nitem1.TEL:2\\;3\r\n") {
		t.Errorf("the group is lost:\n%s", c)
	}
	// A calendar has neither groups nor bare parameters.
	c, err = Read("BEGIN:VCALENDAR\nitem1.A:1\nB;C:2\nEND:VCALENDAR", "VCALENDAR")
	if err != nil || c.Parts[0].Prop.Name != "ITEM1.A" || c.Parts[1].Prop != nil {
		t.Errorf("%+v %v", c, err)
	}
	if _, err := Read("BEGIN:VCARD\nA:1", Card); err == nil {
		t.Error("an incomplete card is accepted")
	}
}
