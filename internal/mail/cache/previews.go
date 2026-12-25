package cache

import (
	"context"

	"github.com/juggle55/scrinium/internal/mail/cache/queries"
)

// NoPreview is a message without a snippet, and where it is.
type NoPreview struct {
	ID          int64
	MailboxID   int64
	Mailbox     string
	UIDValidity uint32
	UID         uint32
	Subject     string
}

// NeedsPreview reports whether nobody has looked for the snippet of a message yet. If
// it is empty for another reason, there is none.
func (m *Message) NeedsPreview() bool { return m.noPreview }

// WithoutPreview returns up to limit messages without a snippet, of the newest ones in a
// folder. The newest comes first.
func (s *Store) WithoutPreview(ctx context.Context, mailboxID int64, newest, limit int) (out []NoPreview, err error) {
	rows, err := s.q.WithoutSnippet(ctx, queries.WithoutSnippetParams{MailboxID: mailboxID, Newest: int64(newest), Max: int64(limit)})
	for _, r := range rows {
		out = append(out, NoPreview{r.ID, r.MailboxID, r.Mailbox, uint32(r.UIDValidity), r.UID, r.Subject})
	}
	return out, err
}

// StillWithoutPreview returns those of the messages of an account that have no snippet,
// the newest first.
func (s *Store) StillWithoutPreview(ctx context.Context, accountID int64, ids []int64) (out []NoPreview, err error) {
	rows, err := s.q.WithoutSnippetByID(ctx, queries.WithoutSnippetByIDParams{IDs: jsonList(ids), AccountID: accountID})
	for _, r := range rows {
		out = append(out, NoPreview{r.ID, r.MailboxID, r.Mailbox, uint32(r.UIDValidity), r.UID, r.Subject})
	}
	return out, err
}

// Preview is a snippet for a message.
type Preview struct {
	NoPreview
	Snippet string // may be empty, which is remembered as well
}

// AddPreviews stores snippets, unless the messages have got one or were moved meanwhile.
// It reports whether anything changed that can be seen.
func (s *Store) AddPreviews(ctx context.Context, list []Preview) (changed bool, err error) {
	_, err = s.each(ctx, len(list), func(q *queries.Queries, i int) (int64, error) {
		p := list[i]
		n, err := q.AddSnippet(ctx, queries.AddSnippetParams{Snippet: text(p.Snippet), ID: p.ID, MailboxID: p.MailboxID, UID: p.UID})
		changed = changed || n > 0 && p.Snippet != ""
		return n, err
	})
	return changed, err
}
