// Package webauthn checks passkeys (W3C Web Authentication Level 3, sections
// 7.1 and 7.2). It keeps nothing: challenges and passkeys are up to the caller.
//
// Nothing has to be read as CBOR: browsers hand out the key in the ordinary form
// and the authenticator data by itself, and nobody asks for an attestation. So
// it is not known which device a passkey is on, and it does not matter.
package webauthn

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
)

// ErrRefused is behind every failed check. What it wraps is for the log and names
// no keys.
var ErrRefused = errors.New("the passkey is refused")

func refuse(why string) error { return fmt.Errorf("%w: %s", ErrRefused, why) }

// Algorithm is how a passkey signs, with the numbers of COSE.
type Algorithm int

const (
	ES256   Algorithm = -7
	Ed25519 Algorithm = -8
	RS256   Algorithm = -257
)

// Algorithms are those to offer, the best first.
var Algorithms = []Algorithm{Ed25519, ES256, RS256}

const (
	maxCredentialID = 1023
	maxClientData   = 4 << 10
	minRSA, maxRSA  = 2048, 8192 // bits
)

// Party is Scrinium as passkeys see it.
type Party struct {
	// ID is the domain. A passkey belongs to it for good.
	ID string
	// Origin is the address of the pages, such as https://mail.example.org.
	Origin string
}

var (
	// ErrIPAddress means that there cannot be passkeys, because they need a domain.
	ErrIPAddress = errors.New("passkeys do not work with an IP address")
	// ErrInsecure is the same for an address without https.
	ErrInsecure = errors.New("passkeys need https")
)

// NewParty returns the party for an origin.
func NewParty(origin string) (Party, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return Party{}, errors.New("not an origin")
	}
	host := strings.ToLower(u.Hostname())
	if _, err := netip.ParseAddr(host); err == nil {
		return Party{}, ErrIPAddress
	}
	local := host == "localhost" || strings.HasSuffix(host, ".localhost")
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return Party{}, ErrInsecure
	}
	address := host
	if port := u.Port(); port != "" && !(u.Scheme == "https" && port == "443") && !(u.Scheme == "http" && port == "80") {
		address += ":" + port
	}
	return Party{ID: host, Origin: u.Scheme + "://" + address}, nil
}

// Bytes are sent in base64url without padding.
type Bytes []byte

func (b Bytes) MarshalText() ([]byte, error) {
	return []byte(base64.RawURLEncoding.EncodeToString(b)), nil
}

func (b *Bytes) UnmarshalText(text []byte) (err error) {
	*b, err = base64.RawURLEncoding.Strict().DecodeString(string(text))
	return err
}

// Registration is what a browser says about a new passkey.
type Registration struct {
	ID                Bytes `json:"id"`
	ClientData        Bytes `json:"clientData"`
	AuthenticatorData Bytes `json:"authenticatorData"`
	// PublicKey is a DER SubjectPublicKeyInfo.
	PublicKey Bytes     `json:"publicKey"`
	Algorithm Algorithm `json:"algorithm"`
}

// Assertion is what a browser says when a passkey is used.
type Assertion struct {
	ID                Bytes `json:"id"`
	ClientData        Bytes `json:"clientData"`
	AuthenticatorData Bytes `json:"authenticatorData"`
	Signature         Bytes `json:"signature"`
	// UserHandle says whose passkey it is.
	UserHandle Bytes `json:"userHandle"`
}

// Credential is what has to be kept of a passkey.
type Credential struct {
	ID        []byte
	PublicKey []byte
	Algorithm Algorithm
	Counter   uint32
}

// Challenge returns the challenge that an answer claims to be for. It is not
// checked yet, only good for looking it up.
func Challenge(clientData []byte) ([]byte, error) {
	c, err := readClientData(clientData)
	return c.challenge, err
}

type clientData struct {
	kind, origin string
	challenge    []byte
	embedded     bool // in a page of someone else
}

func readClientData(raw []byte) (c clientData, err error) {
	if len(raw) > maxClientData {
		return c, refuse("the client data are too long")
	}
	// Names count exactly here, unlike in a struct.
	var fields map[string]any
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &fields) != nil {
		return c, refuse("the client data are not JSON")
	}
	c.kind, _ = fields["type"].(string)
	c.origin, _ = fields["origin"].(string)
	text, _ := fields["challenge"].(string)
	if c.challenge, err = base64.RawURLEncoding.Strict().DecodeString(text); err != nil || len(c.challenge) == 0 {
		return c, refuse("no challenge")
	}
	crossOrigin, there := fields["crossOrigin"]
	_, top := fields["topOrigin"]
	c.embedded = there && crossOrigin != false || top
	return c, nil
}

