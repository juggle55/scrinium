package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/auth/queries"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/secrets"
)

// This file is the second factor: whoever has turned it on enters a code from an app after the
// password. Passkeys need none, because a device asks for a finger, a face or a PIN anyway.

const (
	factorKeyBytes = 20 // as long as the result of SHA-1, see RFC 4226
	recoveryCodes  = 10
	recoveryGroups = 4 // of four letters each, 80 bits

	halfwayTime = 5 * time.Minute
	// Someone may have to install an app first.
	setupTime = 30 * time.Minute
)

var (
	// ErrWrongCode means that a code is wrong, too old, or was used already.
	ErrWrongCode = errors.New("wrong code")
	// ErrCodeNeeded means that the password alone does not prove who somebody is.
	ErrCodeNeeded = errors.New("a code is needed, too")
	// ErrLoginOver means that a login has to begin again with the password.
	ErrLoginOver = errors.New("the login took too long, or the password has changed")
	// ErrSetupOver is the same for turning on the second factor.
	ErrSetupOver = errors.New("turning on the second factor took too long")
	// ErrNoFactor means that a user has no second factor.
	ErrNoFactor = errors.New("there is no second factor")
	// ErrFactorKey means that Scrinium cannot read the key of an app, because its own is missing or another one.
	ErrFactorKey = errors.New("the secret key does not fit the second factor")
)

// WrongCodesError is ErrWrongCode for the last one before Scrinium lets somebody wait. The user should
// know: whoever tries knows the password.
type WrongCodesError struct{ UserID int64 }

func (e *WrongCodesError) Error() string        { return "too many wrong codes" }
func (e *WrongCodesError) Is(target error) bool { return target == ErrWrongCode }

// halfway is a login with the right password that still needs a code.
type halfway struct {
	userID int64
	name   string
	// hash is that of the password. With another one, the login begins again.
	hash string
}

// newFactor is an app that has not shown yet that it has the key. Only the login that has asked for it can go on.
type newFactor struct {
	userID, sessionID int64
	key               []byte
}

// SecondFactor is what users see of theirs.
type SecondFactor struct {
	On    bool   `json:"on"`
	Since string `json:"since"` // empty if it is off
	// CodesLeft is how many recovery codes were not used yet.
	CodesLeft int64 `json:"codesLeft"`
}

// SecondFactor returns whether a user has turned it on.
func (s *Service) SecondFactor(ctx context.Context, userID int64) (SecondFactor, error) {
	f, err := s.q.SecondFactor(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return SecondFactor{}, nil
	}
	if err != nil {
		return SecondFactor{}, err
	}
	return SecondFactor{On: true, Since: f.CreatedAt.String(), CodesLeft: f.CodesLeft}, nil
}

// NewFactor is what an app needs.
type NewFactor struct {
	Setup string `json:"setup"` // for turning it on
	Key   string `json:"key"`   // base32, as apps want it
}

// HasKey reports whether there is a secret key, without which nobody can turn on a second factor.
func (s *Service) HasKey() bool { return s.box != nil }

// AskSecondFactor makes a key for an app. The user needs to be confirmed. Nothing changes before the app has
// proven that it has the key.
func (s *Service) AskSecondFactor(userID, sessionID int64) (NewFactor, error) {
	if s.box == nil {
		return NewFactor{}, secrets.ErrNoKey
	}
	key := make([]byte, factorKeyBytes)
	rand.Read(key) //nolint:errcheck // never fails, see crypto/rand
	setup := s.newFactors.give("user:"+strconv.FormatInt(userID, 10), newFactor{userID, sessionID, key})
	return NewFactor{base64.RawURLEncoding.EncodeToString(setup), base32.StdEncoding.EncodeToString(key)}, nil
}

// AddSecondFactor turns it on with the first code of an app, and returns the recovery codes. They cannot be shown again.
func (s *Service) AddSecondFactor(ctx context.Context, userID, sessionID int64, setup, code string) (codes []string, err error) {
	raw, _ := base64.RawURLEncoding.DecodeString(setup) // nothing fits a wrong one
	n, ok := s.newFactors.look(raw)
	if !ok || n.userID != userID || n.sessionID != sessionID {
		return nil, ErrSetupOver
	}
	step, ok := stepOf(n.key, digits(code), s.now())
	if !ok {
		return nil, ErrWrongCode // guessing is of no use here
	}
	sealed, err := s.box.Seal(n.key, factorContext(userID))
	if err != nil {
		return nil, err
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) (err error) {
		q := s.q.WithTx(tx)
		if err := q.PutSecondFactor(ctx, queries.PutSecondFactorParams{UserID: userID, KeyEnc: sealed, LastStep: step, CreatedAt: db.At(s.now())}); err != nil {
			return err
		}
		codes, err = newRecoveryCodes(ctx, q, userID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.newFactors.take(raw, func(newFactor) bool { return true })
	return codes, nil
}

// NewRecoveryCodes replaces the recovery codes. The user needs to be confirmed.
func (s *Service) NewRecoveryCodes(ctx context.Context, userID int64) (codes []string, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		has, err := q.HasSecondFactor(ctx, userID)
		if err == nil && !has {
			err = ErrNoFactor
		}
		if err == nil {
			codes, err = newRecoveryCodes(ctx, q, userID)
		}
		return err
	})
	return codes, err
}

