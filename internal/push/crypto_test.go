package push

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"
)

func raw(t *testing.T, text string) []byte {
	t.Helper()
	b, err := encoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The example in RFC 8291, section 5 and appendix A.
func TestEncryptionExample(t *testing.T) {
	t.Parallel()
	key, err := ecdh.P256().NewPrivateKey(raw(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := seal([]byte("When I grow up, I want to be a watermelon"), 0,
		raw(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		raw(t, "BTBZMqHH6r4Tts7J_aSIgg"), key, raw(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if encoding.EncodeToString(got) != want {
		t.Errorf("got  %s\nwant %s", encoding.EncodeToString(got), want)
	}
}

// browser is what a real one keeps for a subscription.
type browser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	return browser{key, auth}
}

func (b browser) keys() (p256dh, auth string) {
	return encoding.EncodeToString(b.key.PublicKey().Bytes()), encoding.EncodeToString(b.auth)
}

// decrypt follows the formulas of the RFC with nothing but HMAC, so it shares no
// code with encrypt.
func (b browser) decrypt(t *testing.T, body []byte) string {
	t.Helper()
	mac := func(key []byte, parts ...string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(strings.Join(parts, "")))
		return h.Sum(nil)
	}
	salt, public, data := body[:16], body[21:86], body[86:]
	if !bytes.Equal(body[16:21], []byte{0, 0, 16, 0, 65}) {
		t.Fatalf("header %v", body[16:21])
	}
	sender, err := ecdh.P256().NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.key.ECDH(sender)
	if err != nil {
		t.Fatal(err)
	}
	ikm := mac(mac(b.auth, string(shared)), "WebPush: info\x00", string(b.key.PublicKey().Bytes()), string(public), "\x01")
	prk := mac(salt, string(ikm))
	block, _ := aes.NewCipher(mac(prk, "Content-Encoding: aes128gcm\x00\x01")[:16])
	aead, _ := cipher.NewGCM(block)
	text, err := aead.Open(nil, mac(prk, "Content-Encoding: nonce\x00\x01")[:12], data, nil)
	if err != nil {
		t.Fatal(err)
	}
	text = bytes.TrimRight(text, "\x00")
	if text[len(text)-1] != 2 {
		t.Fatalf("delimiter %d", text[len(text)-1])
	}
	return string(text[:len(text)-1])
}

func TestEncryptPads(t *testing.T) {
	t.Parallel()
	b := newBrowser(t)
	for length, size := range map[int]int{0: 1024, 1: 1024, 1023: 1024, 1024: 2048, maxText: 2048} {
		text := strings.Repeat("ä", length/2) + strings.Repeat("x", length%2)
		body, err := encrypt([]byte(text), b.key.PublicKey().Bytes(), b.auth)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) != 86+size+tagSize {
			t.Errorf("%d bytes become %d", length, len(body))
		}
		if b.decrypt(t, body) != text {
			t.Errorf("%d bytes do not come back", length)
		}
	}
	if _, err := encrypt(make([]byte, maxText+1), b.key.PublicKey().Bytes(), b.auth); err == nil {
		t.Error("too long, but accepted")
	}
}

func TestSignature(t *testing.T) {
	t.Parallel()
	s, err := newSigner()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	endpoint, _ := url.Parse("https://push.test:8443/abc")
	header, err := s.header(endpoint, "https://mail.example.org", now)
	if err != nil {
		t.Fatal(err)
	}
	jwt, key, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	public, _ := s.publicKey()
	if !ok || key != public || len(raw(t, key)) != 65 {
		t.Fatalf("header %s", header)
	}
	parts := strings.Split(jwt, ".")
	hash, sig := sha256.Sum256([]byte(parts[0]+"."+parts[1])), raw(t, parts[2])
	if !ecdsa.Verify(&s.key.PublicKey, hash[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("the signature is wrong")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	if err := json.Unmarshal(raw(t, parts[1]), &claims); err != nil || claims.Aud != "https://push.test:8443" ||
		claims.Sub != "https://mail.example.org" || claims.Exp != now.Add(12*time.Hour).Unix() {
		t.Errorf("claims %+v %v", claims, err)
	}

	if again, _ := s.header(endpoint, "https://mail.example.org", now.Add(5*time.Hour)); again != header {
		t.Error("a new token too early")
	}
	if later, _ := s.header(endpoint, "https://mail.example.org", now.Add(7*time.Hour)); later == header {
		t.Error("the old token was used for too long")
	}
}
