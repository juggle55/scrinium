package mime

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSubjects(t *testing.T) {
	for in, want := range map[string][2]string{
		"Lunch":           {"Re: Lunch", "Fwd: Lunch"},
		"Re: Lunch":       {"Re: Lunch", "Fwd: Re: Lunch"},
		"RE: AW: Lunch":   {"Re: Lunch", "Fwd: RE: AW: Lunch"},
		"Re[2]:Lunch":     {"Re: Lunch", "Fwd: Re[2]:Lunch"},
		"Fwd: Lunch":      {"Re: Fwd: Lunch", "Fwd: Lunch"},
		"WG: FW: Lunch":   {"Re: WG: FW: Lunch", "Fwd: Lunch"},
		"Regarding: this": {"Re: Regarding: this", "Fwd: Regarding: this"},
		"":                {"Re: ", "Fwd: "},
	} {
		if got := [2]string{ReplySubject(in), ForwardSubject(in)}; got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestParseAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"":                          "",
		"a@x.test":                  "a@x.test",
		" a@x.test ; b@y.test,\n":   "a@x.test, b@y.test",
		"Jörg Müller <j@x.test>":    "Jörg Müller <j@x.test>",
		`"Müller, Jörg" <j@x.test>`: `"Müller, Jörg" <j@x.test>`,
		`"a \"b\", c" <j@x.test>`:   `"a \"b\", c" <j@x.test>`,
		"J. Doe <j@x.test>":         `"J. Doe" <j@x.test>`,
		"a@x.test, A <A@X.test>":    "a@x.test",
		"root@localhost":            "root@localhost",
	} {
		list, err := ParseAddresses(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
		} else if got := FormatAddresses(list); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"bob", "bob@", "Müller, Jörg <j@x.test>", "a@x.test b@x.test", "jörg@x.test", "j@müller.test",
		`"a b"@x.test`, "a@x.test>\r\nRCPT TO:<b@x.test", "<a@x.test", "a@[127.0.0.1]"} {
		if list, err := ParseAddresses(bad); err == nil {
			t.Errorf("%q accepted as %v", bad, list)
		}
	}
}

func TestReplyRecipients(t *testing.T) {
	bob, carol, me, work := Address{"Bob", "bob@x.test"}, Address{"", "carol@x.test"}, Address{"", "Me@x.test"}, Address{"", "work@x.test"}
	own := []string{"me@x.test", "work@x.test"}
	for _, c := range []struct {
		name   string
		m      Message
		all    bool
		to, cc string
	}{
		{"reply", Message{From: []Address{bob}, To: []Address{me, carol}}, false, "Bob <bob@x.test>", ""},
		{"all", Message{From: []Address{bob}, To: []Address{me, carol}, Cc: []Address{work, bob}}, true, "Bob <bob@x.test>", "carol@x.test"},
		{"reply-to", Message{From: []Address{bob}, ReplyTo: []Address{carol}, To: []Address{me}}, true, "carol@x.test", ""},
		{"own message", Message{From: []Address{me}, To: []Address{bob}, Cc: []Address{carol}}, true, "Bob <bob@x.test>", "carol@x.test"},
		{"to myself", Message{From: []Address{me}, To: []Address{me}}, true, "Me@x.test", ""},
		{"no address", Message{From: []Address{{Name: "undisclosed"}}}, true, "", ""},
	} {
		o := Reply(&c.m, c.all, own, English)
		if to, cc := FormatAddresses(o.To), FormatAddresses(o.Cc); to != c.to || cc != c.cc {
			t.Errorf("%s: to %q cc %q", c.name, to, cc)
		}
	}
}

func TestReferences(t *testing.T) {
	ids := func(n int) (out []string) {
		for i := range n {
			out = append(out, fmt.Sprint(i, "@x"))
		}
		return out
	}
	for _, c := range []struct {
		m    Message
		want []string
	}{
		{Message{MessageID: "a@x"}, []string{"a@x"}},
		{Message{MessageID: "c@x", References: []string{"a@x", "b@x"}}, []string{"a@x", "b@x", "c@x"}},
		{Message{MessageID: "b@x", InReplyTo: []string{"a@x"}}, []string{"a@x", "b@x"}},
		{Message{References: []string{"a@x"}}, []string{"a@x"}},
		{Message{MessageID: "z@x", References: ids(50)}, append(append([]string{"0@x"}, ids(50)[32:]...), "z@x")},
	} {
		if o := Reply(&c.m, false, nil, English); !slices.Equal(o.References, c.want) || o.InReplyTo != c.m.MessageID {
			t.Errorf("%+v: %v, in reply to %q", c.m, o.References, o.InReplyTo)
		}
	}
}

