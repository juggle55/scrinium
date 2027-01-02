package send

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/rich"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

// picture is about 80 bytes and a bit of its own, with so many bytes behind it.
func picture(t *testing.T, more int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.White})); err != nil {
		t.Fatal(err)
	}
	return append(out.Bytes(), make([]byte, more)...)
}

func (e *env) image(draft int64, more int) int64 {
	e.t.Helper()
	u, err := e.service.AddImage(context.Background(), userID, draft, picture(e.t, more))
	e.must(err)
	return u.ID
}

func withImages(ids ...int64) *rich.Doc {
	d := rich.Doc{{Kind: rich.Paragraph, Spans: []rich.Span{{Text: "Look"}}}}
	for _, id := range ids {
		d = append(d, rich.Block{Kind: rich.Picture, Image: &rich.Image{Upload: id, Alt: "A cat", Size: rich.Medium}})
	}
	return &d
}

func (e *env) write(id int64, doc *rich.Doc) Draft {
	e.t.Helper()
	ctx := context.Background()
	d, err := e.service.Draft(ctx, userID, id)
	e.must(err)
	c := d.Content
	if c.Rich = doc; doc == nil {
		c.Text = "plain"
	}
	e.must(e.service.UpdateDraft(ctx, userID, id, c))
	d, err = e.service.Draft(ctx, userID, id)
	e.must(err)
	return d
}

func TestImagesInTheText(t *testing.T) {
	e := newEnv(t)
	e.must(e.service.Start())
	ctx := context.Background()
	id := e.draft("bob@x.test")
	cat, gone := e.image(id, 0), e.image(id, 1)
	d := e.write(id, withImages(cat, gone))
	if d.Text != "Look\n[A cat]\n[A cat]" || len(d.Images) != 2 || len(d.Attachments) != 0 || d.Images[0].Name != "image.png" {
		t.Errorf("draft %+v", d)
	}
	if f, err := e.service.File(ctx, userID, cat); err != nil || !bytes.Equal(f.Data, picture(t, 0)) {
		t.Errorf("file %+v %v", f.Name, err)
	}
	if _, err := e.service.File(ctx, 2, cat); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob gets the file: %v", err)
	}

	// One that is removed stays, so that the editor can bring it back.
	if d = e.write(id, withImages(cat)); len(d.Images) != 2 {
		t.Errorf("images %+v", d.Images)
	}
	if d = e.write(id, withImages(cat, gone)); len(d.Rich.Images()) != 2 {
		t.Error("it does not come back")
	}
	e.write(id, withImages(cat))
	_, err := e.service.Queue(ctx, userID, 0, id, When{})
	e.must(err)
	e.wait("sent", empty)
	m := mime.Parse([]byte(e.received[0].data))
	if len(m.Parts) != 1 || !m.Parts[0].Inline || m.Parts[0].Name != "image-1.png" || !bytes.Equal(m.Parts[0].Data, picture(t, 0)) {
		t.Errorf("sent %+v", m.Parts)
	}
	var left int
	e.must(e.db.QueryRow(`SELECT COUNT(*) FROM uploads`).Scan(&left))
	if left != 0 {
		t.Errorf("%d uploads are left", left)
	}
}

