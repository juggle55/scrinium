// Package send keeps drafts and the outbox, and hands messages to the SMTP
// servers. What the user wrote is never lost: it stays here until a server
// accepted it or the user discards it.
package send

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/mail/mime"
)

const (
	maxText   = 4 << 20  // bytes of text in a draft
	maxFields = 64 << 10 // bytes of each address field and the subject

	untouchedAge = 24 * time.Hour // until drafts nobody typed into are dropped
)

var (
	ErrNotFound = errors.New("not found")
	// ErrTooLarge means that the attachments exceed the limit.
	ErrTooLarge = errors.New("the attachments are too large")
	// ErrBusy means that a message is being sent at this moment.
	ErrBusy = errors.New("the message is being sent right now")
)

// InvalidError reports input the user has to correct.
type InvalidError struct{ Reason string }

func (e *InvalidError) Error() string { return e.Reason }

// Content is what the user edits. Addresses are kept as typed.
type Content struct {
	AccountID int64  `json:"accountId"` // 0 if the account was deleted
	To        string `json:"to"`
	Cc        string `json:"cc"`
	Bcc       string `json:"bcc"`
	Subject   string `json:"subject"`
	Text      string `json:"text"`
}

// Draft is an unfinished message.
type Draft struct {
	ID int64 `json:"id"`
	Content
	Attachments []Upload `json:"attachments"`
	UpdatedAt   string   `json:"updatedAt"`
}

// Summary is a draft in a list.
type Summary struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"accountId"`
	To        string `json:"to"`
	Subject   string `json:"subject"`
	UpdatedAt string `json:"updatedAt"`
}

// Upload is a file attached to a draft.
type Upload struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

// open leaves out drafts whose message is in the outbox.
const open = ` AND NOT EXISTS (SELECT 1 FROM outbox WHERE draft_id = drafts.id)`

// CreateDraft stores a new draft. It is listed once the user changes it.
func (s *Service) CreateDraft(ctx context.Context, userID, accountID int64, o mime.Outgoing) (Draft, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Draft{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE user_id = ? AND edited = 0 AND created_at < ?`,
		userID, stamp(time.Now().Add(-untouchedAge))); err != nil {
		return Draft{}, err
	}
	now := stamp(time.Now())
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO drafts (user_id, account_id, to_text, cc_text, subject, body, in_reply_to, refs, created_at, updated_at)
		VALUES (?1, (SELECT id FROM accounts WHERE id = ?2 AND user_id = ?1), ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?9) RETURNING id`,
		userID, accountID, mime.FormatAddresses(o.To), mime.FormatAddresses(o.Cc), o.Subject, o.Text,
		o.InReplyTo, strings.Join(o.References, " "), now).Scan(&id)
	if err != nil {
		return Draft{}, err
	}
	for _, a := range o.Attachments {
		if _, err := s.addUpload(ctx, tx, id, a); err != nil {
			return Draft{}, err
		}
	}
	d, err := getDraft(ctx, tx, userID, id)
	if err != nil {
		return Draft{}, err
	}
	return d, tx.Commit()
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Draft returns a draft with the list of its attachments.
func (s *Service) Draft(ctx context.Context, userID, id int64) (Draft, error) {
	return getDraft(ctx, s.db, userID, id)
}

func getDraft(ctx context.Context, q queryer, userID, id int64) (Draft, error) {
	d := Draft{ID: id, Attachments: []Upload{}}
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(account_id, 0), to_text, cc_text, bcc_text, subject, body, updated_at
		FROM drafts WHERE id = ? AND user_id = ?`+open, id, userID).
		Scan(&d.AccountID, &d.To, &d.Cc, &d.Bcc, &d.Subject, &d.Text, &d.UpdatedAt)
	if err != nil {
		return d, notFound(err)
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

// Drafts lists the user's drafts, the last changed first.
func (s *Service) Drafts(ctx context.Context, userID int64) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(account_id, 0), to_text, subject, updated_at
		FROM drafts WHERE user_id = ? AND edited = 1`+open+` ORDER BY updated_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Summary{}
	for rows.Next() {
		var d Summary
		if err := rows.Scan(&d.ID, &d.AccountID, &d.To, &d.Subject, &d.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// UpdateDraft replaces the content of a draft.
func (s *Service) UpdateDraft(ctx context.Context, userID, id int64, c Content) error {
	if len(c.Text) > maxText || max(len(c.To), len(c.Cc), len(c.Bcc), len(c.Subject)) > maxFields {
		return &InvalidError{"This text is too long."}
	}
	return s.changeOne(ctx, `
		UPDATE drafts SET account_id = (SELECT id FROM accounts WHERE id = ? AND user_id = drafts.user_id),
			to_text = ?, cc_text = ?, bcc_text = ?, subject = ?, body = ?, edited = 1, updated_at = ?
		WHERE id = ? AND user_id = ?`+open,
		c.AccountID, c.To, c.Cc, c.Bcc, c.Subject, c.Text, stamp(time.Now()), id, userID)
}

// DeleteDraft removes a draft and its attachments.
func (s *Service) DeleteDraft(ctx context.Context, userID, id int64) error {
	return s.changeOne(ctx, `DELETE FROM drafts WHERE id = ? AND user_id = ?`+open, id, userID)
}

// AddUpload attaches a file to a draft.
func (s *Service) AddUpload(ctx context.Context, userID, draftID int64, a mime.Attachment) (Upload, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Upload{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	res, err := tx.ExecContext(ctx, `UPDATE drafts SET edited = 1, updated_at = ? WHERE id = ? AND user_id = ?`+open,
		stamp(time.Now()), draftID, userID)
	if err := one(res, err); err != nil {
		return Upload{}, err
	}
	u, err := s.addUpload(ctx, tx, draftID, a)
	if err != nil {
		return Upload{}, err
	}
	return u, tx.Commit()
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
	return s.changeOne(ctx, `DELETE FROM uploads WHERE id = ? AND draft_id IN (SELECT id FROM drafts WHERE user_id = ?`+open+`)`, id, userID)
}

func (s *Service) changeOne(ctx context.Context, query string, args ...any) error {
	return one(s.db.ExecContext(ctx, query, args...))
}

func one(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// stamp formats a time so that text order is time order.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
