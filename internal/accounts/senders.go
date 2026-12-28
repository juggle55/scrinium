package accounts

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/accounts/queries"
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

// senders returns the addresses of one account, or of all of a user, by
// account. The account's own is the first.
func senders(ctx context.Context, q *queries.Queries, userID, accountID int64) (map[int64][]Sender, error) {
	rows, err := q.Senders(ctx, queries.SendersParams{UserID: userID, AccountID: accountID})
	if err != nil {
		return nil, err
	}
	out := map[int64][]Sender{}
	for _, r := range rows {
		out[r.AccountID] = append(out[r.AccountID], Sender{
			ID: r.ID, Address: r.Address, Name: r.Name, Signature: r.Signature, Main: r.Main, Default: r.IsDefault, NeedsName: r.NeedsName,
		})
	}
	return out, nil
}

// DefaultSender is the address for new messages.
func (a Account) DefaultSender() Sender {
	for _, s := range a.Senders() {
		if s.Default {
			return s
		}
	}
	return Sender{}
}

// DefaultSender is the address of a user if nothing else decides: that of the first
// account in use that can send. It is empty if there is none.
func DefaultSender(list []Account) Sender {
	for _, inUse := range []bool{true, false} {
		for _, a := range list {
			if a.Mail != nil && a.Enabled == inUse && !a.ReadOnly {
				return a.DefaultSender()
			}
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
			for _, s := range a.Senders() {
				if matches(addr, s.Address) {
					return s
				}
			}
		}
	}
	return a.DefaultSender()
}

// withMail is get for what only an account with mail has.
func (s *Store) withMail(ctx context.Context, q *queries.Queries, userID, id int64) (stored, error) {
	a, err := s.get(ctx, q, userID, id)
	if err == nil && a.Mail == nil {
		err = ErrNotFound
	}
	return a, err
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
		q := s.q.WithTx(tx)
		a, err := s.withMail(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		if a.has(address) {
			return invalid.New(phrase.SenderExists.Say(address))
		}
		if len(a.Senders()) >= maxSenders {
			return invalid.New(phrase.TooManySenders.Say())
		}
		out = Sender{Address: address, Name: in.Name, Signature: in.Signature}
		out.ID, err = q.AddSender(ctx, queries.AddSenderParams{AccountID: accountID, Address: address, Name: text(in.Name), Signature: in.Signature})
		return err
	})
	return out, err
}

func (a Account) has(address string) bool {
	return slices.ContainsFunc(a.Senders(), func(s Sender) bool { return strings.EqualFold(s.Address, address) })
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
		q := s.q.WithTx(tx)
		if _, err := s.sender(ctx, q, userID, accountID, id); err != nil {
			return err
		}
		change := queries.ChangeSenderParams{ID: id}
		if c.Name != nil {
			change.Name = text(*c.Name)
		}
		if c.Signature != nil {
			change.Signature = text(*c.Signature)
		}
		if err := q.ChangeSender(ctx, change); err != nil {
			return err
		}
		if c.Default != nil && *c.Default {
			if err := setDefault(ctx, q, accountID, id); err != nil {
				return err
			}
		}
		out, err = s.sender(ctx, q, userID, accountID, id)
		return err
	})
	return out, err
}

// setDefault takes two steps, because there must not be two at any time.
func setDefault(ctx context.Context, q *queries.Queries, accountID, id int64) error {
	if err := q.ClearDefaultSender(ctx, accountID); err != nil {
		return err
	}
	return q.SetDefaultSender(ctx, id)
}

// RemoveSender removes an address. Drafts from it need another one before they
// can be sent; messages in the outbox go out as they are.
func (s *Store) RemoveSender(ctx context.Context, userID, accountID, id int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		a, err := s.withMail(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		old, err := s.sender(ctx, q, userID, accountID, id)
		if err != nil {
			return err
		}
		if old.Main {
			return invalid.New(phrase.MainSenderStays.Say())
		}
		if err := q.DeleteSender(ctx, id); err != nil {
			return err
		}
		if old.Default {
			return setDefault(ctx, q, accountID, a.Senders()[0].ID)
		}
		return nil
	})
}

func (s *Store) sender(ctx context.Context, q *queries.Queries, userID, accountID, id int64) (Sender, error) {
	a, err := s.withMail(ctx, q, userID, accountID)
	if err != nil {
		return Sender{}, err
	}
	for _, s := range a.Senders() {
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
