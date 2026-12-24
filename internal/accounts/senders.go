package accounts

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	maxSenders    = 100 // of an account
	maxSenderName = 100 // characters
	maxSignature  = 5000
)

// ErrNoSender means that the address does not exist, or belongs to someone
// else.
var ErrNoSender = errors.New("sender not found")

// Sender is an address that an account can send from. Whether the server
// accepts it shows only when sending.
type Sender struct {
	ID      int64  `json:"id"`
	Address string `json:"address"`
	Name    string `json:"name"`
	// Signature is plain text, without the line that separates it.
	Signature string `json:"signature"`
	Main      bool   `json:"main"`    // the address of the account, which cannot be removed
	Default   bool   `json:"default"` // for new messages
	// NeedsName means that the user has not decided about the name yet.
	NeedsName bool `json:"needsName"`
}

// SenderChange has the fields to change. Nil stays as it is.
type SenderChange struct {
	Name      *string `json:"name,omitempty"`
	Signature *string `json:"signature,omitempty"`
	Default   *bool   `json:"default,omitempty"` // only true: another one has to take over
}

// NewSender is an address to add.
type NewSender struct {
	Address   string `json:"address"`
	Name      string `json:"name"`
	Signature string `json:"signature"`
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

const senderColumns = `s.id, s.address, COALESCE(s.name, ''), s.signature, s.main, s.is_default, s.name IS NULL`

// senders returns the addresses of one account, or of all of a user, by
// account. The account's own is the first.
func senders(ctx context.Context, q querier, userID, accountID int64) (map[int64][]Sender, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.account_id, `+senderColumns+` FROM senders s JOIN accounts a ON a.id = s.account_id
		WHERE a.user_id = ?1 AND ?2 IN (0, a.id) ORDER BY s.main DESC, s.id`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]Sender{}
	for rows.Next() {
		var account int64
		var s Sender
		if err := rows.Scan(&account, &s.ID, &s.Address, &s.Name, &s.Signature, &s.Main, &s.Default, &s.NeedsName); err != nil {
			return nil, err
		}
		out[account] = append(out[account], s)
	}
	return out, rows.Err()
}

// DefaultSender is the address for new messages.
func (a Account) DefaultSender() Sender {
	for _, s := range a.Senders {
		if s.Default {
			return s
		}
	}
	return Sender{}
}

// SenderFor returns the address that a message belongs to, for answering it.
// An exact match with any address of the message wins over one with a plus
// address, and an earlier one over a later one.
func (a Account) SenderFor(m *mime.Message) Sender {
	var candidates []string
	for _, x := range slices.Concat(m.From, m.To, m.Cc) { // From: going on after a message of one's own
		candidates = append(candidates, x.Addr)
	}
	candidates = append(candidates, m.DeliveredTo...)
	for _, matches := range []func(addr, own string) bool{strings.EqualFold, mime.BelongsTo} {
		for _, addr := range candidates {
			for _, s := range a.Senders {
				if matches(addr, s.Address) {
					return s
				}
			}
		}
	}
	return a.DefaultSender()
}

// AddSender adds an address to an account.
func (s *Store) AddSender(ctx context.Context, userID, accountID int64, in NewSender) (out Sender, err error) {
	list, err := mime.ParseAddresses(in.Address)
	var wrong *mime.AddressError
	switch {
	case errors.As(err, &wrong):
		return out, invalid.New(wrong.Reason)
	case err != nil:
		return out, err
	case len(list) != 1 || len(list[0].Addr) > 254:
		return out, invalid.New(phrase.BadEmail.Say())
	}
	address := list[0].Addr
	if in.Name, err = cleanSenderName(in.Name); err != nil {
		return out, err
	}
	if in.Signature, err = cleanSignature(in.Signature); err != nil {
		return out, err
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		a, _, err := s.get(ctx, tx, userID, accountID)
		if err != nil {
			return err
		}
		if a.has(address) {
			return invalid.New(phrase.SenderExists.Say(address))
		}
		if len(a.Senders) >= maxSenders {
			return invalid.New(phrase.TooManySenders.Say())
		}
		out = Sender{Address: address, Name: in.Name, Signature: in.Signature}
		return tx.QueryRowContext(ctx, `INSERT INTO senders (account_id, address, name, signature) VALUES (?, ?, ?, ?) RETURNING id`,
			accountID, address, in.Name, in.Signature).Scan(&out.ID)
	})
	return out, err
}

func (a Account) has(address string) bool {
	return slices.ContainsFunc(a.Senders, func(s Sender) bool { return strings.EqualFold(s.Address, address) })
}

// ChangeSender changes the name, the signature or the default.
func (s *Store) ChangeSender(ctx context.Context, userID, accountID, id int64, c SenderChange) (out Sender, err error) {
	if c.Name != nil {
		if *c.Name, err = cleanSenderName(*c.Name); err != nil {
			return out, err
		}
	}
	if c.Signature != nil {
		if *c.Signature, err = cleanSignature(*c.Signature); err != nil {
			return out, err
		}
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.sender(ctx, tx, userID, accountID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE senders SET name = COALESCE(?, name), signature = COALESCE(?, signature) WHERE id = ?`,
			c.Name, c.Signature, id); err != nil {
			return err
		}
		if c.Default != nil && *c.Default {
			if err := setDefault(ctx, tx, accountID, id); err != nil {
				return err
			}
		}
		out, err = s.sender(ctx, tx, userID, accountID, id)
		return err
	})
	return out, err
}

// setDefault takes two steps, because there must not be two at any time.
func setDefault(ctx context.Context, tx *sql.Tx, accountID, id int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE senders SET is_default = 0 WHERE account_id = ? AND is_default = 1`, accountID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE senders SET is_default = 1 WHERE id = ?`, id)
	return err
}

// RemoveSender removes an address. Drafts from it need another one before they
// can be sent; messages in the outbox go out as they are.
func (s *Store) RemoveSender(ctx context.Context, userID, accountID, id int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		a, _, err := s.get(ctx, tx, userID, accountID)
		if err != nil {
			return err
		}
		old, err := s.sender(ctx, tx, userID, accountID, id)
		if err != nil {
			return err
		}
		if old.Main {
			return invalid.New(phrase.MainSenderStays.Say())
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM senders WHERE id = ?`, id); err != nil {
			return err
		}
		if old.Default {
			return setDefault(ctx, tx, accountID, a.Senders[0].ID)
		}
		return nil
	})
}

func (s *Store) sender(ctx context.Context, q queryer, userID, accountID, id int64) (Sender, error) {
	a, _, err := s.get(ctx, q, userID, accountID)
	if err != nil {
		return Sender{}, err
	}
	for _, s := range a.Senders {
		if s.ID == id {
			return s, nil
		}
	}
	return Sender{}, ErrNoSender
}

func cleanSenderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > maxSenderName || !utf8.ValidString(name) || hasControl(name) {
		return "", invalid.New(phrase.BadSenderName.Say())
	}
	return name, nil
}

// cleanSignature also drops the separator, in case the user has typed it.
func cleanSignature(text string) (string, error) {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	text = strings.Trim(strings.TrimRightFunc(text, unicode.IsSpace), "\n")
	if first, rest, _ := strings.Cut(text, "\n"); strings.TrimRight(first, " ") == "--" {
		text = strings.TrimLeft(rest, "\n")
	}
	if utf8.RuneCountInString(text) > maxSignature || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", invalid.New(phrase.SignatureTooLong.Say())
	}
	return text, nil
}
