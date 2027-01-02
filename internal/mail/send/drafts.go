// Package send keeps drafts and the outbox, and hands messages to the SMTP
// servers. What the user wrote is never lost: it stays here until a server
// accepted it or the user discards it.
package send

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/rich"
	"github.com/juggle55/scrinium/internal/mail/send/queries"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	maxText   = 4 << 20  // bytes of text in a draft
	maxFields = 64 << 10 // bytes of each address field and the subject

	untouchedAge  = 24 * time.Hour     // until drafts nobody typed into are dropped
	supersededAge = 7 * 24 * time.Hour // the same for those with a newer version elsewhere
)

var (
	ErrNotFound = errors.New("not found")
	// ErrTooLarge means that the attachments exceed the limit.
	ErrTooLarge = errors.New("the attachments are too large")
	// ErrBusy means that a message is being sent at this moment.
	ErrBusy = errors.New("the message is being sent right now")
)

// Content is what the user edits. Addresses are kept as typed.
type Content struct {
	AccountID int64  `json:"accountId"` // 0 if the account was deleted; otherwise that of the sender
	SenderID  int64  `json:"senderId"`  // 0 if the address was removed
	To        string `json:"to"`
	Cc        string `json:"cc"`
	Bcc       string `json:"bcc"`
	Subject   string `json:"subject"`
	Text      string `json:"text"`
	// Rich is the formatted text, or null. Then the plain text is made from it.
	Rich *rich.Doc `json:"rich"`
	// Remind is missing if the user does not wait for an answer.
	Remind *Remind `json:"remind,omitempty"`
	// Encrypt and Sign are what happens to it when it is sent. The copy on the mail server is encrypted, too.
	Encrypt bool `json:"encrypt"`
	Sign    bool `json:"sign"`
}

// Remind says when to remind the user of a message that nobody has answered.
type Remind struct {
	// AfterSeconds counts from when the message is really sent.
	AfterSeconds int64 `json:"afterSeconds,omitempty"`
	// At is a time instead (RFC 3339).
	At string `json:"at,omitempty"`
}

// stored checks a choice, and returns it as it is stored.
func (r *Remind) stored() (after int64, at db.MaybeTime, err error) {
	if r == nil {
		return 0, at, nil
	}
	if r.At == "" {
		if r.AfterSeconds < 0 || r.AfterSeconds > int64(invalid.MaxAhead/time.Second) {
			return 0, at, invalid.New(phrase.BadSendTime.Say())
		}
		return r.AfterSeconds, at, nil
	}
	t, err := time.Parse(time.RFC3339, r.At)
	if err != nil || time.Until(t) > invalid.MaxAhead || t.Year() < 2000 {
		return 0, at, invalid.New(phrase.BadSendTime.Say())
	}
	return 0, db.At(t).Some(), nil
}

// Draft is an unfinished message.
type Draft struct {
	ID int64 `json:"id"`
	Content
	Attachments []Upload `json:"attachments"`
	// Images are for the text, also those that were removed from it.
	Images    []Upload `json:"images"`
	UpdatedAt string   `json:"updatedAt"`
	Notice    Notice   `json:"notice"`
	// QuotesSecret means that it quotes something that was encrypted.
	QuotesSecret bool `json:"quotesSecret"`
}

// Notice is something that the user has to know about a draft.
type Notice string

const (
	NoNotice         Notice = ""
	ChangedElsewhere Notice = "changedElsewhere" // this is the version of another program
	ChangedTwice     Notice = "changedTwice"     // here and in another program, both are kept
	NotOnServer      Notice = "notOnServer"      // someone has deleted or sent the copy
	CopyRefused      Notice = "copyRefused"      // the server does not want the copy, or it cannot be encrypted any more
	CopyUnknown      Notice = "copyUnknown"      // the server does not tell where the copy is
)