func newRecoveryCodes(ctx context.Context, q *queries.Queries, userID int64) ([]string, error) {
	if err := q.DeleteRecoveryCodes(ctx, userID); err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodes)
	for i := range codes {
		codes[i] = newCode(recoveryGroups)
		if err := q.AddRecoveryCode(ctx, queries.AddRecoveryCodeParams{UserID: userID, CodeHash: recoveryHash(codes[i])}); err != nil {
			return nil, err
		}
	}
	return codes, nil
}

func recoveryHash(code string) []byte {
	sum := sha256.Sum256([]byte(plainCode(code)))
	return sum[:]
}

// RemoveSecondFactor turns it off. A user who does that needs to be confirmed. Logins stay.
func (s *Service) RemoveSecondFactor(ctx context.Context, userID int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error { return removeSecondFactor(ctx, s.q.WithTx(tx), userID) })
}

func removeSecondFactor(ctx context.Context, q *queries.Queries, userID int64) error {
	if err := q.DeleteRecoveryCodes(ctx, userID); err != nil {
		return err
	}
	n, err := q.DeleteSecondFactor(ctx, userID)
	return expectRow(ErrNoFactor, n, err)
}

// LoginCode goes on with a login that needs a code, see Session.Ticket. codesLeft is set if it was a recovery code.
func (s *Service) LoginCode(ctx context.Context, ticket, code string, c Client) (out Session, codesLeft *int64, err error) {
	raw, _ := base64.RawURLEncoding.DecodeString(ticket) // nothing fits a wrong one
	h, ok := s.halfway.look(raw)
	if !ok {
		return out, nil, ErrLoginOver
	}
	codesLeft, err = s.useCode(ctx, h.userID, code, c.IP, func(q *queries.Queries) error {
		// Much can have happened since the password was checked. A user of this name can even be another one.
		found, err := q.UserByName(ctx, h.name)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (found.ID != h.userID || found.PasswordHash != h.hash) {
			return ErrLoginOver
		} else if err != nil {
			return err
		}
		out, err = s.start(ctx, q, User{ID: found.ID, Name: found.Name, Admin: found.Admin}, proof{method: ByPassword, code: true, confirmed: true}, c)
		return err
	})
	if err != nil {
		return Session{}, nil, err
	}
	s.halfway.take(raw, func(halfway) bool { return true })
	return out, codesLeft, nil
}

// useCode checks a code from an app, or a recovery code. If it is right, it does something in the same transaction, without
// which the code was not used. codesLeft is set if it was a recovery code.
func (s *Service) useCode(ctx context.Context, userID int64, code string, ip netip.Addr, then func(q *queries.Queries) error) (codesLeft *int64, err error) {
	// Recovery codes cannot be guessed, so only the address counts. Otherwise whoever knows the password could
	// keep the user from using one.
	recovery := len(plainCode(code)) == 4*recoveryGroups
	wait, last := time.Duration(0), false
	if recovery {
		wait = s.limiter.beginAddress(ip)
	} else {
		wait, last = s.limiter.beginCode(userID, ip)
	}
	if wait > 0 {
		return nil, &RateLimitedError{RetryAfter: wait}
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) (err error) {
		q := s.q.WithTx(tx)
		if recovery {
			codesLeft, err = useRecoveryCode(ctx, q, userID, code)
		} else {
			err = s.useAppCode(ctx, q, userID, code)
		}
		if err != nil {
			return err
		}
		return then(q)
	})
	switch {
	case errors.Is(err, ErrWrongCode):
		if last {
			slog.Warn("many wrong codes after the right password", "user", userID)
			return nil, &WrongCodesError{userID}
		}
		return nil, err
	case recovery:
		s.limiter.succeededAddress(ip)
	default: // the code was right, whatever happened then
		s.limiter.succeededCode(userID, ip)
	}
	return codesLeft, err
}

func (s *Service) useAppCode(ctx context.Context, q *queries.Queries, userID int64, code string) error {
	f, err := q.SecondFactor(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLoginOver // it was turned off a moment ago
	} else if err != nil {
		return err
	}
	key, err := s.box.Open(f.KeyEnc, factorContext(userID))
	if errors.Is(err, secrets.ErrNoKey) || errors.Is(err, secrets.ErrOtherKey) {
		return ErrFactorKey
	} else if err != nil {
		return fmt.Errorf("read the second factor of user %d: %w", userID, err)
	}
	step, ok := stepOf(key, digits(code), s.now())
	if !ok {
		return ErrWrongCode
	}
	n, err := q.UseStep(ctx, queries.UseStepParams{Step: step, UserID: userID})
	return expectRow(ErrWrongCode, n, err)
}

func useRecoveryCode(ctx context.Context, q *queries.Queries, userID int64, code string) (left *int64, err error) {
	n, err := q.UseRecoveryCode(ctx, queries.UseRecoveryCodeParams{UserID: userID, CodeHash: recoveryHash(code)})
	if err := expectRow(ErrWrongCode, n, err); err != nil {
		return nil, err
	}
	count, err := q.CountRecoveryCodes(ctx, userID)
	return &count, err
}

func factorContext(userID int64) string { return fmt.Sprintf("user:%d:second-factor", userID) }

// digits leaves out the space that apps show in the middle.
func digits(code string) string { return strings.Join(strings.Fields(code), "") }
