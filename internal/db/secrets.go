package db

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/juggle55/scrinium/internal/secrets"
)

// ErrKeyNeeded means that an update has to move stored passwords, and that there is no secret key
// to do it with. Nothing has changed: with the key, the next start does it.
var ErrKeyNeeded = errors.New("the update of the database needs the secret key, because there are stored passwords in it")

// Option says how Open deals with stored passwords. They are sealed with their row, so a
// migration that moves them has to open and seal them again.
type Option func(*keyring)

// WithKey is for the secret key. box can be nil: then an update that needs it is refused.
func WithKey(box *secrets.Box) Option { return func(k *keyring) { k.box = box } }

// Without lets an update forget the passwords that it cannot open, even without any key, and
// counts them. It is only for copies: the backup they come from still has them.
func Without(lost *int) Option { return func(k *keyring) { k.count = lost } }

type keyring struct {
	box   *secrets.Box
	count *int // nil where nothing may be lost for want of a key
	lost  int
}

// move returns a secret as it has to be stored in its new place. It is nil if the key does not
// open it: such a password could not be used before either, and the user has to enter it again.
func (k *keyring) move(sealed []byte, from, to string) ([]byte, error) {
	if len(sealed) == 0 {
		return nil, nil
	}
	plain, err := k.box.Open(sealed, from)
	switch {
	case errors.Is(err, secrets.ErrNoKey) && k.count == nil:
		return nil, ErrKeyNeeded
	case err != nil:
		k.lost++
		return nil, nil
	}
	return k.box.Seal(plain, to)
}

// tell reports what was lost, after the update has ended.
func (k *keyring) tell() {
	if k.count != nil {
		*k.count = k.lost
	} else if k.lost > 0 {
		slog.Warn("the secret key does not fit some stored passwords, which have to be entered again", "passwords", k.lost)
	}
}

// steps are what migrations do in Go after their SQL, in the same transaction, by version. If
// one fails, everything stays as it was.
var steps = map[int]func(ctx context.Context, tx *sql.Tx, key *keyring) error{
	44: sealLogins,
}
