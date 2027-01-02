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

	"github.com/juggle55/scrinium/internal/auth/queries"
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
	found, err := s.q.Passkeys(ctx, queries.PasskeysParams{RpID: party.ID, UserID: userID})
	if err != nil {
		return nil, err
	}
	list := []Passkey{}
	for _, p := range found {
		list = append(list, Passkey{p.ID, p.Name, p.CreatedAt.String(), p.LastUsedAt.String(), p.Elsewhere, p.Copied})
	}
	return list, nil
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
	user, err := s.q.PasskeyHandle(ctx, queries.PasskeyHandleParams{PasskeyHandle: handle, ID: userID})
	if err != nil {
		return r, err
	}
	r.UserHandle, r.UserName = user.PasskeyHandle, user.Name
	r.Challenge = s.challenges.give(forAdding, userID, party, "user:"+strconv.FormatInt(userID, 10))
	r.RPID, r.Algorithms = party.ID, webauthn.Algorithms
	return r, nil
}

func (s *Service) credentialIDs(ctx context.Context, userID int64, party webauthn.Party) ([]webauthn.Bytes, error) {
	ids, err := s.q.CredentialIDs(ctx, queries.CredentialIDsParams{UserID: userID, RpID: party.ID})
	if err != nil {
		return nil, err
	}
	list := []webauthn.Bytes{}
	for _, id := range ids {
		list = append(list, id)
	}
	return list, nil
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
		q := s.q.WithTx(tx)
		count, err := q.CountPasskeys(ctx, userID)
		if err != nil {
			return err
		}
		if count >= maxPasskeys {
			return invalid.New(phrase.TooManyPasskeys.Say(strconv.Itoa(maxPasskeys)))
		}
		// One that anyone has already is refused. Otherwise someone could take over the
		// passkey of another user, who would then log in to their account.
		n, err := q.AddPasskey(ctx, queries.AddPasskeyParams{
			UserID: userID, CredentialID: c.ID, PublicKey: c.PublicKey, Algorithm: c.Algorithm,
			RpID: party.ID, Counter: c.Counter, Name: name, CreatedAt: db.At(s.now()),
		})
		if err := expectRow(ErrPasskey, n, err); errors.Is(err, ErrPasskey) {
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
	n, err := s.q.RenamePasskey(ctx, queries.RenamePasskeyParams{Name: name, ID: id, UserID: userID})
	return expectRow(ErrNoPasskey, n, err)
}

// DeletePasskey removes a passkey. The user needs to be confirmed.
func (s *Service) DeletePasskey(ctx context.Context, userID, id int64) error {
	n, err := s.q.DeletePasskey(ctx, queries.DeletePasskeyParams{ID: id, UserID: userID})
	return expectRow(ErrNoPasskey, n, err)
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
		q := s.q.WithTx(tx)
		var user User
		if user, copied, err = s.usePasskey(ctx, q, forLogin, 0, a); err != nil {
			return err
		}
		out, err = s.start(ctx, q, user, proof{method: ByPasskey, confirmed: true}, c)
		return err
	})
	if err == nil || errors.Is(err, ErrLocked) { // the passkey was right
		s.limiter.succeededAddress(c.IP)
	}
	return out, copied, err
}

// ConfirmPasskey notes that the user of a session has just used a passkey.
func (s *Service) ConfirmPasskey(ctx context.Context, userID, sessionID int64, a webauthn.Assertion) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if _, _, err := s.usePasskey(ctx, q, forConfirming, userID, a); err != nil {
			return err
		}
		return s.confirmed(ctx, q, userID, sessionID)
	})
}

// usePasskey checks a passkey and returns whose it is.
func (s *Service) usePasskey(ctx context.Context, q *queries.Queries, p purpose, userID int64, a webauthn.Assertion) (user User, copied bool, err error) {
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
	found, err := q.FindPasskey(ctx, queries.FindPasskeyParams{CredentialID: a.ID, RpID: party.ID, Handle: notNil(a.UserHandle), UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return user, false, refused(at, errors.New("unknown"))
	}
	if err != nil {
		return user, false, err
	}
	user = User{ID: found.UserID, Name: found.Name, Admin: found.Admin}
	c := webauthn.Credential{ID: a.ID, PublicKey: found.PublicKey, Algorithm: found.Algorithm, Counter: found.Counter}
	counter, copied, err := party.Verify(a, c, raw)
	if err != nil {
		return user, false, refused(at, err)
	}
	if copied {
		slog.Warn("the counter of a passkey went backwards, there may be a copy", "passkey", found.ID, "user", user.ID)
	}
	if err := q.PasskeyUsed(ctx, queries.PasskeyUsedParams{Counter: int64(counter), Copied: copied, LastUsedAt: db.At(s.now()).Some(), ID: found.ID}); err != nil {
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