func TestBuildGolden(t *testing.T) {
	base := Outgoing{
		MessageID: "id@example.test", Date: time.Date(2026, 12, 23, 18, 0, 0, 0, time.FixedZone("", 3600)),
		From: Address{"", "alice@example.test"}, To: []Address{{"Müller, Jörg", "j@x.test"}, {"", "bob@x.test"}},
	}
	with := func(edit func(*Outgoing)) Outgoing { o := base; edit(&o); return o }
	reply := Reply(Parse(sample(t, "alternative")), true, []string{"alice@example.test"}, English)
	reply.MessageID, reply.Date, reply.From = base.MessageID, base.Date, base.From
	reply.Text = "Answer" + reply.Text
	forward := Forward(Parse(sample(t, "nested")), English)
	forward.MessageID, forward.Date, forward.From, forward.To = base.MessageID, base.Date, base.From, base.To

	boundary := regexp.MustCompile(`[0-9a-f]{60}`)
	for name, o := range map[string]Outgoing{
		"plain": with(func(o *Outgoing) {
			o.Subject, o.Text = "Grüße 😀", "Hällo,\n\n.\nFrom here = there\r\ntrailing \n"+strings.Repeat("long ", 40)
		}),
		"attachments": with(func(o *Outgoing) {
			o.Subject, o.Text = "Files", "See attached"
			o.Cc = []Address{{"Carol", "carol@x.test"}}
			o.Attachments = []Attachment{{"Übersicht 2026.pdf", "application/pdf", []byte("%PDF-1.7")},
				{"mail.eml", "message/rfc822", []byte("Subject: x\r\n\r\n")}, {strings.Repeat("😀", 200) + ".txt", "text/plain", []byte("x")}, {"../a\"b\r\nX-Evil: 1", "text/html; x\r\n", []byte("<p>")}}
		}),
		"injection": with(func(o *Outgoing) { o.Subject = "x\r\nBcc: evil@x.test\r\n\r\nbody" }),
		"reply":     reply,
		"forward":   forward,
	} {
		raw, err := o.Build()
		if err != nil {
			t.Fatal(name, err)
		}
		for line := range bytes.Lines(raw) {
			if len(line) > 1000 || !bytes.HasSuffix(line, []byte("\r\n")) || bytes.ContainsFunc(line, func(r rune) bool { return r > 126 }) {
				t.Errorf("%s: bad line %q", name, line)
			}
		}
		back := Parse(raw)
		if back.Incomplete || len(back.Parts) != len(o.Attachments) || back.MessageID != o.MessageID || !slices.Equal(back.References, o.References) {
			t.Errorf("%s: read back as %+v", name, back)
		}
		if want := strings.ReplaceAll(o.Text, "\r\n", "\n"); strings.TrimRight(back.Text, "\n") != strings.TrimRight(want, "\n") {
			t.Errorf("%s: text %q, want %q", name, back.Text, want)
		}
		got := bytes.ReplaceAll(boundary.ReplaceAll(raw, []byte("BOUNDARY")), []byte("\r\n"), []byte("\n"))
		golden := filepath.Join("testdata", "built-"+name+".golden")
		if *update {
			if err := os.WriteFile(golden, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if want, err := os.ReadFile(golden); err != nil || !bytes.Equal(got, want) {
			t.Errorf("differs from %s (%v), run with -update and check the diff. Got:\n%s", golden, err, got)
		}
	}
}

func TestBccHeader(t *testing.T) {
	if h := BccHeader(nil); h != nil {
		t.Errorf("%q", h)
	}
	if h := string(BccHeader([]Address{{"", "a@x.test"}, {"Jörg", "j@x.test"}})); h != "Bcc: <a@x.test>, =?utf-8?q?J=C3=B6rg?= <j@x.test>\r\n" {
		t.Errorf("%q", h)
	}
}

func TestGermanWording(t *testing.T) {
	m := Message{Subject: "AW: Hallo", Text: "Text", From: []Address{{"Jane", "jane@x.test"}}, To: []Address{{"", "bob@x.test"}},
		Date: time.Date(2026, 12, 3, 18, 5, 0, 0, time.FixedZone("", 3600))}
	reply := Reply(&m, false, nil, German)
	if want := "\n\nAm 03.12.2026 um 18:05 +0100 schrieb Jane <jane@x.test>:\n> Text\n"; reply.Text != want || reply.Subject != "Re: Hallo" {
		t.Errorf("got %q, %q", reply.Subject, reply.Text)
	}
	forward := Forward(&m, German).Text
	if want := "\n\n---------- Weitergeleitete Nachricht ----------\nVon: Jane <jane@x.test>\nDatum: 03.12.2026 18:05 +0100\nBetreff: AW: Hallo\nAn: bob@x.test\n\nText\n"; forward != want {
		t.Errorf("got %q", forward)
	}
}
