// Package pgp encrypts, decrypts and signs mail with OpenPGP (RFC 9580, and RFC 4880 for the
// programs that know nothing newer), and has the keys for that.
package pgp

import (
	"bytes"
	"crypto"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	pgperrors "github.com/ProtonMail/go-crypto/openpgp/errors"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/ProtonMail/go-crypto/openpgp/s2k"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"

	"github.com/juggle55/scrinium/internal/mail/mime"
)

const (
	maxKeyFile   = 1 << 20   // bytes. Keys with many signatures of others can be large
	maxKeys      = 50        // in one file
	maxPlaintext = 100 << 20 // bytes. A small message can become a large one, because of compression
)

var (
	// ErrNoKeyFound means that a file has no key of the kind that was asked for.
	ErrNoKeyFound = errors.New("there is no key in it")
	// ErrPassphrase means that a passphrase does not open a key.
	ErrPassphrase = errors.New("wrong passphrase")
	// ErrNotForUs means that a message was encrypted to other keys.
	ErrNotForUs = errors.New("the message is encrypted to another key")
	// ErrBroken means that a message was damaged or changed, or uses something that is not safe any more.
	ErrBroken = errors.New("the message cannot be decrypted")
	// ErrUnusable means that a key has expired, was revoked, or cannot encrypt.
	ErrUnusable = errors.New("the key cannot be used for encrypting")
)

// settings are for everything that is made here. All programs understand keys of version 4 on Curve25519.
func settings(now func() time.Time) *packet.Config {
	limit := int64(maxPlaintext)
	return &packet.Config{
		Time: now, DefaultHash: crypto.SHA512, DefaultCipher: packet.CipherAES256, Algorithm: packet.PubKeyAlgoEdDSA, Curve: packet.Curve25519,
		// As slow as the format allows, for a key that someone has stolen.
		S2KConfig:                  &s2k.Config{S2KMode: s2k.IteratedSaltedS2K, Hash: crypto.SHA256, S2KCount: 65011712},
		MaxDecompressedMessageSize: &limit,
	}
}

// Key is a public key.
type Key struct {
	Fingerprint string   // in capital letters, without spaces
	Addresses   []string // in small letters, without those that were revoked
	Expires     time.Time

	entity *openpgp.Entity
}

func keyOf(e *openpgp.Entity, now func() time.Time) Key {
	c := settings(now)
	k := Key{Fingerprint: strings.ToUpper(hex.EncodeToString(e.PrimaryKey.Fingerprint)), entity: e}
	for _, i := range e.Identities {
		if i.Revoked(nil, now(), c) {
			continue
		}
		address := i.UserId.Email
		if address == "" && !strings.ContainsAny(i.UserId.Id, " <>") { // only an address
			address = i.UserId.Id
		}
		address = strings.ToLower(strings.TrimSpace(address))
		if list, err := mime.ParseAddresses(address); err == nil && len(list) == 1 && !slices.Contains(k.Addresses, address) {
			k.Addresses = append(k.Addresses, address)
		}
	}
	slices.Sort(k.Addresses) // identities are in a map
	if s, err := e.PrimarySelfSignature(now(), c); err == nil && s.KeyLifetimeSecs != nil && *s.KeyLifetimeSecs > 0 {
		k.Expires = e.PrimaryKey.CreationTime.Add(time.Duration(*s.KeyLifetimeSecs) * time.Second)
	}
	return k
}

// CanEncrypt reports whether something can be encrypted to a key now.
func (k Key) CanEncrypt(now func() time.Time) bool {
	_, ok := k.entity.EncryptionKey(now(), settings(now))
	return ok
}

// Has reports whether a key belongs to an address.
func (k Key) Has(address string) bool { return slices.Contains(k.Addresses, strings.ToLower(address)) }

// Public returns the public key as others need it.
func (k Key) Public() ([]byte, error) {
	return armored(openpgp.PublicKeyType, k.entity.Serialize)
}

func armored(kind string, write func(io.Writer) error) ([]byte, error) {
	var out bytes.Buffer
	w, err := armor.Encode(&out, kind, nil)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(write(w), w.Close()); err != nil {
		return nil, err
	}
	return append(out.Bytes(), '\n'), nil
}

