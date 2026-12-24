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
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/rich"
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
}

// Draft is an unfinished message.
type Draft struct {
	ID int64 `json:"id"`
	Content
	Attachments []Upload `json:"attachments"`
	UpdatedAt   string   `json:"updatedAt"`
	Notice      Notice   `json:"notice"`
}

// Notice is something that the user has to know about a draft.
type Notice string

const (
	NoNotice         Notice = ""
	ChangedElsewhere Notice = "changedElsewhere" // this is the version of another program
	ChangedTwice     Notice = "changedTwice"     // here and in another program, both are kept
	NotOnServer      Notice = "notOnServer"      // someone has deleted or sent the copy
	CopyRefused      Notice = "copyRefused"      // the server does not want the copy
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

// open leaves out drafts whose message is in the outbox.
const isOpen = ` AND NOT EXISTS (SELECT 1 FROM outbox WHERE draft_id = drafts.id)`

// CreateDraft stores a new draft, with the signature of the sender above what o
// quotes. It is listed once the user changes it.
func (s *Service) CreateDraft(ctx context.Context, userID, senderID int64, o mime.Outgoing) (d Draft, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE user_id = ? AND edited = 0 AND created_at < ?`,
			userID, db.Timestamp(time.Now().Add(-untouchedAge))); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE user_id = ? AND superseded_by <> 0 AND superseded_at < ?`,
			userID, db.Timestamp(time.Now().Add(-supersededAge))); err != nil {
			return err
		}
		now := db.Timestamp(time.Now())
		from, err := getSender(ctx, tx, userID, senderID)
		if err != nil {
			return err
		}
		text := mime.SignatureBlock(from.signature) + o.Text
		var formatted sql.NullString
		if o.Rich != nil {
			d := *o.Rich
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
		var id int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO drafts (user_id, account_id, sender_id, to_text, cc_text, subject, body, in_reply_to, refs, created_at, updated_at, rich)
			VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?10, ?11) RETURNING id`,
			userID, orNull(from.accountID), orNull(from.id), mime.FormatAddresses(o.To), mime.FormatAddresses(o.Cc), o.Subject,
			text, o.InReplyTo, strings.Join(o.References, " "), now, formatted).Scan(&id)
		if err != nil {
			return err
		}
		for _, a := range o.Attachments {
			if _, err := s.addUpload(ctx, tx, id, a); err != nil {
				return err
			}
		}
		d, err = getDraft(ctx, tx, userID, id)
		return err
	})
	return d, err
}

// maxBlocks is more than the editor starts with, for what is written there.
const maxBlocks = 4 * rich.MaxBlocks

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
}

func getSender(ctx context.Context, q queryer, userID, id int64) (s sender, err error) {
	err = q.QueryRowContext(ctx, `SELECT s.id, s.account_id, s.address, COALESCE(s.name, ''), s.signature
		FROM senders s JOIN accounts a ON a.id = s.account_id WHERE s.id = ? AND a.user_id = ?`, id, userID).
		Scan(&s.id, &s.accountID, &s.address, &s.name, &s.signature)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return s, err
}

func orNull(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: id != 0} }

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Draft returns a draft with the list of its attachments. If another program has
// changed it, this is the newer version, with an id of its own.
func (s *Service) Draft(ctx context.Context, userID, id int64) (Draft, error) {
	for range 100 { // more than anyone leaves open
		var newer int64
		if err := s.db.QueryRowContext(ctx, `SELECT superseded_by FROM drafts WHERE id = ? AND user_id = ?`, id, userID).Scan(&newer); err != nil {
			return Draft{}, notFound(err)
		}
		if newer == 0 {
			break
		}
		id = newer
	}
	return getDraft(ctx, s.db, userID, id)
}

func getDraft(ctx context.Context, q queryer, userID, id int64) (Draft, error) {
	return readDraft(ctx, q, userID, id, isOpen)
}

func readDraft(ctx context.Context, q queryer, userID, id int64, where string) (Draft, error) {
	d := Draft{ID: id, Attachments: []Upload{}}
	var formatted sql.NullString
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(account_id, 0), COALESCE(sender_id, 0), to_text, cc_text, bcc_text, subject, body, updated_at, rich, notice
		FROM drafts WHERE id = ? AND user_id = ?`+where, id, userID).
		Scan(&d.AccountID, &d.SenderID, &d.To, &d.Cc, &d.Bcc, &d.Subject, &d.Text, &d.UpdatedAt, &formatted, &d.Notice)
	if err != nil {
		return d, notFound(err)
	}
	if formatted.Valid {
		var r rich.Doc
		if err := json.Unmarshal([]byte(formatted.String), &r); err != nil {
			return d, fmt.Errorf("formatted draft %d: %w", id, err)
		}
		r = rich.Clean(r)
		d.Rich = &r
	}
	rows, err := q.QueryContext(ctx, `SELECT id, name, type, size FROM uploads WHERE draft_id = ? ORDER BY id`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var u Upload
		if err := rows.Scan(&u.ID, &u.Name, &u.Type, &u.Size); err != nil {
			return d, err
		}
		d.Attachments = append(d.Attachments, u)
	}
	return d, rows.Err()
}

