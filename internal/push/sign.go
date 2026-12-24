package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"sync"
	"time"
)

const (
	// Push services allow a day at most.
	tokenLifetime = 12 * time.Hour
	// Apple does not want a new one more than once an hour.
	tokenReuse = 6 * time.Hour
	maxTokens  = 100
)

var encoding = base64.RawURLEncoding

// signer proves to push services that messages come from the server the user
// has allowed to send them (VAPID, RFC 8292).
type signer struct {
	key *ecdsa.PrivateKey

	mu     sync.Mutex
	tokens map[[2]string]token // by push service and contact
}

type token struct {
	text string
	made time.Time
}

func newSigner() (*signer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &signer{key: key, tokens: map[[2]string]token{}}, nil
}

func parseSigner(raw []byte) (*signer, error) {
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, err
	}
	return &signer{key: key, tokens: map[[2]string]token{}}, nil
}

// publicKey is what browsers need to accept messages from this server only.
func (s *signer) publicKey() (string, error) {
	raw, err := s.key.PublicKey.Bytes()
	return encoding.EncodeToString(raw), err
}

// header returns the value of Authorization. contact is a web address where the
// push service finds out who is sending.
func (s *signer) header(endpoint *url.URL, contact string, now time.Time) (string, error) {
	service := endpoint.Scheme + "://" + endpoint.Host
	public, err := s.publicKey()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := [2]string{service, contact}
	t, ok := s.tokens[id]
	if !ok || now.Sub(t.made) > tokenReuse || now.Before(t.made) {
		claims, err := json.Marshal(map[string]any{"aud": service, "exp": now.Add(tokenLifetime).Unix(), "sub": contact})
		if err != nil {
			return "", err
		}
		text := encoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + encoding.EncodeToString(claims)
		hash := sha256.Sum256([]byte(text))
		r, v, err := ecdsa.Sign(rand.Reader, s.key, hash[:])
		if err != nil {
			return "", err
		}
		signature := make([]byte, 64)
		r.FillBytes(signature[:32])
		v.FillBytes(signature[32:])
		if len(s.tokens) >= maxTokens {
			clear(s.tokens)
		}
		t = token{text + "." + encoding.EncodeToString(signature), now}
		s.tokens[id] = t
	}
	return "vapid t=" + t.text + ", k=" + public, nil
}
