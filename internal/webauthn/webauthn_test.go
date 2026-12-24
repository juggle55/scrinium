package webauthn_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	. "github.com/juggle55/scrinium/internal/webauthn"
	"github.com/juggle55/scrinium/internal/webauthn/webauthntest"
)

var (
	party     = Party{ID: "mail.example.org", Origin: "https://mail.example.org"}
	challenge = bytes.Repeat([]byte{7}, 32)
)

func register(t *testing.T, a Algorithm) (*webauthntest.Passkey, Credential) {
	t.Helper()
	p := webauthntest.New(t, a)
	c, err := party.Register(p.Register(party, challenge), challenge)
	if err != nil {
		t.Fatal(err)
	}
	return p, c
}

func TestRegisterAndUse(t *testing.T) {
	for _, a := range Algorithms {
		p, c := register(t, a)
		if counter, copied, err := party.Verify(p.Use(party, challenge), c, challenge); err != nil || copied || counter != 0 {
			t.Errorf("algorithm %d: %d %v %v", a, counter, copied, err)
		}
		// Browsers may leave crossOrigin out, and add what nobody knows yet.
		if _, _, err := party.Verify(p.Use(party, challenge, func(a *webauthntest.Answer) {
			delete(a.Client, "crossOrigin")
			a.Client["other_keys_can_be_added_here"] = "x"
		}), c, challenge); err != nil {
			t.Errorf("algorithm %d: %v", a, err)
		}
	}
}

// lies are answers of a browser or a device that must not be believed. All of
// them are signed correctly.
var lies = map[string]struct {
	change func(*webauthntest.Answer)
	why    string
}{
	"type":    {func(a *webauthntest.Answer) { a.Client["type"] = "webauthn.other" }, "wrong type"},
	"no type": {func(a *webauthntest.Answer) { delete(a.Client, "type"); a.Client["Type"] = "webauthn.get" }, "wrong type"},
	"challenge": {func(a *webauthntest.Answer) {
		a.Client["challenge"] = base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	}, "wrong challenge"},
	"part of it":      {func(a *webauthntest.Answer) { a.Client["challenge"] = a.Client["challenge"].(string)[:20] }, "wrong challenge"},
	"no challenge":    {func(a *webauthntest.Answer) { delete(a.Client, "challenge") }, "no challenge"},
	"padding":         {func(a *webauthntest.Answer) { a.Client["challenge"] = a.Client["challenge"].(string) + "=" }, "no challenge"},
	"origin":          {func(a *webauthntest.Answer) { a.Client["origin"] = "https://evil.example.org" }, "wrong origin"},
	"port":            {func(a *webauthntest.Answer) { a.Client["origin"] = "https://mail.example.org:8443" }, "wrong origin"},
	"scheme":          {func(a *webauthntest.Answer) { a.Client["origin"] = "http://mail.example.org" }, "wrong origin"},
	"crossOrigin":     {func(a *webauthntest.Answer) { a.Client["crossOrigin"] = true }, "another page"},
	"odd crossOrigin": {func(a *webauthntest.Answer) { a.Client["crossOrigin"] = "false" }, "another page"},
	"topOrigin":       {func(a *webauthntest.Answer) { a.Client["topOrigin"] = "https://evil.example.org" }, "another page"},
	"domain":          {func(a *webauthntest.Answer) { a.RPID = "example.org" }, "another domain"},
	"not present":     {func(a *webauthntest.Answer) { a.Flags &^= 1 }, "nobody"},
	"not verified":    {func(a *webauthntest.Answer) { a.Flags &^= 1 << 2 }, "not verified"},
	"backup":          {func(a *webauthntest.Answer) { a.Flags = 0b0001_0101 }, "contradictory"},
	"too short":       {func(a *webauthntest.Answer) { a.Cut = 36 }, "too short"},
	"client data":     {func(a *webauthntest.Answer) { a.Client["x"] = strings.Repeat("x", 5000) }, "too long"},
}

func expect(t *testing.T, name string, err error, why string) {
	t.Helper()
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), why) {
		t.Errorf("%s: %v, want %q", name, err, why)
	}
}

func TestLies(t *testing.T) {
	p, c := register(t, ES256)
	for name, lie := range lies {
		_, _, err := party.Verify(p.Use(party, challenge, lie.change), c, challenge)
		expect(t, "use: "+name, err, lie.why)
		if name == "no type" {
			continue
		}
		_, err = party.Register(p.Register(party, challenge, lie.change), challenge)
		expect(t, "register: "+name, err, lie.why)
	}
	_, _, err := party.Verify(p.Use(party, nil), c, nil)
	expect(t, "without any challenge", err, "challenge")
	// One is not good for the other.
	r, a := p.Register(party, challenge), p.Use(party, challenge)
	r.ClientData, a.ClientData = a.ClientData, r.ClientData
	_, err = party.Register(r, challenge)
	expect(t, "registering with a login", err, "wrong type")
	_, _, err = party.Verify(a, c, challenge)
	expect(t, "login with a registration", err, "wrong type")
}