// readEntities reads all keys in a file, armored or not. An armored one can have text around it, and several blocks.
func readEntities(data []byte) (list openpgp.EntityList, err error) {
	if len(data) > maxKeyFile {
		return nil, ErrNoKeyFound
	}
	if !bytes.Contains(data, []byte("-----BEGIN PGP")) {
		if list, err = openpgp.ReadKeyRing(bytes.NewReader(data)); err != nil || len(list) == 0 {
			return nil, ErrNoKeyFound
		}
	}
	for rest := data; len(list) < maxKeys; {
		at := bytes.Index(rest, []byte("-----BEGIN PGP"))
		if at < 0 {
			break
		}
		next := rest[at:]
		if end := bytes.Index(next[1:], []byte("-----BEGIN PGP")); end >= 0 {
			next = next[:end+1]
		}
		rest = rest[at+len(next):]
		if some, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(next)); err == nil {
			list = append(list, some...)
		}
	}
	if len(list) == 0 {
		return nil, ErrNoKeyFound
	}
	return list[:min(len(list), maxKeys)], nil
}

// ReadPublic returns the public keys in a file. Those that are private count as well, but only their public half
// is ever used: some people send the wrong file.
func ReadPublic(data []byte, now func() time.Time) ([]Key, error) {
	list, err := readEntities(data)
	if err != nil {
		return nil, err
	}
	var keys []Key
	for _, e := range list {
		public, err := onlyPublic(e)
		if err != nil {
			continue
		}
		keys = append(keys, keyOf(public, now))
	}
	if len(keys) == 0 {
		return nil, ErrNoKeyFound
	}
	return keys, nil
}

// onlyPublic writes and reads a key, after which nothing private is in it.
func onlyPublic(e *openpgp.Entity) (*openpgp.Entity, error) {
	var out bytes.Buffer
	if err := e.Serialize(&out); err != nil {
		return nil, err
	}
	return openpgp.ReadEntity(packet.NewReader(&out))
}

// Private is a private key as it is stored: only the passphrase opens it.
type Private struct {
	Key
	Armored []byte
}

// Unlocked is a private key that can be used. It is only ever in memory.
type Unlocked struct{ Key }

// Generate makes a key for addresses.
func Generate(name string, addresses []string, passphrase string, now func() time.Time) (p Private, err error) {
	c := settings(now)
	e, err := openpgp.NewEntity(plainName(name), "", addresses[0], c)
	if err != nil {
		return p, err
	}
	for _, a := range addresses[1:] {
		if err := e.AddUserId(plainName(name), "", a, c); err != nil {
			return p, err
		}
	}
	return protect(e, passphrase, now)
}

// plainName leaves out what has a meaning in the id of a user.
func plainName(name string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if strings.ContainsRune("()<>\x00", r) || r < ' ' {
			return ' '
		}
		return r
	}, name)), " ")
}

// protect locks a key with a passphrase, and returns it as it is stored.
func protect(e *openpgp.Entity, passphrase string, now func() time.Time) (p Private, err error) {
	c := settings(now)
	if err := e.EncryptPrivateKeys([]byte(passphrase), c); err != nil {
		return p, err
	}
	if p.Armored, err = armored(openpgp.PrivateKeyType, func(w io.Writer) error { return e.SerializePrivateWithoutSigning(w, c) }); err != nil {
		return p, err
	}
	public, err := onlyPublic(e)
	if err != nil {
		return p, err
	}
	p.Key = keyOf(public, now)
	return p, nil
}

// ReadPrivate reads a private key from another program. The passphrase is that of the key. If it has none, it gets this one.
func ReadPrivate(data []byte, passphrase string, now func() time.Time) (p Private, err error) {
	list, err := readEntities(data)
	if err != nil {
		return p, err
	}
	i := slices.IndexFunc(list, func(e *openpgp.Entity) bool { return e.PrivateKey != nil })
	if i < 0 {
		return p, ErrNoKeyFound
	}
	e := list[i]
	if err := unlock(e, passphrase); err != nil {
		return p, err
	}
	return protect(e, passphrase, now)
}

func unlock(e *openpgp.Entity, passphrase string) error {
	if e.PrivateKey.Dummy() {
		return ErrNoKeyFound // it is on a card, or was left out
	}
	if err := e.DecryptPrivateKeys([]byte(passphrase)); err != nil {
		return ErrPassphrase
	}
	return nil
}

// Unlock opens a stored key.
func (p Private) Unlock(passphrase string, now func() time.Time) (u Unlocked, err error) {
	list, err := readEntities(p.Armored)
	if err != nil {
		return u, err
	}
	if err := unlock(list[0], passphrase); err != nil {
		return u, err
	}
	return Unlocked{keyOf(list[0], now)}, nil
}

// --- messages ---------------------------------------------------------------------------

// Signature says what is known about a signature.
type Signature string

const (
	Unsigned Signature = ""
	// Valid means that the key is one that was given, and nothing was changed.
	Valid Signature = "valid"
	// Unknown means that nobody knows the key.
	Unknown Signature = "unknown"
	// Outdated means that the key or the signature had expired, or the key was revoked.
	Outdated Signature = "outdated"
	// Wrong means that the message is not the one that was signed.
	Wrong Signature = "wrong"
)

