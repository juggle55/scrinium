package accounts

import (
	"context"
	"errors"
	"strings"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
)

// maxImageSenders is more than anyone reads through.
const maxImageSenders = 2000

// SetAuthServer stores the name with which the server of an account signs its
// checks of senders, see mime.AuthResults. An empty name ends the trust.
func (s *Store) SetAuthServer(ctx context.Context, userID, id int64, server string) error {
	found, err := db.Changed(s.db.ExecContext(ctx, `UPDATE accounts SET auth_server = ? WHERE id = ? AND user_id = ?`, server, id, userID))
	if err == nil && !found {
		return ErrNotFound
	}
	return err
}

// UnnamedAuthServer reports whether the servers of an account are known to
// leave out their name.
func (a Account) UnnamedAuthServer() bool {
	return a.Provider == "microsoft" || strings.HasSuffix(a.IMAPHost, ".office365.com") || strings.HasSuffix(a.IMAPHost, ".outlook.com")
}

// ImageSenders returns the addresses whose images are loaded without asking.
func (s *Store) ImageSenders(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT address FROM image_senders WHERE user_id = ? ORDER BY address`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var address string
		if err := rows.Scan(&address); err != nil {
			return nil, err
		}
		out = append(out, address)
	}
	return out, rows.Err()
}

// AddImageSender adds an address to them.
func (s *Store) AddImageSender(ctx context.Context, userID int64, address string) error {
	list, err := mime.ParseAddresses(address)
	var wrong *mime.AddressError
	if errors.As(err, &wrong) {
		return invalid.New(wrong.Reason)
	} else if err != nil {
		return err
	} else if len(list) != 1 {
		return invalid.New(phrase.BadEmail.Say())
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO image_senders (user_id, address)
		SELECT ?1, ?2 WHERE (SELECT COUNT(*) FROM image_senders WHERE user_id = ?1) < ?3 ON CONFLICT DO NOTHING`,
		userID, strings.ToLower(list[0].Addr), maxImageSenders)
	return err
}

// RemoveImageSender takes one away again.
func (s *Store) RemoveImageSender(ctx context.Context, userID int64, address string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM image_senders WHERE user_id = ? AND address = ?`, userID, strings.ToLower(address))
	return err
}

// LoadsImages reports whether images of a sender are loaded without asking, if
// the message is really from them.
func (s *Store) LoadsImages(ctx context.Context, userID int64, address string) (yes bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM image_senders WHERE user_id = ? AND address = ?)`, userID, strings.ToLower(address)).Scan(&yes)
	return yes, err
}
