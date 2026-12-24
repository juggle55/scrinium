package push

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

const (
	recordSize = 4096
	tagSize    = 16
	// Texts are padded to a multiple of this, so that the push service cannot
	// tell long subjects from short ones.
	padTo = 1024
	// maxText keeps the whole body below 2.7 kB. Mozilla allows no more for some
	// Android phones, everyone else 4 kB.
	maxText = 2*padTo - 1
)

var errTooLong = errors.New("notification too long")

// encrypt makes a message that only the browser with these keys can read (RFC
// 8291).
func encrypt(text, browserKey, authSecret []byte) ([]byte, error) {
	if len(text) > maxText {
		return nil, errTooLong
	}
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	rand.Read(salt) //nolint:errcheck // never fails, see crypto/rand
	padding := (padTo - (len(text)+1)%padTo) % padTo
	return seal(text, padding, browserKey, authSecret, key, salt)
}

func seal(text []byte, padding int, browserKey, authSecret []byte, key *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	browser, err := ecdh.P256().NewPublicKey(browserKey)
	if err != nil {
		return nil, err
	}
	shared, err := key.ECDH(browser)
	if err != nil {
		return nil, err
	}
	public := key.PublicKey().Bytes()

	// RFC 8291, section 3.4
	secret, err := hkdf.Key(sha256.New, shared, authSecret, "WebPush: info\x00"+string(browserKey)+string(public), 32)
	if err != nil {
		return nil, err
	}
	// RFC 8188, section 2.2
	contentKey, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(contentKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(public)))
	out = append(out, public...)
	record := append(append([]byte{}, text...), 2) // the last record, there is only one
	record = append(record, make([]byte, padding)...)
	return aead.Seal(out, nonce, record, nil), nil
}