// TestImagesOfOthers has a browser name files that are not in this draft. internal/access does
// not see that.
func TestImagesOfOthers(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	mine, other := e.draft("a@x.test"), e.draft("b@x.test")
	cat, elsewhere := e.image(mine, 0), e.image(other, 0)
	_, err := e.db.Exec(`INSERT INTO drafts (id, user_id, created_at, updated_at) VALUES (900, 2, 1767225600000, 1767225600000)`)
	e.must(err)
	bobs, err := e.service.AddImage(ctx, 2, 900, picture(t, 0))
	e.must(err)
	file, err := e.service.AddUpload(ctx, userID, mine, mime.Attachment{Name: "a.png", Data: picture(t, 0)})
	e.must(err)
	d := e.write(mine, withImages(elsewhere, bobs.ID, 12345, file.ID, cat))
	if got := d.Rich.Images(); len(got) != 1 || got[0].Upload != cat || strings.Contains(d.Text, "]\n[") {
		t.Errorf("images %+v, text %q", got, d.Text)
	}
	if _, err := e.service.AddImage(ctx, userID, 900, picture(t, 0)); !errors.Is(err, ErrNotFound) {
		t.Errorf("into a draft of bob: %v", err)
	}
	var wrong *invalid.Error
	if _, err := e.service.AddImage(ctx, userID, mine, []byte("<svg></svg>")); !errors.As(err, &wrong) {
		t.Errorf("an SVG: %v", err)
	}
	created, err := e.service.CreateDraft(ctx, userID, e.sender, mime.Outgoing{Text: "x", Rich: withImages(cat)})
	if err != nil || len(created.Rich.Images()) != 0 {
		t.Errorf("a new draft has %+v, %v", created.Rich, err)
	}
}

// The limit is 1000 bytes here.
func TestImagesAndTheLimit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	id := e.draft("bob@x.test")
	first := e.image(id, 600)
	e.write(id, withImages(first))
	if _, err := e.service.AddImage(ctx, userID, id, picture(t, 600)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("both are in the text: %v", err)
	}
	e.write(id, withImages()) // the first one is removed
	second := e.image(id, 600)
	e.write(id, withImages(second))
	if _, err := e.service.AddUpload(ctx, userID, id, mime.Attachment{Name: "a", Data: make([]byte, 600)}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a file next to it: %v", err)
	}
	e.write(id, withImages())
	if _, err := e.service.AddImage(ctx, userID, id, picture(t, 600)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("what was removed does not fill the disk: %v", err)
	}
	e.write(id, withImages(first, second)) // both are back
	if _, err := e.service.Queue(ctx, userID, 0, id, When{}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("sending both: %v", err)
	}
}

func TestImagesWithoutFormatting(t *testing.T) {
	e := newEnv(t)
	id := e.draft("bob@x.test")
	cat, gone := e.image(id, 0), e.image(id, 0)
	e.write(id, withImages(cat, gone))
	e.write(id, withImages(cat))
	d := e.write(id, nil)
	if len(d.Attachments) != 1 || d.Attachments[0].ID != cat || len(d.Images) != 1 || d.Images[0].ID != gone {
		t.Errorf("attachments %+v, images %+v", d.Attachments, d.Images)
	}
}

// TestDraftWithImagesThereAndBack goes on with a draft that Scrinium has stored on a mail server.
func TestDraftWithImagesThereAndBack(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	doc := withImages(7, 8, 7)
	*doc = append(*doc, rich.Block{Kind: rich.Paragraph, Spans: []rich.Span{{Text: "Bye"}}})
	raw, err := mime.Outgoing{MessageID: "x@x.test", From: mime.Address{Addr: "alice@example.test"}, Text: doc.Text(), Rich: doc,
		Images:      []mime.InlineImage{{Upload: 7, Type: "image/png", Width: 3000, Data: picture(t, 0)}, {Upload: 8, Type: "image/png", Width: 3000, Data: picture(t, 1)}},
		Attachments: []mime.Attachment{{Name: "a.txt", Data: []byte("a")}}}.BuildDraft(mime.Recipients{To: "bob@x.test"})
	e.must(err)
	d, err := e.service.Continue(ctx, userID, e.account, mailsync.DraftPlace{Mailbox: "Drafts", UIDValidity: 1, UID: 1}, func() (Loaded, error) { return Loaded{Raw: raw}, nil })
	e.must(err)
	images := d.Rich.Images()
	if d.Text != doc.Text() || len(images) != 3 || len(d.Images) != 2 || images[0].Upload != d.Images[0].ID || images[2].Upload != images[0].Upload || images[1].Upload != d.Images[1].ID ||
		images[0].Size != rich.Medium || images[0].Alt != "A cat" || len(d.Attachments) != 1 {
		t.Errorf("draft %+v, images %+v", d, d.Images)
	}
}
