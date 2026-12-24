package mime

import (
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/mail/rich"
)

// The drafts are written by hand after what these programs store. They are not
// recorded from them.
func TestDraftsOfOtherPrograms(t *testing.T) {
	for _, c := range []struct {
		file, id, subject, text string
		to                      Recipients
		refs                    []string
		rich                    bool
		files                   []string
	}{
		{
			"thunderbird", "3f0c2f0e-7a3b-4b57-9b8e-1c2d3e4f5a6b@example.test", "Grüße",
			"Hallo Bob, das ist ein langer Absatz, den Thunderbird nach etwa 72 Zeichen umbricht, damit andere ihn lesen können.\n\n" +
				"> zitiert und weiter\n>> tiefer\nFrom hier an eingerückt\n\n-- \nAlice",
			Recipients{To: "Bob <bob@example.org>, car", Bcc: "Jörg <joerg@example.org>"},
			[]string{"first@example.org", "second@example.org"}, false, nil,
		},
		{
			"apple-mail", "5A6B7C8D-1111-2222-3333-444455556666@example.test", "Trip", "Hi Bob,\n\nsee you on *Monday*…",
			Recipients{To: "Bob <bob@example.org>"}, nil, true, []string{"photo.png"},
		},
		{
			"outlook", "000001dc62a5$1f2e3d40$5d8ab7c0$@example.test", "Offer", "Dear Bob,\n \nthe offer is *attached*.",
			Recipients{To: "'Bob' <bob@example.org>"}, nil, true, []string{"offer.pdf"},
		},
		{
			"gmail", "CAExampleExampleExample0123456789+abc@mail.gmail.com", "Re: Dinner",
			"*Yes*, at eight.\n\nOn Mon, Nov 30, 2026 at 9:00 AM Bob <bob@example.org> wrote:\n> Dinner?",
			Recipients{To: "Bob <bob@example.org>"}, []string{"first@example.org"}, true, nil,
		},
	} {
		t.Run(c.file, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/drafts/" + c.file + ".eml")
			if err != nil {
				t.Fatal(err)
			}
			d, err := ReadDraft(raw)
			if err != nil {
				t.Fatal(err)
			}
			text := d.Text
			if d.Rich != nil {
				text = d.Rich.Text()
			}
			if text != c.text {
				t.Errorf("text = %q\nwant   %q", text, c.text)
			}
			if d.MessageID != c.id || d.Subject != c.subject || d.Typed != c.to || !slices.Equal(d.References, c.refs) || (d.Rich != nil) != c.rich ||
				d.From.Addr != "alice@example.test" || !d.Date.Equal(time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC)) {
				t.Errorf("draft = %+v", d)
			}
			var files []string
			for _, a := range d.Attachments {
				files = append(files, a.Name)
			}
			if !slices.Equal(files, c.files) {
				t.Errorf("files = %q", files)
			}

			// As Scrinium stores it, and back again.
			again, err := d.BuildDraft(d.Typed)
			if err != nil {
				t.Fatal(err)
			}
			b, err := ReadDraft(again)
			if err != nil || b.Typed != d.Typed || b.Text != d.Text && d.Rich == nil || (b.Rich == nil) != (d.Rich == nil) || len(b.Attachments) != len(d.Attachments) ||
				b.MessageID != d.MessageID || b.InReplyTo != d.InReplyTo {
				t.Errorf("after storing it: %+v, %v", b, err)
			}
			if d.Rich != nil && b.Rich != nil && b.Rich.Text() != d.Rich.Text() {
				t.Errorf("formatted text = %q, want %q", b.Rich.Text(), d.Rich.Text())
			}
		})
	}
}

func TestDraftKeepsWhatIsTyped(t *testing.T) {
	doc := rich.FromText("Hello\n\n")
	for _, r := range []Recipients{
		{To: "bob", Cc: "Jörg, <", Bcc: "x@y"},
		{To: "Bob <bob@x.test>, car"},
		{To: "a@x.test\r\nBcc: injected@x.test"},
		{},
	} {
		raw, err := Outgoing{MessageID: "a@b", Date: time.Now(), From: Address{Addr: "a@x.test"}, Text: "x\n\n", Rich: &doc}.BuildDraft(r)
		if err != nil {
			t.Fatal(err)
		}
		d, err := ReadDraft(raw)
		if r.To == "a@x.test\r\nBcc: injected@x.test" {
			r = Recipients{To: "a@x.test Bcc: injected@x.test"} // still one line
		}
		if err != nil || d.Typed != r || d.Text != "x\n\n" {
			t.Errorf("%+v became %+v %q, %v", r, d.Typed, d.Text, err)
		}
	}
}

func TestDraftsThatAreNotWhole(t *testing.T) {
	for _, raw := range []string{
		"Content-Type: multipart/encrypted; boundary=b\n\n--b\n\nx\n--b--\n",
		"Content-Type: application/pkcs7-mime; smime-type=enveloped-data\n\nxxxx",
		"Content-Type: multipart/mixed; boundary=b\n\n--b\n\ncut off",
	} {
		if _, err := ReadDraft([]byte(raw)); !errors.Is(err, ErrNotWhole) {
			t.Errorf("%q: %v", raw, err)
		}
	}
}
