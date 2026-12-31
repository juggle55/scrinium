package pgp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp/queries"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

const (
	minPassphrase = 12
	maxPassphrase = 1024
	// wrongPause is how long a user waits after a wrong passphrase, one after the other.
	wrongPause = time.Second
	sweepEvery = 5 * time.Minute
)

var (
	ErrNotFound = errors.New("no such key")
	// ErrLocked means that the passphrase is needed first.
	ErrLocked = errors.New("the key is locked")
	// ErrNoOwnKey means that the user has no key for the address that something is sent from.
	ErrNoOwnKey = errors.New("there is no key for this address")
	// ErrKeyChanged means that there is another key for an address already.
	ErrKeyChanged = errors.New("there is another key for this address")
	// ErrKnown means that the user has a key already.
	ErrKnown = errors.New("the key is there already")
)

// Own is a key of the user.
type Own struct {
	ID          int64    `json:"id"`
	Fingerprint string   `json:"fingerprint"`
	Addresses   []string `json:"addresses"`
	CreatedAt   string   `json:"createdAt"` // when it came here
	// Expires is empty if it never does.
	Expires string `json:"expires"`
	// Unlocked means that this login can use it.
	Unlocked bool `json:"unlocked"`
	// Public is the half for others, as text.
	Public string `json:"public"`
}

// Source is where the key of someone else came from.
type Source string

const (
	FromFile   Source = "file"
	FromMail   Source = "mail"
	FromDomain Source = "domain"
)

// Other is the key of someone else.
type Other struct {
	ID          int64  `json:"id"`
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
	Source      Source `json:"source"`
	// Verified means that the user has compared the fingerprint.
	Verified bool   `json:"verified"`
	AddedAt  string `json:"addedAt"`
	// Usable is false if it has expired, for example.
	Usable bool `json:"usable"`
}

// Service has the keys of all users. Those that were unlocked are only in memory, each for one login.
type Service struct {
	db     *sql.DB
	q      *queries.Queries
	box    *secrets.Box
	finder *finder
	now    func() time.Time

	mu    sync.Mutex
	open  map[int64]*unlocked // by session
	turns map[int64]*sync.Mutex
}

type unlocked struct {
	userID int64
	keys   []Unlocked
	// last is the message that was opened last: the page asks for it, and then for each image in it.
	last       *mime.Message
	lastResult revealed
}

type revealed struct {
	message    *mime.Message
	protection Protection
}

// New needs the secret key for storing private keys. Without one, box is nil and nobody can have a key.
func New(db *sql.DB, box *secrets.Box) *Service {
	return &Service{db: db, q: queries.New(db), box: box, finder: newFinder(nil, nil), now: time.Now, open: map[int64]*unlocked{}, turns: map[int64]*sync.Mutex{}}
}

// HasKey reports whether there is a secret key.
func (s *Service) HasKey() bool { return s.box != nil }

// Run forgets the keys of logins that have ended elsewhere, such as on the command line.
func (s *Service) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(sweepEvery):
			s.sweep(ctx)
		}
	}
}

