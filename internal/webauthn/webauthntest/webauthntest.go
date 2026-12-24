// Package webauthntest is an authenticator in software, together with the
// browser in front of it. Tests can make it lie.
package webauthntest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/juggle55/scrinium/internal/webauthn"
)

// Passkey is a key on a device.
type Passkey struct {
	ID        []byte
	Algorithm webauthn.Algorithm
	Handle    []byte // of the user
	Counter   uint32

	t   testing.TB
	key crypto.Signer
}

// Answer is what is signed. Tests change it before that.
type Answer struct {
	Client map[string]any
	RPID   string
	Flags  byte
	// Cut shortens the authenticator data to so many bytes, if it is not 0.
	Cut int
}

// The usual flags: present, verified, may be backed up and is.
const Flags = 0b0001_1101

// New makes a key.
func New(t testing.TB, a webauthn.Algorithm) *Passkey {
	t.Helper()
	p := &Passkey{ID: make([]byte, 20), Algorithm: a, t: t}
	rand.Read(p.ID) //nolint:errcheck
	var err error
	switch a {
	case webauthn.ES256:
		p.key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case webauthn.RS256:
		p.key, err = rsa.GenerateKey(rand.Reader, 2048)
	case webauthn.Ed25519:
		_, p.key, err = ed25519.GenerateKey(rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func answer(kind string, party webauthn.Party, challenge []byte, change []func(*Answer)) (client, data []byte, a Answer) {
	a = Answer{RPID: party.ID, Flags: Flags, Client: map[string]any{
		"type": kind, "challenge": base64.RawURLEncoding.EncodeToString(challenge), "origin": party.Origin, "crossOrigin": false}}
	for _, f := range change {
		f(&a)
	}
	client, _ = json.Marshal(a.Client)
	hash := sha256.Sum256([]byte(a.RPID))
	return client, append(hash[:], a.Flags), a
}

func (a Answer) cut(data []byte) []byte {
	if a.Cut > 0 {
		return data[:a.Cut]
	}
	return data
}

// Register answers navigator.credentials.create().
func (p *Passkey) Register(party webauthn.Party, challenge []byte, change ...func(*Answer)) webauthn.Registration {
	p.t.Helper()
	client, data, a := answer("webauthn.create", party, challenge, change)
	data[len(data)-1] |= 1 << 6 // with the key
	data = binary.BigEndian.AppendUint32(data, p.Counter)
	data = append(data, make([]byte, 16)...)
	data = binary.BigEndian.AppendUint16(data, uint16(len(p.ID)))
	data = append(append(data, p.ID...), 0xa5) // the CBOR that nobody reads
	der, err := x509.MarshalPKIXPublicKey(p.key.Public())
	if err != nil {
		p.t.Fatal(err)
	}
	return webauthn.Registration{ID: p.ID, ClientData: client, AuthenticatorData: a.cut(data), PublicKey: der, Algorithm: p.Algorithm}
}

// Use answers navigator.credentials.get().
func (p *Passkey) Use(party webauthn.Party, challenge []byte, change ...func(*Answer)) webauthn.Assertion {
	p.t.Helper()
	client, data, a := answer("webauthn.get", party, challenge, change)
	data = a.cut(binary.BigEndian.AppendUint32(data, p.Counter))
	hash := sha256.Sum256(client)
	return webauthn.Assertion{ID: p.ID, ClientData: client, AuthenticatorData: data, UserHandle: p.Handle, Signature: p.Sign(append(data[:len(data):len(data)], hash[:]...))}
}

// Sign signs anything with the key.
func (p *Passkey) Sign(message []byte) []byte {
	p.t.Helper()
	options := crypto.SignerOpts(crypto.SHA256)
	hash := sha256.Sum256(message)
	digest := hash[:]
	if p.Algorithm == webauthn.Ed25519 {
		options, digest = crypto.Hash(0), message
	}
	signature, err := p.key.Sign(rand.Reader, digest, options)
	if err != nil {
		p.t.Fatal(err)
	}
	return signature
}