// Decrypted is what was in a message.
type Decrypted struct {
	Data      []byte
	Signature Signature
	Signer    string // the fingerprint, if the signature is valid
}

// Decrypt opens a message with one of the keys. known are those that signatures are compared with.
func Decrypt(data []byte, keys []Unlocked, known []Key, now func() time.Time) (d Decrypted, err error) {
	var ring openpgp.EntityList
	for _, k := range keys {
		ring = append(ring, k.entity)
	}
	for _, k := range known {
		ring = append(ring, k.entity)
	}
	var in io.Reader = bytes.NewReader(data)
	if at := bytes.Index(data, []byte("-----BEGIN PGP MESSAGE")); at >= 0 {
		block, err := armor.Decode(bytes.NewReader(data[at:]))
		if err != nil {
			return d, ErrBroken
		}
		in = block.Body
	}
	m, err := openpgp.ReadMessage(in, ring, nil, settings(now))
	if errors.Is(err, pgperrors.ErrKeyIncorrect) {
		return d, ErrNotForUs
	}
	if err != nil || !m.IsEncrypted {
		return d, ErrBroken
	}
	// Whether something was changed is only known at the end. Nothing of it is used before that.
	plain, err := io.ReadAll(io.LimitReader(m.UnverifiedBody, maxPlaintext+1))
	if err != nil || len(plain) > maxPlaintext {
		return d, ErrBroken
	}
	d.Data = plain
	d.Signature, d.Signer = judge(m)
	return d, nil
}

// Verify checks a signature that is next to what was signed.
func Verify(data, signature []byte, known []Key, now func() time.Time) (Signature, string) {
	var ring openpgp.EntityList
	for _, k := range known {
		ring = append(ring, k.entity)
	}
	var in io.Reader = bytes.NewReader(signature)
	if at := bytes.Index(signature, []byte("-----BEGIN PGP SIGNATURE")); at >= 0 {
		block, err := armor.Decode(bytes.NewReader(signature[at:]))
		if err != nil {
			return Wrong, ""
		}
		in = block.Body
	}
	m, err := openpgp.VerifyDetachedSignatureReader(ring, bytes.NewReader(data), in, settings(now))
	if err != nil {
		return Wrong, ""
	}
	if _, err := io.Copy(io.Discard, m.UnverifiedBody); err != nil {
		return Wrong, ""
	}
	return judge(m)
}

func judge(m *openpgp.MessageDetails) (Signature, string) {
	switch err := m.SignatureError; {
	case !m.IsSigned && len(m.SignatureCandidates) == 0:
		return Unsigned, ""
	case errors.Is(err, pgperrors.ErrUnknownIssuer):
		return Unknown, ""
	case errors.Is(err, pgperrors.ErrKeyExpired), errors.Is(err, pgperrors.ErrSignatureExpired), errors.Is(err, pgperrors.ErrKeyRevoked):
		return Outdated, ""
	case err != nil || m.SignedBy == nil || !m.IsVerified:
		return Wrong, ""
	}
	return Valid, strings.ToUpper(hex.EncodeToString(m.SignedBy.Entity.PrimaryKey.Fingerprint))
}

// Encrypt writes a message to keys, and signs it if there is a signer.
func Encrypt(data []byte, to []Key, signer *Unlocked, now func() time.Time) ([]byte, error) {
	var ring, signers openpgp.EntityList
	for _, k := range to {
		if !k.CanEncrypt(now) {
			return nil, ErrUnusable
		}
		ring = append(ring, k.entity)
	}
	if signer != nil {
		signers = append(signers, signer.entity)
	}
	return armored(openpgp.MessageType, func(out io.Writer) error {
		w, err := openpgp.Encrypt(out, ring, nil, signers, nil, settings(now))
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return errors.Join(err, w.Close())
	})
}

// Sign returns a signature for data, and the name of its hash as mail needs it.
func Sign(data []byte, signer Unlocked, now func() time.Time) (signature []byte, hash string, err error) {
	var raw bytes.Buffer
	if err := openpgp.DetachSign(&raw, []*openpgp.Entity{signer.entity}, bytes.NewReader(data), settings(now)); err != nil {
		return nil, "", err
	}
	p, err := packet.Read(bytes.NewReader(raw.Bytes()))
	if err != nil {
		return nil, "", err
	}
	s, ok := p.(*packet.Signature)
	if !ok {
		return nil, "", errors.New("the signature is something else")
	}
	hash = "pgp-" + strings.ToLower(strings.ReplaceAll(s.Hash.String(), "-", ""))
	signature, err = armored(openpgp.SignatureType, func(w io.Writer) error { _, err := w.Write(raw.Bytes()); return err })
	return signature, hash, err
}