func (s *Service) sweep(ctx context.Context) {
	live, err := s.q.LiveSessions(ctx, db.Timestamp(s.now()))
	if err != nil {
		return // the next time
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.open {
		if !slices.Contains(live, id) {
			delete(s.open, id)
		}
	}
}

// Lock forgets the keys of logins.
func (s *Service) Lock(sessions ...int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range sessions {
		delete(s.open, id)
	}
}

// Forget is for a user who was deleted.
func (s *Service) Forget(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, u := range s.open {
		if u.userID == userID {
			delete(s.open, id)
		}
	}
	delete(s.turns, userID)
}

// changed drops what was found out with other keys.
func (s *Service) changed(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.open {
		if u.userID == userID {
			u.last, u.lastResult = nil, revealed{}
		}
	}
}

func (s *Service) unlockedKeys(userID, session int64) []Unlocked {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.open[session]; u != nil && u.userID == userID {
		return slices.Clone(u.keys)
	}
	return nil
}

func keyContext(userID int64) string { return fmt.Sprintf("user:%d:pgp", userID) }

// --- one's own keys -----------------------------------------------------------------------

func checkPassphrase(passphrase string) error {
	if n := len([]rune(passphrase)); n < minPassphrase || len(passphrase) > maxPassphrase {
		return invalid.New(phrase.PassphraseLength.Say(fmt.Sprint(minPassphrase)))
	}
	return nil
}

// Generate makes a key for addresses of the user, and unlocks it for a login.
func (s *Service) Generate(ctx context.Context, userID, session int64, name string, addresses []string, passphrase string) error {
	if err := checkPassphrase(passphrase); err != nil {
		return err
	}
	if s.box == nil {
		return secrets.ErrNoKey
	}
	p, err := Generate(name, addresses, passphrase, s.now)
	if err != nil {
		return err
	}
	return s.add(ctx, userID, session, p, passphrase)
}

// Import takes a key from another program. The passphrase is that of the key; one without any gets this one.
func (s *Service) Import(ctx context.Context, userID, session int64, data []byte, passphrase string) error {
	if s.box == nil {
		return secrets.ErrNoKey
	}
	if len(passphrase) == 0 || len(passphrase) > maxPassphrase {
		return checkPassphrase(passphrase)
	}
	var p Private
	if err := s.guarded(ctx, userID, func() (err error) { p, err = ReadPrivate(data, passphrase, s.now); return err }); err != nil {
		return err
	}
	return s.add(ctx, userID, session, p, passphrase)
}

func (s *Service) add(ctx context.Context, userID, session int64, p Private, passphrase string) error {
	public, err := p.Public()
	if err != nil {
		return err
	}
	sealed, err := s.box.Seal(p.Armored, keyContext(userID))
	if err != nil {
		return err
	}
	open, err := p.Unlock(passphrase, s.now)
	if err != nil {
		return err
	}
	n, err := s.q.AddOwnKey(ctx, queries.AddOwnKeyParams{UserID: userID, Fingerprint: p.Fingerprint, PublicKey: public, KeyEnc: sealed, CreatedAt: db.Timestamp(s.now())})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrKnown
	}
	s.mu.Lock()
	u := s.open[session]
	if u == nil || u.userID != userID {
		u = &unlocked{userID: userID}
		s.open[session] = u
	}
	u.keys = append(u.keys, open)
	s.mu.Unlock()
	s.changed(userID)
	return nil
}

// guarded lets a user try one passphrase after the other, and wait after a wrong one.
func (s *Service) guarded(ctx context.Context, userID int64, try func() error) error {
	s.mu.Lock()
	turn := s.turns[userID]
	if turn == nil {
		turn = &sync.Mutex{}
		s.turns[userID] = turn
	}
	s.mu.Unlock()
	turn.Lock()
	defer turn.Unlock()
	if err := ctx.Err(); err != nil {
		return err // gone while waiting
	}
	err := try()
	if errors.Is(err, ErrPassphrase) {
		select {
		case <-ctx.Done():
		case <-time.After(wrongPause):
		}
	}
	return err
}