func TestSignatures(t *testing.T) {
	for _, algorithm := range Algorithms {
		p, c := register(t, algorithm)
		other, theirs := register(t, algorithm)
		for name, change := range map[string]func(*Assertion){
			"changed":       func(a *Assertion) { a.Signature[len(a.Signature)-1] ^= 1 },
			"empty":         func(a *Assertion) { a.Signature = nil },
			"longer":        func(a *Assertion) { a.Signature = append(a.Signature, 0) },
			"of someone":    func(a *Assertion) { a.Signature = other.Use(party, challenge).Signature },
			"other counter": func(a *Assertion) { a.AuthenticatorData[36] ^= 1 },
			"other client data": func(a *Assertion) {
				a.ClientData = bytes.Replace(a.ClientData, []byte(`{`), []byte(`{ `), 1)
			},
		} {
			a := p.Use(party, challenge)
			change(&a)
			_, _, err := party.Verify(a, c, challenge)
			expect(t, name, err, "wrong signature")
		}
		_, _, err := party.Verify(p.Use(party, challenge), theirs, challenge)
		expect(t, "another passkey", err, "another passkey")
		theirs.ID = p.ID
		_, _, err = party.Verify(p.Use(party, challenge), theirs, challenge)
		expect(t, "another key", err, "wrong signature")
	}
}

func TestKeys(t *testing.T) {
	der := func(key any) []byte {
		t.Helper()
		b, err := x509.MarshalPKIXPublicKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	p := webauthntest.New(t, ES256)
	good := p.Register(party, challenge)
	offCurve := bytes.Clone(good.PublicKey)
	offCurve[len(offCurve)-1] ^= 1
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	t.Setenv("GODEBUG", "rsa1024min=0")
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		key       []byte
		algorithm Algorithm
		why       string
	}{
		"not on the curve":  {offCurve, ES256, "cannot be read"},
		"nothing":           {nil, ES256, "cannot be read"},
		"another algorithm": {good.PublicKey, RS256, "does not fit"},
		"not offered":       {good.PublicKey, -35, "does not fit"},
		"another curve":     {der(&p384.PublicKey), ES256, "does not fit"},
		"weak":              {der(&weak.PublicKey), RS256, "does not fit"},
	} {
		r := p.Register(party, challenge)
		r.PublicKey, r.Algorithm = c.key, c.algorithm
		_, err := party.Register(r, challenge)
		expect(t, name, err, c.why)
	}
}

func TestNewPasskeyData(t *testing.T) {
	p := webauthntest.New(t, ES256)
	for name, c := range map[string]struct {
		change func(*Registration)
		why    string
	}{
		"another id":     {func(r *Registration) { r.ID = append(Bytes{1}, r.ID[1:]...) }, "wrong id"},
		"no id":          {func(r *Registration) { r.ID = nil }, "wrong id"},
		"no key":         {func(r *Registration) { r.AuthenticatorData = r.AuthenticatorData[:37+18+20] }, "wrong id"},
		"cut in the id":  {func(r *Registration) { r.AuthenticatorData = r.AuthenticatorData[:37+18+5] }, "wrong id"},
		"cut before it":  {func(r *Registration) { r.AuthenticatorData = r.AuthenticatorData[:37+10] }, "no new passkey"},
		"without a flag": {func(r *Registration) { r.AuthenticatorData[32] &^= 1 << 6 }, "no new passkey"},
	} {
		r := p.Register(party, challenge)
		c.change(&r)
		_, err := party.Register(r, challenge)
		expect(t, name, err, c.why)
	}
	p.ID = make([]byte, 1024)
	_, err := party.Register(p.Register(party, challenge), challenge)
	expect(t, "a long id", err, "wrong id")
}

func TestCounter(t *testing.T) {
	p, c := register(t, ES256)
	for _, tt := range []struct {
		before, now uint32
		copied      bool
	}{{0, 0, false}, {0, 1, false}, {5, 6, false}, {5, 5, true}, {5, 4, true}, {5, 0, true}} {
		c.Counter, p.Counter = tt.before, tt.now
		counter, copied, err := party.Verify(p.Use(party, challenge), c, challenge)
		if err != nil || counter != tt.now || copied != tt.copied {
			t.Errorf("%+v: %d %v %v", tt, counter, copied, err)
		}
	}
}

func TestNewParty(t *testing.T) {
	for _, c := range []struct {
		origin string
		want   Party
		err    error
	}{
		{"https://Mail.Example.org", party, nil},
		{"https://mail.example.org:443", party, nil},
		{"https://mail.example.org:8443", Party{"mail.example.org", "https://mail.example.org:8443"}, nil},
		{"http://localhost:8080", Party{"localhost", "http://localhost:8080"}, nil},
		{"http://mail.example.org", Party{}, ErrInsecure},
		{"https://192.0.2.1", Party{}, ErrIPAddress},
		{"http://[::1]:8080", Party{}, ErrIPAddress},
	} {
		if got, err := NewParty(c.origin); got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: %+v %v", c.origin, got, err)
		}
	}
	for _, bad := range []string{"", "null", "mail.example.org"} {
		if _, err := NewParty(bad); err == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
}

func FuzzVerify(f *testing.F) {
	f.Add([]byte(`{"type":"webauthn.get","challenge":"AA","origin":"x"}`), make([]byte, 60), []byte{0x30})
	f.Fuzz(func(t *testing.T, client, data, signature []byte) {
		if _, _, err := party.Verify(Assertion{ID: []byte{1}, ClientData: client, AuthenticatorData: data, Signature: signature}, Credential{ID: []byte{1}}, challenge); err == nil {
			t.Error("accepted")
		}
		party.Register(Registration{ID: []byte{1}, ClientData: client, AuthenticatorData: data, PublicKey: signature, Algorithm: ES256}, challenge) //nolint:errcheck
	})
}
