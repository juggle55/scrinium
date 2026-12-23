// Package secrets encrypts stored credentials with a key that lives outside
// the database.
package secrets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A sealed value is: version (1 byte), key id (4 bytes), nonce (12 bytes),
// ciphertext with tag. Version and key id are there so that keys can be
// rotated later.
const (
	version   = 1
	keySize   = 32
	keyIDSize = 4
	nonceSize = 12
	headerLen = 1 + keyIDSize
)

var (
	ErrNoKey     = errors.New("no secret key configured")
	ErrOtherKey  = errors.New("value was encrypted with another key")
	ErrMalformed = errors.New("encrypted value is damaged or belongs elsewhere")
)

// Box seals and opens values with AES-256-GCM. A nil Box is valid and
// answers every call with ErrNoKey.
type Box struct {
	aead   cipher.AEAD
	header []byte
}

// New returns a Box for a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("key has %d bytes, want %d", len(key), keySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// The id only tells keys apart. Hashing keeps it from revealing key bytes.
	id := sha256.Sum256(append([]byte("scrinium key id:"), key...))
	return &Box{aead: aead, header: append([]byte{version}, id[:keyIDSize]...)}, nil
}

// Load reads a key file as written by GenerateKey.
func Load(path string) (*Box, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(content)))
	if err != nil {
		// Leave the cause out, it could quote parts of the key.
		return nil, fmt.Errorf("%s does not contain a base64 key, create one with: scrinium keygen", path)
	}
	box, err := New(key)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return box, nil
}

// Exposed reports whether other users can read a key file. Below /run it does
// not count: container runtimes put secrets there, readable for everyone inside
// the container.
func Exposed(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&0o044 != 0 && !strings.HasPrefix(filepath.Clean(path), "/run/")
}

// GenerateKey returns a new random key, base64-encoded.
func GenerateKey() string {
	key := make([]byte, keySize)
	rand.Read(key) //nolint:errcheck // never fails, see crypto/rand
	return base64.StdEncoding.EncodeToString(key)
}

// Seal encrypts plaintext. context names the place the value is stored, for
// example "account:42:secret"; Open needs the same context, so a sealed value
// cannot be moved to another row.
func (b *Box) Seal(plaintext []byte, context string) ([]byte, error) {
	if b == nil {
		return nil, ErrNoKey
	}
	nonce := make([]byte, nonceSize)
	rand.Read(nonce) //nolint:errcheck // never fails, see crypto/rand
	out := append(bytes.Clone(b.header), nonce...)
	return b.aead.Seal(out, nonce, plaintext, []byte(context)), nil
}

// Open decrypts a value made by Seal.
func (b *Box) Open(sealed []byte, context string) ([]byte, error) {
	if b == nil {
		return nil, ErrNoKey
	}
	if len(sealed) < headerLen+nonceSize+b.aead.Overhead() || sealed[0] != version {
		return nil, ErrMalformed
	}
	if !b.Matches(sealed) {
		return nil, ErrOtherKey
	}
	nonce, ciphertext := sealed[headerLen:headerLen+nonceSize], sealed[headerLen+nonceSize:]
	plaintext, err := b.aead.Open(nil, nonce, ciphertext, []byte(context))
	if err != nil {
		return nil, ErrMalformed
	}
	return plaintext, nil
}

// Matches reports whether a value was sealed with this Box's key, without
// decrypting it.
func (b *Box) Matches(sealed []byte) bool {
	return b != nil && bytes.HasPrefix(sealed, b.header)
}
