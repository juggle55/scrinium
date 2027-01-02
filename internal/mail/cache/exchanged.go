package cache

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/juggle55/scrinium/internal/mail/cache/queries"
	"github.com/juggle55/scrinium/internal/search"
)

// Exchanged is a message from or to someone.
type Exchanged struct {
	ID         int64  `json:"id"`
	MailboxID  int64  `json:"mailboxId"`
	AccountID  int64  `json:"accountId"`
	Subject    string `json:"subject"`
	ReceivedAt string `json:"receivedAt"`
	// Sent means that the user has written it.
	Sent bool `json:"sent"`

	inbox bool
}

// Exchanged returns the newest messages of a user that are from one of the addresses, or
// to one (To and Cc), in all folders of the enabled accounts except junk, trash and
// drafts. Of a message in several folders, it returns the one in an inbox if there is one.
func (s *Store) Exchanged(ctx context.Context, userID int64, addresses []string, limit int) ([]Exchanged, error) {
	out := []Exchanged{}
	var wanted, match []string
	for _, a := range addresses {
		if a == "" {
			continue
		}
		// SQLite writes ASCII letters small and leaves all others as they are, so these
		// are looked for both ways.
		for _, v := range []string{strings.ToLower(a), asciiLower(strings.ToUpper(a))} {
			if !slices.Contains(wanted, v) {
				wanted = append(wanted, v)
			}
		}
		term := search.Term(a)
		match = append(match, "sender : "+term, "recipients : "+term)
	}
	if len(match) == 0 {
		return out, nil
	}
	list, err := json.Marshal(wanted)
	if err != nil {
		return nil, err
	}
	// Few messages have more copies than this leaves room for. Then it takes another look.
	for rows := 4 * limit; ; rows *= 4 {
		found, err := s.q.Exchanged(ctx, queries.ExchangedParams{
			UserID: userID, Addresses: string(list), Candidates: strings.Join(match, " OR "), Max: int64(rows),
		})
		if err != nil {
			return nil, err
		}
		out = out[:0]
		at := map[string]int{} // where a message is in out, by its message id
		for _, r := range found {
			m := Exchanged{r.ID, r.MailboxID, r.AccountID, r.Subject, r.ReceivedAt.Seconds(), r.Sent, Role(r.Role) == Inbox}
			i, again := at[r.MessageID]
			switch {
			case !again || r.MessageID == "":
				at[r.MessageID] = len(out)
				out = append(out, m)
			case m.inbox && !out[i].inbox:
				m.Sent = m.Sent || out[i].Sent // a copy in the Sent folder knows more
				out[i] = m
			default:
				out[i].Sent = out[i].Sent || m.Sent
			}
		}
		if len(out) >= limit || len(found) < rows {
			break
		}
	}
	// The copies may have come a moment apart.
	slices.SortStableFunc(out, func(a, b Exchanged) int { return cmp.Compare(b.ReceivedAt, a.ReceivedAt) })
	return out[:min(limit, len(out))], nil
}

// asciiLower does what lower() does in SQLite.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// FindByMessageID returns where a message is by now that had this Message-ID.
func (s *Store) FindByMessageID(ctx context.Context, userID int64, messageID string) (id, mailboxID int64, err error) {
	if messageID == "" {
		return 0, 0, ErrNotFound
	}
	row, err := s.q.MessageByMessageID(ctx, queries.MessageByMessageIDParams{UserID: userID, MessageID: messageID})
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return row.ID, row.MailboxID, err
}