// Drafts lists the user's drafts, the last changed first: those in here, and
// those that other programs have stored on the mail servers.
func (s *Service) Drafts(ctx context.Context, userID int64) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(account_id, 0), to_text, subject, updated_at AS at, 0, notice,
			COALESCE((SELECT MAX(o.id) FROM drafts AS o WHERE o.superseded_by = drafts.id), 0), ''
		FROM drafts WHERE user_id = ?1 AND edited = 1 AND superseded_by = 0`+isOpen+`
		UNION ALL
		SELECT 0, a.id, '', COALESCE(m.subject, ''), m.received_at, m.id, '', 0, COALESCE(m.to_json, '')
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
		WHERE a.user_id = ?1 AND a.enabled AND b.role = 'drafts' AND (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'
			AND NOT EXISTS (SELECT 1 FROM draft_copies AS c WHERE c.account_id = a.id AND (
				c.mailbox = b.name AND c.uidvalidity = b.uidvalidity AND c.uid = m.uid
				OR c.uid = 0 AND c.message_id = m.message_id)) -- it is being stored right now
		ORDER BY at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Summary{}
	for rows.Next() {
		var d Summary
		var to string
		if err := rows.Scan(&d.ID, &d.AccountID, &d.To, &d.Subject, &d.UpdatedAt, &d.MessageID, &d.Notice, &d.Replaces, &to); err != nil {
			return nil, err
		}
		if to != "" {
			var people []mime.Address
			if err := json.Unmarshal([]byte(to), &people); err != nil {
				return nil, err
			}
			d.To = mime.FormatAddresses(people)
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// UpdateDraft replaces the content of a draft.
func (s *Service) UpdateDraft(ctx context.Context, userID, id int64, c Content) error {
	var formatted sql.NullString
	if c.Rich != nil {
		if len(*c.Rich) > maxBlocks {
			return invalid.New(phrase.TooLong.Say())
		}
		var err error
		if c.Text, formatted, err = store(c.Rich); err != nil {
			return err
		}
	}
	if len(c.Text) > maxText || len(formatted.String) > 2*maxText || max(len(c.To), len(c.Cc), len(c.Bcc), len(c.Subject)) > maxFields {
		return invalid.New(phrase.TooLong.Say())
	}
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		old, err := getDraft(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		from, err := getSender(ctx, tx, userID, c.SenderID)
		if err != nil {
			return err
		}
		before, err := getSender(ctx, tx, userID, old.SenderID)
		if err != nil {
			return err
		}
		if from.id != 0 {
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
		if err := s.touch(ctx, tx, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE drafts SET account_id = (SELECT id FROM accounts WHERE id = ? AND user_id = drafts.user_id), sender_id = ?,
				to_text = ?, cc_text = ?, bcc_text = ?, subject = ?, body = ?, rich = ?,
				edited = CASE WHEN ? AND in_reply_to = '' THEN 0 WHEN ? THEN edited ELSE 1 END, updated_at = ?
			WHERE id = ?`,
			c.AccountID, orNull(from.id), c.To, c.Cc, c.Bcc, c.Subject, c.Text, formatted, blank, same, db.Timestamp(time.Now()), id)
		return err
	})
	s.pokeCopies()
	return err
}

// touch notes that a draft is about to change. The copy on the server follows a
// moment later. If another program has a newer version, there are two drafts from
// now on.
func (s *Service) touch(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE drafts SET notice = ? WHERE superseded_by <> 0 AND id = ?`, ChangedTwice, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE drafts SET notice = ? WHERE id = (SELECT superseded_by FROM drafts WHERE id = ?)`, ChangedTwice, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE drafts SET version = version + 1, copy_at = ?, superseded_by = 0 WHERE id = ?`,
		db.Timestamp(time.Now().Add(s.opts.CopyDelay)), id)
	return err
}

// CloseDraft is called when the user has stopped writing. The copy on the server
// does not have to wait any longer.
func (s *Service) CloseDraft(ctx context.Context, userID, id int64) error {
	err := s.changeOne(ctx, `UPDATE drafts SET copy_at = '', notice = iif(notice IN (?, ?), '', notice) WHERE id = ? AND user_id = ?`+isOpen,
		ChangedElsewhere, ChangedTwice, id, userID)
	s.pokeCopies()
	return err
}

// DeleteDraft removes a draft and its attachments.
func (s *Service) DeleteDraft(ctx context.Context, userID, id int64) error {
	err := s.changeOne(ctx, `DELETE FROM drafts WHERE id = ? AND user_id = ?`+isOpen, id, userID)
	s.pokeCopies()
	return err
}

// AddUpload attaches a file to a draft.
func (s *Service) AddUpload(ctx context.Context, userID, draftID int64, a mime.Attachment) (u Upload, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE drafts SET edited = 1, updated_at = ? WHERE id = ? AND user_id = ?`+isOpen,
			db.Timestamp(time.Now()), draftID, userID)
		if err := one(res, err); err != nil {
			return err
		}
		if err := s.touch(ctx, tx, draftID); err != nil {
			return err
		}
		u, err = s.addUpload(ctx, tx, draftID, a)
		return err
	})
	s.pokeCopies()
	return u, err
}

func (s *Service) addUpload(ctx context.Context, tx *sql.Tx, draftID int64, a mime.Attachment) (Upload, error) {
	u := Upload{Name: mime.FileName(a.Name), Type: mime.AttachmentType(a.Type), Size: int64(len(a.Data))}
	var used int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM uploads WHERE draft_id = ?`, draftID).Scan(&used); err != nil {
		return u, err
	}
	if used+u.Size > s.opts.MaxUpload {
		return u, ErrTooLarge
	}
	data := a.Data
	if data == nil {
		data = []byte{} // nil would become NULL
	}
	err := tx.QueryRowContext(ctx, `INSERT INTO uploads (draft_id, name, type, size, data) VALUES (?, ?, ?, ?, ?) RETURNING id`,
		draftID, u.Name, u.Type, u.Size, data).Scan(&u.ID)
	return u, err
}

// DeleteUpload removes a file from its draft.
func (s *Service) DeleteUpload(ctx context.Context, userID, id int64) error {
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var draftID int64
		if err := tx.QueryRowContext(ctx, `DELETE FROM uploads WHERE id = ? AND draft_id IN (SELECT id FROM drafts WHERE user_id = ?`+isOpen+`) RETURNING draft_id`,
			id, userID).Scan(&draftID); err != nil {
			return notFound(err)
		}
		return s.touch(ctx, tx, draftID)
	})
	s.pokeCopies()
	return err
}

func (s *Service) changeOne(ctx context.Context, query string, args ...any) error {
	return one(s.db.ExecContext(ctx, query, args...))
}

func one(res sql.Result, err error) error {
	changed, err := db.Changed(res, err)
	if err == nil && !changed {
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
