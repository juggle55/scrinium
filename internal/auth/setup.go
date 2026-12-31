package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"strings"

	"github.com/juggle55/scrinium/internal/auth/queries"
	"github.com/juggle55/scrinium/internal/db"
)

// This file creates the first user of a new installation in the browser. Whoever finds the
// address first must not become the administrator, so it needs a code that is only in the log. It is in
// memory, new with every start, and worth nothing once there is a user.

var (
	// ErrNoSetup means that there is a user already.
	ErrNoSetup = errors.New("there is a user already")
	// ErrSetupCode means that the code is not the one in the log.
	ErrSetupCode = errors.New("wrong setup code")
)

// codeLetters has none that look alike: no 0 and O, no 1 and I.
const codeLetters = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// OpenSetup returns the code for creating the first user, such as 7KQF-M2XR-9TBD. It is empty if there
// is a user. Call it once, before anyone can ask for something.
func (s *Service) OpenSetup(ctx context.Context) (code string, err error) {
	if has, err := s.HasUsers(ctx); has || err != nil {
		return "", err
	}
	code = newCode(3) // 60 bits
	s.setupCode.Store(&code)
	return code, nil
}

// newCode returns groups of four letters, for people who have to type them.
func newCode(groups int) (code string) {
	raw := make([]byte, 4*groups)
	rand.Read(raw) //nolint:errcheck // never fails, see crypto/rand
	for i, b := range raw {
		if i > 0 && i%4 == 0 {
			code += "-"
		}
		code += string(codeLetters[int(b)%len(codeLetters)]) // 32 of them, so all are as likely
	}
	return code
}

// NeedsSetup reports whether the first user can be created in the browser. The command line can
// have created one meanwhile.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	if s.setupCode.Load() == nil {
		return false, nil
	}
	has, err := s.HasUsers(ctx)
	if has {
		s.setupCode.Store(nil)
	}
	return !has && err == nil, err
}

// plainCode leaves out what people add or change when they type a code.
func plainCode(code string) string {
	return strings.Map(func(r rune) rune {
		if !strings.ContainsRune(codeLetters, r) {
			return -1
		}
		return r
	}, strings.ToUpper(code))
}

// Setup creates the first user, who is an administrator, and logs them in. Wrong codes count as
// failed logins of an address.
func (s *Service) Setup(ctx context.Context, code, name, password string, c Client) (out Session, err error) {
	if needed, err := s.NeedsSetup(ctx); err != nil {
		return out, err
	} else if !needed {
		return out, ErrNoSetup
	}
	if wait := s.limiter.beginAddress(c.IP); wait > 0 {
		return out, &RateLimitedError{RetryAfter: wait}
	}
	right := s.setupCode.Load()
	if right == nil {
		return out, ErrNoSetup // a moment ago
	}
	if subtle.ConstantTimeCompare([]byte(plainCode(code)), []byte(plainCode(*right))) != 1 {
		return out, ErrSetupCode
	}
	s.limiter.succeededAddress(c.IP)
	if err := ValidateName(name); err != nil {
		return out, err
	}
	if err := ValidatePassword(password); err != nil {
		return out, err
	}
	hash, err := s.newHash(ctx, password)
	if err != nil {
		return out, err
	}
	// Transactions have the lock for writing from their start, so of two requests at once, or a request and
	// the command line, only one finds nobody.
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if has, err := q.HasUsers(ctx); err != nil {
			return err
		} else if has {
			return ErrNoSetup
		}
		id, err := q.AddUser(ctx, queries.AddUserParams{Name: name, PasswordHash: hash, Admin: true})
		if err != nil {
			return err
		}
		// They have chosen the password a moment ago, so nobody has to ask for it.
		out, err = s.start(ctx, q, User{ID: id, Name: name, Admin: true}, proof{method: ByPassword, confirmed: true}, c)
		return err
	})
	if err != nil {
		return Session{}, err
	}
	s.setupCode.Store(nil)
	return out, nil
}