// check compares the client data. challenge is the one that was given out.
func (p Party) check(raw []byte, kind string, challenge []byte) error {
	c, err := readClientData(raw)
	switch {
	case err != nil:
		return err
	case c.kind != kind:
		return refuse("wrong type")
	case len(challenge) == 0 || subtle.ConstantTimeCompare(c.challenge, challenge) != 1:
		return refuse("wrong challenge")
	case c.origin != p.Origin:
		return refuse("wrong origin")
	case c.embedded:
		return refuse("used inside of another page")
	}
	return nil
}

const (
	flagPresent    = 1 << 0
	flagVerified   = 1 << 2
	flagEligible   = 1 << 3 // for a backup
	flagBackedUp   = 1 << 4
	flagCredential = 1 << 6 // a new one follows

	headLength = sha256.Size + 1 + 4
)

// head reads the start of the authenticator data and compares it. rest is what
// follows.
func (p Party) head(data []byte) (flags byte, counter uint32, rest []byte, err error) {
	if len(data) < headLength {
		return 0, 0, nil, refuse("the authenticator data are too short")
	}
	want := sha256.Sum256([]byte(p.ID))
	flags = data[sha256.Size]
	switch {
	case subtle.ConstantTimeCompare(data[:sha256.Size], want[:]) != 1:
		return 0, 0, nil, refuse("for another domain")
	case flags&flagPresent == 0:
		return 0, 0, nil, refuse("nobody was present")
	case flags&flagVerified == 0:
		return 0, 0, nil, refuse("the user was not verified")
	case flags&flagBackedUp != 0 && flags&flagEligible == 0:
		return 0, 0, nil, refuse("contradictory flags")
	}
	return flags, binary.BigEndian.Uint32(data[sha256.Size+1:]), data[headLength:], nil
}

// Register checks a new passkey.
func (p Party) Register(r Registration, challenge []byte) (Credential, error) {
	if err := p.check(r.ClientData, "webauthn.create", challenge); err != nil {
		return Credential{}, err
	}
	flags, counter, rest, err := p.head(r.AuthenticatorData)
	if err != nil {
		return Credential{}, err
	}
	// The model (16 bytes), the length of the id, the id, the key.
	if flags&flagCredential == 0 || len(rest) < 18 {
		return Credential{}, refuse("no new passkey in it")
	}
	length := int(binary.BigEndian.Uint16(rest[16:]))
	if len(r.ID) == 0 || length > maxCredentialID || len(rest) <= 18+length || !bytes.Equal(rest[18:18+length], r.ID) {
		return Credential{}, refuse("wrong id")
	}
	if _, err := readKey(r.PublicKey, r.Algorithm); err != nil {
		return Credential{}, err
	}
	return Credential{ID: r.ID, PublicKey: r.PublicKey, Algorithm: r.Algorithm, Counter: counter}, nil
}

// Verify checks that a passkey was used. The caller has found it by its id, and
// has compared whose it is. copied means that the counter did not go up, so
// that there may be another copy of the key.
func (p Party) Verify(a Assertion, c Credential, challenge []byte) (counter uint32, copied bool, err error) {
	if !bytes.Equal(a.ID, c.ID) || len(c.ID) == 0 {
		return 0, false, refuse("another passkey")
	}
	if err := p.check(a.ClientData, "webauthn.get", challenge); err != nil {
		return 0, false, err
	}
	_, counter, _, err = p.head(a.AuthenticatorData)
	if err != nil {
		return 0, false, err
	}
	key, err := readKey(c.PublicKey, c.Algorithm)
	if err != nil {
		return 0, false, err
	}
	hash := sha256.Sum256(a.ClientData)
	if !signed(key, append(bytes.Clone(a.AuthenticatorData), hash[:]...), a.Signature) {
		return 0, false, refuse("wrong signature")
	}
	return counter, (counter != 0 || c.Counter != 0) && counter <= c.Counter, nil
}

// readKey returns a key that fits the algorithm. x509 makes sure that a point is
// on its curve.
func readKey(der []byte, a Algorithm) (crypto.PublicKey, error) {
	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, refuse("the key cannot be read")
	}
	ok := false
	switch k := key.(type) {
	case *ecdsa.PublicKey:
		ok = a == ES256 && k.Curve == elliptic.P256()
	case ed25519.PublicKey:
		ok = a == Ed25519
	case *rsa.PublicKey:
		ok = a == RS256 && k.N.BitLen() >= minRSA && k.N.BitLen() <= maxRSA
	}
	if !ok {
		return nil, refuse("the key does not fit the algorithm")
	}
	return key, nil
}

func signed(key crypto.PublicKey, data, signature []byte) bool {
	hash := sha256.Sum256(data)
	switch k := key.(type) {
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(k, hash[:], signature)
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(k, crypto.SHA256, hash[:], signature) == nil
	case ed25519.PublicKey:
		return ed25519.Verify(k, data, signature)
	}
	return false
}
