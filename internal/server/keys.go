package server

import (
	"context"
	"slices"
	"strings"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

const maxKeyJSON = 2 << 20 // a key with its signatures

// keyList is everything for encrypted mail.
type keyList struct {
	Own    []pgp.Own   `json:"own"`
	Others []pgp.Other `json:"others"`
	// Problem says why there cannot be keys of one's own.
	Problem phrase.Text `json:"problem,omitempty"`
}

func (s *server) listKeys(ctx context.Context, _ none) (out keyList, err error) {
	if !s.opts.PGP.HasKey() {
		_, out.Problem = explain(secrets.ErrNoKey)
	}
	session, user, err := s.session(ctx)
	if err != nil {
		return out, err
	}
	if out.Own, err = s.opts.PGP.Own(ctx, user, session); err != nil {
		return out, err
	}
	out.Others, err = s.opts.PGP.Others(ctx, user)
	return out, err
}

// keysChanged answers with the keys as they are now, and tells the other windows of the user.
func (s *server) keysChanged(ctx context.Context, err error) (keyList, error) {
	if err != nil {
		return keyList{}, err
	}
	s.tellAboutKeys(ctx)
	return s.listKeys(ctx, none{})
}

func (s *server) tellAboutKeys(ctx context.Context) {
	s.opts.Events.Publish(userID(ctx), events.Event{Type: events.TypeKeysChanged, Data: struct{}{}})
}

// newKey is a key to be made.
type newKey struct {
	// Addresses are of the user, one key can have several.
	Addresses  []string `json:"addresses"`
	Passphrase string   `json:"passphrase"`
}

func (s *server) createKey(ctx context.Context, in with[newKey]) (out keyList, err error) {
	list, err := s.opts.Accounts.List(ctx, userID(ctx))
	if err != nil {
		return out, err
	}
	name := ""
	var own []string
	for _, a := range list {
		for _, sender := range a.Senders() {
			if slices.ContainsFunc(in.Body.Addresses, func(x string) bool { return strings.EqualFold(x, sender.Address) }) {
				own = append(own, strings.ToLower(sender.Address))
				if name == "" {
					name = sender.Name
				}
			}
		}
	}
	if slices.Sort(own); len(own) == 0 || len(slices.Compact(slices.Clone(own))) != len(in.Body.Addresses) {
		return out, invalid.New(phrase.KeyAddresses.Say())
	}
	session, user, err := s.session(ctx)
	if err == nil {
		err = s.opts.PGP.Generate(ctx, user, session, name, slices.Compact(own), in.Body.Passphrase)
	}
	return s.keysChanged(ctx, err)
}

// keyFile is a private key from another program.
type keyFile struct {
	Key        string `json:"key"`
	Passphrase string `json:"passphrase"`
}

func (s *server) importKey(ctx context.Context, in with[keyFile]) (out keyList, err error) {
	session, user, err := s.session(ctx)
	if err == nil {
		err = s.opts.PGP.Import(ctx, user, session, []byte(in.Body.Key), in.Body.Passphrase)
	}
	return s.keysChanged(ctx, err)
}

type keyPassphrase struct {
	Passphrase string `json:"passphrase"`
}

// unlockKeys opens the user's keys for this login, until it ends.
func (s *server) unlockKeys(ctx context.Context, in with[keyPassphrase]) error {
	session, user, err := s.session(ctx)
	if err == nil {
		err = s.opts.PGP.Unlock(ctx, user, session, in.Body.Passphrase)
	}
	if err == nil {
		s.tellAboutKeys(ctx)
	}
	return err
}

// lockKeys forgets them again.
func (s *server) lockKeys(ctx context.Context, _ none) error {
	session, _, err := s.session(ctx)
	if err == nil {
		s.opts.PGP.Lock(session)
		s.tellAboutKeys(ctx)
	}
	return err
}

// keyBackup is a private key that only its passphrase opens.
type keyBackup struct {
	Key string `json:"key"`
}

// backupKey needs a confirmation, see confirm: whoever has the file can try passphrases for as long as they want.
func (s *server) backupKey(ctx context.Context, in byID) (out keyBackup, err error) {
	g, err := s.may(ctx, access.Read, access.OwnKey, in.ID)
	if err == nil {
		_, err = s.confirmed(ctx)
	}
	if err != nil {
		return out, err
	}
	key, err := s.opts.PGP.Backup(ctx, g.Owner, in.ID)
	return keyBackup{string(key)}, err
}

// deleteKey needs a confirmation, too: what was encrypted to the key is lost without a backup.
func (s *server) deleteKey(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.OwnKey, in.ID)
	if err == nil {
		_, err = s.confirmed(ctx)
	}
	if err == nil {
		err = s.opts.PGP.DeleteOwn(ctx, g.Owner, in.ID)
	}
	if err == nil {
		s.tellAboutKeys(ctx)
	}
	return err
}

// --- the keys of others -----------------------------------------------------------------

// newOtherKeys has keys as text, or names the attachment of a message with the key of its sender.
type newOtherKeys struct {
	Key       string `json:"key,omitempty"`
	MessageID int64  `json:"messageId,omitempty"`
	Part      string `json:"part,omitempty"`
	// Replace the key that an address has. Without it, status 409 with the code keyChanged asks for that.
	Replace bool `json:"replace"`
}

func (s *server) addOtherKeys(ctx context.Context, in with[newOtherKeys]) (out keyList, err error) {
	if in.Body.MessageID == 0 {
		_, err = s.opts.PGP.AddOthers(ctx, userID(ctx), []byte(in.Body.Key), "", pgp.FromFile, in.Body.Replace)
		return s.keysChanged(ctx, err)
	}
	_, _, m, err := s.openMessage(ctx, s.mayShared, in.Body.MessageID)
	if err != nil {
		return out, messageError(err)
	}
	for _, p := range m.Parts {
		if p.ID == in.Body.Part && len(m.From) == 1 {
			// Only for the sender: a message can have keys that claim to be for others.
			_, err = s.opts.PGP.AddOthers(ctx, userID(ctx), p.Data, m.From[0].Addr, pgp.FromMail, in.Body.Replace)
			return s.keysChanged(ctx, err)
		}
	}
	return out, cache.ErrNotFound
}

// keyAddress is whose key to look for.
type keyAddress struct {
	Address string `json:"address"`
	Replace bool   `json:"replace"` // see newOtherKeys
}

// searchOtherKey asks the domain of an address for its key.
func (s *server) searchOtherKey(ctx context.Context, in with[keyAddress]) (keyList, error) {
	return s.keysChanged(ctx, s.opts.PGP.Search(ctx, userID(ctx), strings.TrimSpace(in.Body.Address), in.Body.Replace))
}

type keyVerified struct {
	Verified bool `json:"verified"`
}

// verifyOtherKey notes that the user has compared the fingerprint.
func (s *server) verifyOtherKey(ctx context.Context, in byIDWith[keyVerified]) error {
	g, err := s.may(ctx, access.Write, access.OtherKey, in.ID)
	if err == nil {
		err = s.opts.PGP.SetVerified(ctx, g.Owner, in.ID, in.Body.Verified)
	}
	if err == nil {
		s.tellAboutKeys(ctx)
	}
	return err
}

func (s *server) deleteOtherKey(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.OtherKey, in.ID)
	if err == nil {
		err = s.opts.PGP.DeleteOther(ctx, g.Owner, in.ID)
	}
	if err == nil {
		s.tellAboutKeys(ctx)
	}
	return err
}
