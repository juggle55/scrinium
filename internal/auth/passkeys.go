package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strconv"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
	"github.com/juggle55/scrinium/internal/webauthn"
)

const (
	maxPasskeys    = 20 // per user
	maxPasskeyName = 60
)

var (
	// ErrPasskey means that a passkey was not accepted. It does not say why.
	ErrPasskey = errors.New("the passkey was not accepted")
	// ErrNoPasskey means that a passkey does not exist, or not any more.
	ErrNoPasskey = errors.New("no such passkey")
)

// Passkey is one as shown to its user.
type Passkey struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CreatedAt  string `json:"createdAt"`
	LastUsedAt string `json:"lastUsedAt"` // empty if never
	// Elsewhere means that it belongs to another address of Scrinium, and does not
	// work here.
	Elsewhere bool `json:"elsewhere"`
	// Copied means that its counter once went backwards. There may be a copy.
	Copied bool `json:"copied"`
}

// Passkeys lists the passkeys of a user, oldest first. Without a party, none of
// them works.
func (s *Service) Passkeys(ctx context.Context, userID int64, party webauthn.Party) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, created_at, last_used_at, rp_id <> ?, copied FROM passkeys WHERE user_id = ? ORDER BY id`, party.ID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Passkey{}
	for rows.Next() {
		var p Passkey
		if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt, &p.LastUsedAt, &p.Elsewhere, &p.Copied); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// PasskeyRequest is what a browser needs to use a passkey.
type PasskeyRequest struct {
	Challenge webauthn.Bytes `json:"challenge"`
	RPID      string         `json:"rpId"`
	// Allowed are the ids of those that count. Without any, it is every one for
	// this address.
	Allowed []webauthn.Bytes `json:"allowed"`
}

// NewPasskeyRequest is what a browser needs to make a passkey.
type NewPasskeyRequest struct {
	Challenge  webauthn.Bytes       `json:"challenge"`
	RPID       string               `json:"rpId"`
	UserHandle webauthn.Bytes       `json:"userHandle"`
	UserName   string               `json:"userName"`
	Algorithms []webauthn.Algorithm `json:"algorithms"`
	// Existing are the ids of those that the user has. A device needs only one.
	Existing []webauthn.Bytes `json:"existing"`
}

// AskPasskey starts a login with a passkey.
func (s *Service) AskPasskey(party webauthn.Party, ip netip.Addr) PasskeyRequest {
	return PasskeyRequest{Challenge: s.challenges.give(forLogin, 0, party, ipKey(ip)), RPID: party.ID, Allowed: []webauthn.Bytes{}}
}

// AskConfirmation lets a user prove with a passkey who they are.
func (s *Service) AskConfirmation(ctx context.Context, userID int64, party webauthn.Party) (r PasskeyRequest, err error) {
	if r.Allowed, err = s.credentialIDs(ctx, userID, party); err != nil {
		return r, err
	}
	if len(r.Allowed) == 0 {
		return r, ErrNoPasskey
	}
	r.Challenge, r.RPID = s.challenges.give(forConfirming, userID, party, "user:"+strconv.FormatInt(userID, 10)), party.ID
	return r, nil
}

// AskNewPasskey starts adding a passkey. The user needs to be confirmed.
func (s *Service) AskNewPasskey(ctx context.Context, userID int64, party webauthn.Party) (r NewPasskeyRequest, err error) {
	if r.Existing, err = s.credentialIDs(ctx, userID, party); err != nil {
		return r, err
	}
	handle := make([]byte, 32)
	rand.Read(handle) //nolint:errcheck // never fails, see crypto/rand
	if err := s.db.QueryRowContext(ctx, `UPDATE users SET passkey_handle = COALESCE(passkey_handle, ?) WHERE id = ? RETURNING passkey_handle, name`, handle, userID).
		Scan((*[]byte)(&r.UserHandle), &r.UserName); err != nil {
		return r, err
	}
	r.Challenge = s.challenges.give(forAdding, userID, party, "user:"+strconv.FormatInt(userID, 10))
	r.RPID, r.Algorithms = party.ID, webauthn.Algorithms
	return r, nil
}

func (s *Service) credentialIDs(ctx context.Context, userID int64, party webauthn.Party) ([]webauthn.Bytes, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT credential_id FROM passkeys WHERE user_id = ? AND rp_id = ? ORDER BY id`, userID, party.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []webauthn.Bytes{}
	for rows.Next() {
		var id []byte
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		list = append(list, id)
	}
	return list, rows.Err()
}

func cleanPasskeyName(name string) (string, error) {
	r := []rune(quote.Line(name))
	if len(r) == 0 || len(r) > maxPasskeyName {
		return "", invalid.New(phrase.PasskeyName.Say(strconv.Itoa(maxPasskeyName)))
	}
	return string(r), nil
}