// Unlock opens the keys of a user for one login: all those that the passphrase fits.
func (s *Service) Unlock(ctx context.Context, userID, session int64, passphrase string) error {
	rows, err := s.q.PrivateKeys(ctx, userID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return ErrNotFound
	}
	before := s.unlockedKeys(userID, session)
	keys := slices.Clone(before)
	err = s.guarded(ctx, userID, func() error {
		for _, r := range rows {
			armored, err := s.box.Open(r.KeyEnc, keyContext(userID))
			if err != nil {
				return fmt.Errorf("read the key %d: %w", r.ID, err)
			}
			list, err := ReadPublic(armored, s.now)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(before, func(u Unlocked) bool { return u.Fingerprint == list[0].Fingerprint }) {
				continue
			}
			u, err := Private{Key: list[0], Armored: armored}.Unlock(passphrase, s.now)
			if errors.Is(err, ErrPassphrase) {
				continue
			} else if err != nil {
				return err
			}
			keys = append(keys, u)
		}
		if len(keys) == len(before) {
			return ErrPassphrase
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open[session] = &unlocked{userID: userID, keys: keys}
	return nil
}

// Backup returns a private key as another program can read it, with the passphrase.
func (s *Service) Backup(ctx context.Context, userID, id int64) ([]byte, error) {
	sealed, err := s.q.PrivateKey(ctx, queries.PrivateKeyParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return s.box.Open(sealed, keyContext(userID))
}

// DeleteOwn removes a key of the user. What was encrypted to it cannot be read any more.
func (s *Service) DeleteOwn(ctx context.Context, userID, id int64) error {
	keys, err := s.own(ctx, userID)
	if err != nil {
		return err
	}
	n, err := s.q.DeleteOwnKey(ctx, queries.DeleteOwnKeyParams{ID: id, UserID: userID})
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	for _, u := range s.open {
		if u.userID == userID {
			u.keys = slices.DeleteFunc(u.keys, func(k Unlocked) bool { return k.Fingerprint == keys[id].Fingerprint })
		}
	}
	s.mu.Unlock()
	s.changed(userID)
	return nil
}

// own returns the public halves of the user's keys, by id.
func (s *Service) own(ctx context.Context, userID int64) (map[int64]Key, error) {
	rows, err := s.q.OwnKeys(ctx, userID)
	out := map[int64]Key{}
	for _, r := range rows {
		list, err := ReadPublic(r.PublicKey, s.now)
		if err != nil {
			return nil, fmt.Errorf("the key %d: %w", r.ID, err)
		}
		out[r.ID] = list[0]
	}
	return out, err
}

// Own lists the keys of a user, the newest first.
func (s *Service) Own(ctx context.Context, userID, session int64) ([]Own, error) {
	rows, err := s.q.OwnKeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	keys, err := s.own(ctx, userID)
	if err != nil {
		return nil, err
	}
	open := s.unlockedKeys(userID, session)
	list := []Own{}
	for _, r := range rows {
		k, ok := keys[r.ID]
		if !ok {
			continue // deleted a moment ago
		}
		o := Own{ID: r.ID, Fingerprint: r.Fingerprint, Addresses: slices.Concat([]string{}, k.Addresses), CreatedAt: r.CreatedAt, Public: string(r.PublicKey),
			Unlocked: slices.ContainsFunc(open, func(u Unlocked) bool { return u.Fingerprint == r.Fingerprint })}
		if !k.Expires.IsZero() {
			o.Expires = db.Timestamp(k.Expires)
		}
		list = append(list, o)
	}
	return list, nil
}

// keyFor returns the newest usable key of the user for an address.
func (s *Service) keyFor(ctx context.Context, userID int64, address string) (Key, error) {
	keys, err := s.own(ctx, userID)
	if err != nil {
		return Key{}, err
	}
	var best int64
	for id, k := range keys {
		if id > best && k.Has(address) && k.CanEncrypt(s.now) {
			best = id
		}
	}
	if best == 0 {
		return Key{}, ErrNoOwnKey
	}
	return keys[best], nil
}

// --- the keys of others -------------------------------------------------------------------

type otherKey struct {
	Other
	key Key
}

func (s *Service) others(ctx context.Context, userID int64) (list []otherKey, err error) {
	rows, err := s.q.OtherKeys(ctx, userID)
	for _, r := range rows {
		o := otherKey{Other: Other{ID: r.ID, Address: r.Address, Fingerprint: r.Fingerprint, Source: Source(r.Source), Verified: r.Verified, AddedAt: r.AddedAt}}
		if keys, err := ReadPublic(r.PublicKey, s.now); err == nil {
			o.key, o.Usable = keys[0], keys[0].CanEncrypt(s.now)
		}
		list = append(list, o)
	}
	return list, err
}

// Others lists the keys of others by their addresses.
func (s *Service) Others(ctx context.Context, userID int64) ([]Other, error) {
	found, err := s.others(ctx, userID)
	list := []Other{}
	for _, o := range found {
		list = append(list, o.Other)
	}
	return list, err
}

// Changed says for which address there is another key already.
type Changed struct {
	Address string
	// Before and Now are fingerprints.
	Before, Now string
}

func (e *Changed) Error() string        { return ErrKeyChanged.Error() }
func (e *Changed) Is(target error) bool { return target == ErrKeyChanged }

// AddOthers stores the keys in a file, each for all of its addresses, or only for one. An address that has another
// key already is an error, unless the user wants to replace it: someone could have sent a wrong one.
func (s *Service) AddOthers(ctx context.Context, userID int64, data []byte, only string, source Source, replace bool) (added []string, err error) {
	keys, err := ReadPublic(data, s.now)
	if err != nil {
		return nil, err
	}
	only = strings.ToLower(only)
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		for _, k := range keys {
			if !k.CanEncrypt(s.now) {
				continue
			}
			public, err := k.Public()
			if err != nil {
				return err
			}
			for _, address := range k.Addresses {
				if only != "" && address != only || slices.Contains(added, address) {
					continue
				}
				before, err := q.OtherFingerprint(ctx, queries.OtherFingerprintParams{UserID: userID, Address: address})
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if before != "" && before != k.Fingerprint && !replace {
					return &Changed{address, before, k.Fingerprint}
				}
				if err := q.PutOtherKey(ctx, queries.PutOtherKeyParams{
					UserID: userID, Address: address, Fingerprint: k.Fingerprint, PublicKey: public, Source: string(source), AddedAt: db.Timestamp(s.now()),
				}); err != nil {
					return err
				}
				added = append(added, address)
			}
		}
		if len(added) == 0 {
			return ErrUnusable
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.changed(userID)
	return added, nil
}

// Search asks the domain of an address for its key, and stores it.
func (s *Service) Search(ctx context.Context, userID int64, address string, replace bool) error {
	data, err := s.finder.find(ctx, address)
	if err != nil {
		return err
	}
	_, err = s.AddOthers(ctx, userID, data, address, FromDomain, replace)
	if errors.Is(err, ErrNoKeyFound) || errors.Is(err, ErrUnusable) {
		return ErrNotPublished // it is for another address, for example
	}
	return err
}

// SetVerified notes whether the user has compared a fingerprint.
func (s *Service) SetVerified(ctx context.Context, userID, id int64, verified bool) error {
	n, err := s.q.SetVerified(ctx, queries.SetVerifiedParams{Verified: verified, ID: id, UserID: userID})
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	s.changed(userID)
	return err
}

// DeleteOther removes the key of someone else.
func (s *Service) DeleteOther(ctx context.Context, userID, id int64) error {
	n, err := s.q.DeleteOtherKey(ctx, queries.DeleteOtherKeyParams{ID: id, UserID: userID})
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	s.changed(userID)
	return err
}

// --- reading ----------------------------------------------------------------------------------

// State says how far an encrypted message can be read.
type State string

const (
	NotEncrypted State = ""

	Open   State = "open"
	Locked State = "locked" // the passphrase is needed
	NoKey  State = "noKey"  // it is for a key that is not here
	Broken State = "broken"
	SMIME  State = "smime" // which Scrinium does not know
)

// OtherSender means that a signature is right, but not from the one who the message says it is from.
const OtherSender Signature = "otherSender"

// Protection is what is known about an encrypted or signed message.
type Protection struct {
	State     State     `json:"state"`
	Signature Signature `json:"signature"`
	// Verified means that the user has compared the key of the signature, or that it is their own.
	Verified bool `json:"verified"`
}

// Reveal opens a message as far as this login can. The message that it gets stays as it is: others may
// read it at the same time.
func (s *Service) Reveal(ctx context.Context, userID, session int64, m *mime.Message) (*mime.Message, Protection, error) {
	var p Protection
	switch m.Envelope.Kind {
	case mime.NoEnvelope:
		return m, p, nil
	case mime.SMIME:
		return m, Protection{State: SMIME}, nil
	}
	s.mu.Lock()
	if u := s.open[session]; u != nil && u.userID == userID && u.last == m {
		r := u.lastResult
		s.mu.Unlock()
		return r.message, r.protection, nil
	}
	s.mu.Unlock()

	own, err := s.own(ctx, userID)
	if err != nil {
		return m, p, err
	}
	others, err := s.others(ctx, userID)
	if err != nil {
		return m, p, err
	}
	var known []Key
	for _, k := range own {
		known = append(known, k)
	}
	for _, o := range others {
		if o.key.entity != nil {
			known = append(known, o.key)
		}
	}
	signer := ""
	out := m
	if m.Envelope.Kind != mime.Signed {
		keys := s.unlockedKeys(userID, session)
		var d Decrypted
		switch d, err = Decrypt(m.Envelope.Data, keys, known, s.now); {
		case err == nil:
			out, p.State, p.Signature, signer = m.Unwrap(d.Data), Open, d.Signature, d.Signer
		case errors.Is(err, ErrNotForUs) && len(keys) < len(own):
			return m, Protection{State: Locked}, nil
		case errors.Is(err, ErrNotForUs):
			return m, Protection{State: NoKey}, nil
		default:
			return m, Protection{State: Broken}, nil
		}
	}
	if p.Signature == Unsigned && out.Envelope.Kind == mime.Signed {
		p.Signature, signer = Verify(out.Envelope.Data, out.Envelope.Signature, known, s.now)
	}
	if p.Signature == Valid {
		p.Signature = OtherSender
		if len(m.From) == 1 {
			from := strings.ToLower(m.From[0].Addr)
			for _, k := range own {
				if k.Fingerprint == signer && k.Has(from) {
					p.Signature, p.Verified = Valid, true
				}
			}
			for _, o := range others {
				if o.Fingerprint == signer && o.Address == from && p.Signature != Valid {
					p.Signature, p.Verified = Valid, o.Verified
				}
			}
		}
	}
	if p.State == Open {
		s.mu.Lock()
		if u := s.open[session]; u != nil && u.userID == userID {
			u.last, u.lastResult = m, revealed{out, p}
		}
		s.mu.Unlock()
	}
	return out, p, nil
}

// OpenSource returns the source of a message with what was encrypted in it, or nil if it was not encrypted or
// cannot be read. ErrLocked means that the passphrase is needed.
func (s *Service) OpenSource(ctx context.Context, userID, session int64, raw []byte) ([]byte, error) {
	m := mime.Parse(raw)
	if m.Envelope.Kind != mime.Encrypted {
		return nil, nil
	}
	own, err := s.own(ctx, userID)
	if err != nil {
		return nil, err
	}
	keys := s.unlockedKeys(userID, session)
	d, err := Decrypt(m.Envelope.Data, keys, nil, s.now)
	switch {
	case errors.Is(err, ErrNotForUs) && len(keys) < len(own):
		return nil, ErrLocked
	case err != nil:
		return nil, nil
	}
	return mime.UnwrapSource(raw, d.Data), nil
}

// Offer is a key that came with a message.
type Offer struct {
	// Part is the attachment.
	Part        string `json:"part"`
	Fingerprint string `json:"fingerprint"`
	// Another means that the user has another key for the sender.
	Another bool `json:"another"`
}

// Offered looks for a key of the sender among the attachments. It returns nil if there is none, if the user has it, or
// if they have no key of their own and so do not encrypt anything.
func (s *Service) Offered(ctx context.Context, userID int64, m *mime.Message) (*Offer, error) {
	if len(m.From) != 1 {
		return nil, nil
	}
	from := strings.ToLower(m.From[0].Addr)
	for _, p := range m.Parts {
		if p.Type != "application/pgp-keys" && !(len(p.Data) <= maxKeyFile && strings.HasSuffix(strings.ToLower(p.Name), ".asc")) {
			continue
		}
		keys, err := ReadPublic(p.Data, s.now)
		if err != nil {
			continue
		}
		i := slices.IndexFunc(keys, func(k Key) bool { return k.Has(from) && k.CanEncrypt(s.now) })
		if i < 0 {
			continue
		}
		own, err := s.own(ctx, userID)
		if err != nil || len(own) == 0 {
			return nil, err
		}
		for _, k := range own {
			if k.Fingerprint == keys[i].Fingerprint {
				return nil, nil
			}
		}
		before, err := s.q.OtherFingerprint(ctx, queries.OtherFingerprintParams{UserID: userID, Address: from})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if before == keys[i].Fingerprint {
			return nil, nil
		}
		return &Offer{Part: p.ID, Fingerprint: keys[i].Fingerprint, Another: before != ""}, nil
	}
	return nil, nil
}

// --- writing ------------------------------------------------------------------------------------

// Wish is what the user wants for a message.
type Wish struct {
	From          string // the address
	To            []string
	Encrypt, Sign bool
}

// Sealer returns how a message goes out, and the user's public key, which belongs to it: without that, nobody could answer.
// It also encrypts to the user, for the copy in the Sent folder.
func (s *Service) Sealer(ctx context.Context, userID, session int64, w Wish) (mime.Seal, mime.Attachment, error) {
	var seal mime.Seal
	own, err := s.keyFor(ctx, userID, w.From)
	if err != nil {
		return seal, mime.Attachment{}, err
	}
	public, err := own.Public()
	if err != nil {
		return seal, mime.Attachment{}, err
	}
	enclosed := mime.Attachment{Name: "OpenPGP_0x" + own.Fingerprint[len(own.Fingerprint)-16:] + ".asc", Type: "application/pgp-keys", Data: public}
	var signer *Unlocked
	if w.Sign {
		open := s.unlockedKeys(userID, session)
		i := slices.IndexFunc(open, func(u Unlocked) bool { return u.Fingerprint == own.Fingerprint })
		if i < 0 {
			return seal, enclosed, ErrLocked
		}
		signer = &open[i]
	}
	if !w.Encrypt {
		seal.Sign = func(data []byte) ([]byte, string, error) { return Sign(data, *signer, s.now) }
		return seal, enclosed, nil
	}
	others, err := s.others(ctx, userID)
	if err != nil {
		return seal, enclosed, err
	}
	mine, err := s.own(ctx, userID)
	if err != nil {
		return seal, enclosed, err
	}
	to := []Key{own}
	var missing []string
	for _, address := range w.To {
		address = strings.ToLower(address)
		if i := slices.IndexFunc(others, func(o otherKey) bool { return o.Address == address && o.Usable }); i >= 0 {
			to = append(to, others[i].key)
			continue
		}
		found := false
		for _, k := range mine { // to oneself
			if !found && k.Has(address) && k.CanEncrypt(s.now) {
				to, found = append(to, k), true
			}
		}
		if !found {
			missing = append(missing, address)
		}
	}
	if len(missing) > 0 {
		return seal, enclosed, invalid.New(phrase.NoKeyForRecipients.Say(strings.Join(missing, ", ")))
	}
	slices.SortFunc(to, func(a, b Key) int { return strings.Compare(a.Fingerprint, b.Fingerprint) })
	to = slices.CompactFunc(to, func(a, b Key) bool { return a.Fingerprint == b.Fingerprint })
	seal.Encrypt = func(data []byte) ([]byte, error) { return Encrypt(data, to, signer, s.now) }
	return seal, enclosed, nil
}

// DraftSealer encrypts the copy of a draft on the mail server to nobody but its user. That works at any time: it
// needs no passphrase.
func (s *Service) DraftSealer(ctx context.Context, userID int64, from string) (mime.Seal, error) {
	own, err := s.keyFor(ctx, userID, from)
	if err != nil {
		return mime.Seal{}, err
	}
	return mime.Seal{Encrypt: func(data []byte) ([]byte, error) { return Encrypt(data, []Key{own}, nil, s.now) }}, nil
}