// Summary is a draft in a list.
type Summary struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"accountId"`
	To        string `json:"to"`
	Subject   string `json:"subject"`
	UpdatedAt string `json:"updatedAt"`
	// MessageID is the message in the Drafts folder of the mail server, if it was
	// written by another program. Then there is no ID.
	MessageID int64  `json:"messageId,omitempty"`
	Notice    Notice `json:"notice"`
	// Replaces is the draft that this one is a newer version of.
	Replaces int64 `json:"replaces,omitempty"`
}

// Upload is a file attached to a draft.
type Upload struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

// CreateDraft stores a new draft, with the signature of the sender above what o
// quotes. It is listed once the user changes it.
func (s *Service) CreateDraft(ctx context.Context, userID, senderID int64, o mime.Outgoing) (Draft, error) {
	return s.createDraft(ctx, userID, senderID, o, "")
}

// CreateUnsubscribing stores a draft that ends a newsletter once it is sent. A program reads
// it, so it is plain text without a signature. list is what mime.Message.List says.
func (s *Service) CreateUnsubscribing(ctx context.Context, userID, senderID int64, m mime.UnsubscribeMail, list string) (Draft, error) {
	return s.createDraft(ctx, userID, senderID, mime.Outgoing{To: []mime.Address{{Addr: m.To}}, Subject: m.Subject, Text: m.Text}, list)
}

func (s *Service) createDraft(ctx context.Context, userID, senderID int64, o mime.Outgoing, unsubscribes string) (d Draft, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteUntouchedDrafts(ctx, queries.DeleteUntouchedDraftsParams{UserID: userID, Before: db.At(time.Now().Add(-untouchedAge))}); err != nil {
			return err
		}
		if err := q.DeleteSupersededDrafts(ctx, queries.DeleteSupersededDraftsParams{UserID: userID, Before: db.At(time.Now().Add(-supersededAge)).Some()}); err != nil {
			return err
		}
		now := db.At(time.Now())
		from, err := getSender(ctx, q, userID, senderID)
		if err != nil {
			return err
		}
		from = from.usable()
		if unsubscribes != "" {
			from.signature = ""
		}
		text := mime.SignatureBlock(from.signature) + o.Text
		var formatted sql.NullString
		if o.Rich != nil {
			d := o.Rich.KeepImages(func(*rich.Image) bool { return false }) // a new draft has none
			if from.signature != "" {
				if len(d) > 0 && len(d[0].Spans) == 0 {
					d = d[1:] // the end of the line with the signature
				}
				d = append(rich.FromText(mime.SignatureBlock(from.signature)), d...)
			}
			if text, formatted, err = store(&d); err != nil {
				return err
			}
		}
		id, err := q.AddDraft(ctx, queries.AddDraftParams{
			UserID: userID, AccountID: orNull(from.accountID), SenderID: orNull(from.id),
			ToText: mime.FormatAddresses(o.To), CcText: mime.FormatAddresses(o.Cc), Subject: o.Subject, Body: text, Rich: formatted,
			InReplyTo: o.InReplyTo, Refs: strings.Join(o.References, " "), Now: now, Unsubscribes: unsubscribes,
			// An answer to something encrypted is encrypted as well, unless the user decides otherwise.
			Encrypt: o.Secret, Sign: o.Secret, QuotesSecret: o.Secret,
		})
		if err != nil {
			return err
		}
		for _, a := range o.Attachments {
			if _, err := s.addUpload(ctx, q, id, a); err != nil {
				return err
			}
		}
		d, err = getDraft(ctx, q, userID, id)
		return err
	})
	return d, err
}

// maxBlocks is more than the editor starts with, for what is written there.
const maxBlocks = 4 * rich.MaxBlocks

// ownImage tells whether an image is among the uploads of a draft. What the browser sends could
// name the files of another draft, or of another user. internal/access does not see that, because
// the ids are inside of the text.
func (d Draft) ownImage(i *rich.Image) bool {
	return slices.ContainsFunc(d.Images, func(u Upload) bool { return u.ID == i.Upload })
}

// size is how much of the uploads is sent, in bytes. An image that is not in the text any more
// does not count.
func (d Draft) size() (sum int64) {
	for _, u := range d.Attachments {
		sum += u.Size
	}
	if d.Rich == nil {
		return sum
	}
	used := d.Rich.Images()
	for _, u := range d.Images {
		if slices.ContainsFunc(used, func(i *rich.Image) bool { return i.Upload == u.ID }) {
			sum += u.Size
		}
	}
	return sum
}

// attachImages makes attachments of the images in the text.
func (d Draft) attachImages(ctx context.Context, q *queries.Queries) error {
	if d.Rich == nil {
		return nil
	}
	ids := []int64{}
	for _, i := range d.Rich.Images() {
		ids = append(ids, i.Upload)
	}
	list, err := json.Marshal(ids)
	if err != nil || len(ids) == 0 {
		return err
	}
	return q.AttachImages(ctx, queries.AttachImagesParams{DraftID: d.ID, IDs: string(list)})
}

// store cleans a formatted text and returns what goes into the database: the
// plain version and the structure.
func store(d *rich.Doc) (text string, formatted sql.NullString, err error) {
	*d = rich.Clean(*d)
	b, err := json.Marshal(*d)
	return d.Text(), sql.NullString{String: string(b), Valid: true}, err
}

// sender is who a draft comes from. All fields are empty if there is none.
type sender struct {
	id, accountID            int64
	address, name, signature string
	readOnly                 bool // its account is, so nothing can be sent from it
}

// usable is the sender, or none if its account is read-only.
func (s sender) usable() sender {
	if s.readOnly {
		return sender{}
	}
	return s
}

func getSender(ctx context.Context, q *queries.Queries, userID, id int64) (sender, error) {
	s, err := q.Sender(ctx, queries.SenderParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return sender{id: s.ID, accountID: s.AccountID, address: s.Address, name: s.Name, signature: s.Signature, readOnly: s.ReadOnly}, err
}

func orNull(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: id != 0} }

// Draft returns a draft with the list of its attachments. If another program has
// changed it, this is the newer version, with an id of its own. It has no sender if
// that belongs to a read-only account, as if the address had been removed.
func (s *Service) Draft(ctx context.Context, userID, id int64) (Draft, error) {
	for range 100 { // more than anyone leaves open
		newer, err := s.q.SupersededBy(ctx, queries.SupersededByParams{ID: id, UserID: userID})
		if err != nil {
			return Draft{}, notFound(err)
		}
		if newer == 0 {
			break
		}
		id = newer
	}
	d, err := getDraft(ctx, s.q, userID, id)
	if err != nil {
		return d, err
	}
	from, err := getSender(ctx, s.q, userID, d.SenderID)
	d.SenderID = from.usable().id
	return d, err
}

// getDraft reads a draft, unless its message is in the outbox.
func getDraft(ctx context.Context, q *queries.Queries, userID, id int64) (Draft, error) {
	stored, err := q.OpenDraft(ctx, queries.OpenDraftParams{ID: id, UserID: userID})
	return readDraft(ctx, q, id, queries.AnyDraftRow(stored), err)
}

// getAnyDraft does the same wherever it is.
func getAnyDraft(ctx context.Context, q *queries.Queries, userID, id int64) (Draft, error) {
	stored, err := q.AnyDraft(ctx, queries.AnyDraftParams{ID: id, UserID: userID})
	return readDraft(ctx, q, id, stored, err)
}

func readDraft(ctx context.Context, q *queries.Queries, id int64, stored queries.AnyDraftRow, err error) (Draft, error) {
	d := Draft{ID: id, Attachments: []Upload{}, Images: []Upload{}}
	if err != nil {
		return d, notFound(err)
	}
	d.Content = Content{
		AccountID: stored.AccountID, SenderID: stored.SenderID, To: stored.ToText, Cc: stored.CcText, Bcc: stored.BccText,
		Subject: stored.Subject, Text: stored.Body, Encrypt: stored.Encrypt, Sign: stored.Sign,
	}
	d.QuotesSecret = stored.QuotesSecret
	if stored.RemindAfter > 0 || stored.RemindAt.Valid {
		d.Remind = &Remind{AfterSeconds: stored.RemindAfter, At: stored.RemindAt.String()}
	}
	d.UpdatedAt, d.Notice = stored.UpdatedAt.String(), Notice(stored.Notice)
	if stored.Rich.Valid {
		var r rich.Doc
		if err := json.Unmarshal([]byte(stored.Rich.String), &r); err != nil {
			return d, fmt.Errorf("formatted draft %d: %w", id, err)
		}
		r = rich.Clean(r)
		d.Rich = &r
	}
	uploads, err := q.Uploads(ctx, id)
	for _, u := range uploads {
		file := Upload{ID: u.ID, Name: u.Name, Type: u.Type, Size: u.Size}
		if u.InText {
			d.Images = append(d.Images, file)
		} else {
			d.Attachments = append(d.Attachments, file)
		}
	}
	return d, err
}

// Drafts lists the user's drafts, the last changed first: those in here, and
// those that other programs have stored on the mail servers.
func (s *Service) Drafts(ctx context.Context, userID int64) ([]Summary, error) {
	rows, err := s.q.Drafts(ctx, userID)
	if err != nil {
		return nil, err
	}
	list := []Summary{}
	for _, r := range rows {
		d := Summary{
			ID: r.ID, AccountID: r.AccountID, To: r.ToText, Subject: r.Subject, UpdatedAt: r.At.String(),
			MessageID: r.MessageID, Notice: Notice(r.Notice), Replaces: r.Replaces,
		}
		if r.MessageID != 0 {
			d.UpdatedAt = r.At.Seconds() // like that of every message
		}
		if r.ToJSON != "" {
			var people []mime.Address
			if err := json.Unmarshal([]byte(r.ToJSON), &people); err != nil {
				return nil, err
			}
			d.To = mime.FormatAddresses(people)
		}
		list = append(list, d)
	}
	return list, nil
}

// UpdateDraft replaces the content of a draft.
func (s *Service) UpdateDraft(ctx context.Context, userID, id int64, c Content) error {
	if c.Rich != nil && len(*c.Rich) > maxBlocks {
		return invalid.New(phrase.TooLong.Say())
	}
	remindAfter, remindAt, err := c.Remind.stored()
	if err != nil {
		return err
	}
	if c.Remind = nil; remindAfter > 0 || remindAt.Valid {
		c.Remind = &Remind{remindAfter, remindAt.String()}
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		old, err := getDraft(ctx, q, userID, id)
		if err != nil {
			return err
		}
		var formatted sql.NullString
		if c.Rich != nil {
			own := c.Rich.KeepImages(old.ownImage)
			c.Rich = &own
			if c.Text, formatted, err = store(c.Rich); err != nil {
				return err
			}
		}
		if len(c.Text) > maxText || len(formatted.String) > 2*maxText || max(len(c.To), len(c.Cc), len(c.Bcc), len(c.Subject)) > maxFields {
			return invalid.New(phrase.TooLong.Say())
		}
		from, err := getSender(ctx, q, userID, c.SenderID)
		if err != nil {
			return err
		}
		before, err := getSender(ctx, q, userID, old.SenderID)
		if err != nil {
			return err
		}
		if from = from.usable(); from.id != 0 {
			c.AccountID = from.accountID
		}
		body := func(text string, s sender) string {
			return strings.TrimSpace(strings.Replace(text, strings.TrimLeft(mime.SignatureBlock(s.signature), "\n"), "", 1))
		}
		// Another address with its signature is not worth keeping, and neither
		// is a new message with nothing but that.
		same := old.To == c.To && old.Cc == c.Cc && old.Bcc == c.Bcc && old.Subject == c.Subject && body(old.Text, before) == body(c.Text, from) &&
			(old.Rich == nil) == (c.Rich == nil) && (c.Rich == nil || reflect.DeepEqual(*old.Rich, *c.Rich))
		blank := c.To+c.Cc+c.Bcc+c.Subject+body(c.Text, from) == "" && len(old.Attachments) == 0
		c.SenderID = from.id
		if reflect.DeepEqual(old.Content, c) {
			return nil
		}
		if err := s.touch(ctx, q, id); err != nil {
			return err
		}
		if c.Rich == nil {
			if err := old.attachImages(ctx, q); err != nil {
				return err
			}
		}
		return q.UpdateDraft(ctx, queries.UpdateDraftParams{
			AccountID: c.AccountID, SenderID: orNull(from.id), ToText: c.To, CcText: c.Cc, BccText: c.Bcc, Subject: c.Subject,
			Body: c.Text, Rich: formatted, RemindAfter: remindAfter, RemindAt: remindAt, Encrypt: c.Encrypt, Sign: c.Sign, Blank: blank, Same: same, Now: db.At(time.Now()), ID: id,
		})
	})
	s.pokeCopies()
	return err
}

// touch notes that a draft is about to change. The copy on the server follows a
// moment later. If another program has a newer version, there are two drafts from
// now on.
func (s *Service) touch(ctx context.Context, q *queries.Queries, id int64) error {
	if err := q.NoteOnSuperseded(ctx, queries.NoteOnSupersededParams{Notice: string(ChangedTwice), DraftID: id}); err != nil {
		return err
	}
	if err := q.NoteOnNewer(ctx, queries.NoteOnNewerParams{Notice: string(ChangedTwice), DraftID: id}); err != nil {
		return err
	}
	return q.TouchDraft(ctx, queries.TouchDraftParams{CopyAt: db.At(time.Now().Add(s.opts.CopyDelay)).Some(), DraftID: id})
}

// CloseDraft is called when the user has stopped writing. The copy on the server
// does not have to wait any longer.
func (s *Service) CloseDraft(ctx context.Context, userID, id int64) error {
	err := one(s.q.CloseDraft(ctx, queries.CloseDraftParams{ID: id, UserID: userID}))
	s.pokeCopies()
	return err
}

// DeleteDraft removes a draft and its attachments.
func (s *Service) DeleteDraft(ctx context.Context, userID, id int64) error {
	err := one(s.q.DeleteDraft(ctx, queries.DeleteDraftParams{ID: id, UserID: userID}))
	s.pokeCopies()
	return err
}

// AddUpload attaches a file to a draft.
func (s *Service) AddUpload(ctx context.Context, userID, draftID int64, a mime.Attachment) (u Upload, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := one(q.MarkEdited(ctx, queries.MarkEditedParams{UpdatedAt: db.At(time.Now()), ID: draftID, UserID: userID})); err != nil {
			return err
		}
		if err := s.touch(ctx, q, draftID); err != nil {
			return err
		}
		u, err = s.addUpload(ctx, q, draftID, a)
		return err
	})
	s.pokeCopies()
	return u, err
}

// AddImage adds an image for the text of a draft. It is only part of the message once the text
// has it, so nothing else changes yet.
func (s *Service) AddImage(ctx context.Context, userID, draftID int64, data []byte) (u Upload, err error) {
	image, err := mime.NewInlineImage(data)
	if err != nil {
		return u, invalid.New(phrase.NoImage.Say())
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := one(q.MarkEdited(ctx, queries.MarkEditedParams{UpdatedAt: db.At(time.Now()), ID: draftID, UserID: userID})); err != nil {
			return err
		}
		u, err = s.addImage(ctx, q, draftID, image)
		return err
	})
	return u, err
}

func (s *Service) addImage(ctx context.Context, q *queries.Queries, draftID int64, i mime.InlineImage) (Upload, error) {
	u := Upload{Name: "image" + mime.ImageExtension(i.Type), Type: i.Type, Size: int64(len(i.Data))}
	if err := s.checkRoom(ctx, q, draftID, u.Size); err != nil {
		return u, err
	}
	var err error
	u.ID, err = q.AddUpload(ctx, queries.AddUploadParams{DraftID: draftID, Name: u.Name, Type: u.Type, Size: u.Size, Data: i.Data, InText: 1, Width: int64(i.Width)})
	return u, err
}

// checkRoom returns ErrTooLarge if so many bytes more would be too much for a draft. Images that
// were removed from the text stay for a while, and count only for a second, larger limit.
func (s *Service) checkRoom(ctx context.Context, q *queries.Queries, draftID, size int64) error {
	userID, err := q.DraftUser(ctx, draftID)
	if err != nil {
		return notFound(err)
	}
	d, err := getAnyDraft(ctx, q, userID, draftID)
	if err != nil {
		return err
	}
	stored := size
	for _, u := range slices.Concat(d.Attachments, d.Images) {
		stored += u.Size
	}
	if d.size()+size > s.opts.MaxUpload || stored > 2*s.opts.MaxUpload {
		return ErrTooLarge
	}
	return nil
}

// File returns an upload to show it or to save it.
func (s *Service) File(ctx context.Context, userID, id int64) (mime.Attachment, error) {
	f, err := s.q.UploadedFile(ctx, queries.UploadedFileParams{ID: id, UserID: userID})
	return mime.Attachment{Name: f.Name, Type: f.Type, Data: f.Data}, notFound(err)
}

func (s *Service) addUpload(ctx context.Context, q *queries.Queries, draftID int64, a mime.Attachment) (Upload, error) {
	u := Upload{Name: mime.FileName(a.Name), Type: mime.AttachmentType(a.Type), Size: int64(len(a.Data))}
	if err := s.checkRoom(ctx, q, draftID, u.Size); err != nil {
		return u, err
	}
	data := a.Data
	if data == nil {
		data = []byte{} // nil would become NULL
	}
	var err error
	u.ID, err = q.AddUpload(ctx, queries.AddUploadParams{DraftID: draftID, Name: u.Name, Type: u.Type, Size: u.Size, Data: data})
	return u, err
}

// DeleteUpload removes a file from its draft.
func (s *Service) DeleteUpload(ctx context.Context, userID, id int64) error {
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		draftID, err := q.DeleteUpload(ctx, queries.DeleteUploadParams{ID: id, UserID: userID})
		if err != nil {
			return notFound(err)
		}
		return s.touch(ctx, q, draftID)
	})
	s.pokeCopies()
	return err
}

// one takes how many rows a statement has changed.
func one(changed int64, err error) error {
	if err == nil && changed == 0 {
		return ErrNotFound
	}
	return err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