// AddPasskey stores a passkey that a browser has made for a user.
func (s *Service) AddPasskey(ctx context.Context, userID int64, name string, r webauthn.Registration) error {
	name, err := cleanPasskeyName(name)
	if err != nil {
		return err
	}
	raw, err := webauthn.Challenge(r.ClientData)
	if err != nil {
		return refused("adding", err)
	}
	party, ok := s.challenges.take(forAdding, userID, raw)
	if !ok {
		return refused("adding", errChallenge)
	}
	c, err := party.Register(r, raw)
	if err != nil {
		return refused("adding", err)
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM passkeys WHERE user_id = ?`, userID).Scan(&count); err != nil {
			return err
		}
		if count >= maxPasskeys {
			return invalid.New(phrase.TooManyPasskeys.Say(strconv.Itoa(maxPasskeys)))
		}
		// One that anyone has already is refused. Otherwise someone could take over the
		// passkey of another user, who would then log in to their account.
		res, err := tx.ExecContext(ctx, `
			INSERT INTO passkeys (user_id, credential_id, public_key, algorithm, rp_id, counter, name, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (credential_id) DO NOTHING`,
			userID, c.ID, c.PublicKey, c.Algorithm, party.ID, c.Counter, name, db.Timestamp(s.now()))
		if err := expectRow(ErrPasskey, res, err); errors.Is(err, ErrPasskey) {
			return refused("adding", errors.New("it exists already"))
		} else if err != nil {
			return err
		}
		return nil
	})
}

// RenamePasskey gives a passkey another name.
func (s *Service) RenamePasskey(ctx context.Context, userID, id int64, name string) error {
	name, err := cleanPasskeyName(name)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE passkeys SET name = ? WHERE id = ? AND user_id = ?`, name, id, userID)
	return expectRow(ErrNoPasskey, res, err)
}

// DeletePasskey removes a passkey. The user needs to be confirmed.
func (s *Service) DeletePasskey(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM passkeys WHERE id = ? AND user_id = ?`, id, userID)
	return expectRow(ErrNoPasskey, res, err)
}

var errChallenge = errors.New("unknown, used or old challenge")

// refused writes the reason into the log, and nothing that belongs to a passkey.
// The answer does not say it: it would help whoever is trying.
func refused(at string, why error) error {
	slog.Warn("passkey refused", "at", at, "reason", why)
	return ErrPasskey
}

// LoginPasskey checks a passkey and creates a session. copied means that the
// user has to be told that there may be a copy of it.
func (s *Service) LoginPasskey(ctx context.Context, a webauthn.Assertion, c Client) (out Session, copied bool, err error) {
	// The name of the user does not count here: strangers could block it.
	if wait := s.limiter.beginAddress(c.IP); wait > 0 {
		return out, false, &RateLimitedError{RetryAfter: wait}
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var user User
		if user, copied, err = s.usePasskey(ctx, tx, forLogin, 0, a); err != nil {
			return err
		}
		out, err = s.start(ctx, tx, user, ByPasskey, true, c)
		return err
	})
	if err == nil {
		s.limiter.succeededAddress(c.IP)
	}
	return out, copied, err
}

// ConfirmPasskey notes that the user of a session has just used a passkey.
func (s *Service) ConfirmPasskey(ctx context.Context, userID, sessionID int64, a webauthn.Assertion) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if _, _, err := s.usePasskey(ctx, tx, forConfirming, userID, a); err != nil {
			return err
		}
		return s.confirmed(ctx, tx, userID, sessionID)
	})
}

// usePasskey checks a passkey and returns whose it is.
func (s *Service) usePasskey(ctx context.Context, tx *sql.Tx, p purpose, userID int64, a webauthn.Assertion) (user User, copied bool, err error) {
	at := "login"
	if p == forConfirming {
		at = "confirming"
	}
	raw, err := webauthn.Challenge(a.ClientData)
	if err != nil {
		return user, false, refused(at, err)
	}
	party, ok := s.challenges.take(p, userID, raw)
	if !ok {
		return user, false, refused(at, errChallenge)
	}
	var id int64
	c := webauthn.Credential{ID: a.ID}
	// Without a handle, nobody knows who it claims to be. A device that was told
	// which passkeys count may leave it out.
	err = tx.QueryRowContext(ctx, `
		SELECT k.id, k.public_key, k.algorithm, k.counter, u.id, u.name FROM passkeys AS k JOIN users AS u ON u.id = k.user_id
		WHERE k.credential_id = ?1 AND k.rp_id = ?2 AND (u.passkey_handle = ?3 OR ?4 <> 0 AND length(?3) = 0) AND ?4 IN (0, u.id)`,
		[]byte(a.ID), party.ID, notNil(a.UserHandle), userID).Scan(&id, &c.PublicKey, &c.Algorithm, &c.Counter, &user.ID, &user.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return user, false, refused(at, errors.New("unknown"))
	}
	if err != nil {
		return user, false, err
	}
	counter, copied, err := party.Verify(a, c, raw)
	if err != nil {
		return user, false, refused(at, err)
	}
	if copied {
		slog.Warn("the counter of a passkey went backwards, there may be a copy", "passkey", id, "user", user.ID)
	}
	// The highest one stays, so that a copy that lags behind is noticed each time.
	if _, err := tx.ExecContext(ctx, `UPDATE passkeys SET counter = max(counter, ?), copied = copied OR ?, last_used_at = ? WHERE id = ?`,
		counter, copied, db.Timestamp(s.now()), id); err != nil {
		return user, false, fmt.Errorf("store the use of a passkey: %w", err)
	}
	return user, copied, nil
}

func notNil(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}
