package mime

import (
	"slices"
	"strings"
	"testing"
)

func TestQuotingWithoutSignature(t *testing.T) {
	for name, c := range map[string][2]string{
		"end":            {"Hi\n\n-- \nBob\nTel. 1", "Hi\n"},
		"Windows lines":  {"Hi\r\n-- \r\nBob\r\n", "Hi"},
		"none":           {"Hi\n--\nBob", "Hi\n--\nBob"},
		"above a quote":  {"Hi\n\n-- \nBob\n\nOn Monday, Ann wrote:\n> Hello\n> -- \n> Ann", "Hi\n\nOn Monday, Ann wrote:\n> Hello\n> -- \n> Ann"},
		"wrapped intro":  {"Hi\n-- \nBob\n\nOn Monday,\nAnn <a@x.test>\nwrote:\n\n> Hello", "Hi\n\nOn Monday,\nAnn <a@x.test>\nwrote:\n\n> Hello"},
		"no intro":       {"Hi\n-- \nBob\n> Hello", "Hi\n\n> Hello"},
		"below a quote":  {"Ann wrote:\n> Hello\nYes\n-- \nBob", "Ann wrote:\n> Hello\nYes"},
		"only signature": {"\n-- \nBob", "\n-- \nBob"},
		"the last one":   {"a\n-- \nb\n-- \nBob", "a\n-- \nb"},
	} {
		if got := withoutSignature(c[0]); got != c[1] {
			t.Errorf("%s: got %q, want %q", name, got, c[1])
		}
	}
	reply := Reply(&Message{Text: "Hi\n\n-- \nBob"}, false, nil, English)
	if !strings.HasSuffix(reply.Text, "wrote:\n> Hi\n") {
		t.Errorf("reply %q", reply.Text)
	}
	if text := Forward(&Message{Text: "Hi\n\n-- \nBob"}, English).Text; !strings.HasSuffix(text, "Hi\n\n-- \nBob\n") {
		t.Errorf("a forward is complete: %q", text)
	}
}

func TestDeliveredTo(t *testing.T) {
	m := Parse([]byte("Delivered-To: <a@x.test>\r\nX-Original-To: c@x.test\r\nDelivered-To: b@x.test\r\nDelivered-To: nobody\r\n\r\nx"))
	if want := []string{"a@x.test", "b@x.test", "c@x.test"}; !slices.Equal(m.DeliveredTo, want) {
		t.Errorf("got %q, want %q", m.DeliveredTo, want)
	}
}

// Whatever the name is, it stays one name in one header.
func TestSenderNames(t *testing.T) {
	for _, name := range []string{"Alice", "Jörg Müller", `Alice "Al" O'Neil`, "Müller, Jörg", `back\slash`, "a@b.test <c@d.test>", "😀", strings.Repeat("ü ", 50) + "ü", "x\r\nBcc: evil@x.test"} {
		o := Outgoing{MessageID: "a@x.test", From: Address{name, "alice@x.test"}, To: []Address{{"", "bob@x.test"}}, Text: "Hi\n\n-- \nAlice"}
		raw, err := o.Build()
		if err != nil {
			t.Fatal(err)
		}
		back := Parse(raw)
		if want := clean(name); len(back.From) != 1 || back.From[0] != (Address{want, "alice@x.test"}) {
			t.Errorf("%q came back as %+v", name, back.From)
		}
		if strings.Contains(string(raw), "\r\nBcc:") {
			t.Errorf("%q adds a header:\n%s", name, raw)
		}
		if strings.TrimRight(back.Text, "\r\n") != o.Text {
			t.Errorf("text %q", back.Text)
		}
	}
}
