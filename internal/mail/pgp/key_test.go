package pgp

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const passphrase = "correct horse battery"

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func generate(t *testing.T, addresses ...string) (Private, Unlocked) {
	t.Helper()
	p, err := Generate("Robin (Example) <x>", addresses, passphrase, time.Now)
	must(t, err)
	u, err := p.Unlock(passphrase, time.Now)
	must(t, err)
	return p, u
}

func TestKeys(t *testing.T) {
	t.Parallel()
	p, _ := generate(t, "robin@example.test", "Office@example.test")
	if len(p.Fingerprint) != 40 || !slices.Equal(p.Addresses, []string{"office@example.test", "robin@example.test"}) || !p.Expires.IsZero() || !p.CanEncrypt(time.Now) {
		t.Errorf("%+v", p.Key)
	}
	if _, err := p.Unlock("wrong", time.Now); err != ErrPassphrase {
		t.Errorf("wrong passphrase: %v", err)
	}
	public, err := p.Public()
	must(t, err)
	if bytes.Contains(public, []byte("PRIVATE")) {
		t.Error("the public key has the private one")
	}
	// Someone sends the wrong file, with some text around it.
	for name, file := range map[string][]byte{"public": public, "private": p.Armored, "in a text": append([]byte("My key:\n\n"), public...)} {
		keys, err := ReadPublic(file, time.Now)
		if err != nil || len(keys) != 1 || keys[0].Fingerprint != p.Fingerprint || keys[0].entity.PrivateKey != nil || slices.ContainsFunc(keys[0].entity.Subkeys, func(s subkey) bool { return s.PrivateKey != nil }) {
			t.Errorf("%s: %+v, %v", name, keys, err)
		}
	}
	other, _ := generate(t, "anna@example.test")
	otherPublic, err := other.Public()
	must(t, err)
	if keys, err := ReadPublic(append(public, otherPublic...), time.Now); err != nil || len(keys) != 2 {
		t.Errorf("two blocks: %d, %v", len(keys), err)
	}
	for _, file := range []string{"", "hello", "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nAAAA\n-----END PGP PUBLIC KEY BLOCK-----"} {
		if _, err := ReadPublic([]byte(file), time.Now); err != ErrNoKeyFound {
			t.Errorf("%q: %v", file, err)
		}
	}
	if _, err := ReadPrivate(public, passphrase, time.Now); err != ErrNoKeyFound {
		t.Errorf("a public key as a private one: %v", err)
	}
	if _, err := ReadPrivate(p.Armored, "wrong", time.Now); err != ErrPassphrase {
		t.Errorf("reading with a wrong passphrase: %v", err)
	}
	again, err := ReadPrivate(p.Armored, passphrase, time.Now)
	must(t, err)
	if _, err := again.Unlock(passphrase, time.Now); err != nil || again.Fingerprint != p.Fingerprint {
		t.Errorf("read again: %v", err)
	}
}

func TestEncrypting(t *testing.T) {
	t.Parallel()
	robin, robinOpen := generate(t, "robin@example.test")
	anna, annaOpen := generate(t, "anna@example.test")
	_, eveOpen := generate(t, "eve@example.test")
	text := []byte(strings.Repeat("This is secret. ", 1000))
	raw, err := Encrypt(text, []Key{robin.Key, anna.Key}, &robinOpen, time.Now)
	must(t, err)
	if bytes.Contains(raw, []byte("secret")) || !bytes.HasPrefix(raw, []byte("-----BEGIN PGP MESSAGE-----")) {
		t.Errorf("%.80s", raw)
	}
	for name, tt := range map[string]struct {
		keys  []Unlocked
		known []Key
		want  Signature
	}{
		"for anna":             {[]Unlocked{annaOpen}, []Key{robin.Key}, Valid},
		"for robin":            {[]Unlocked{robinOpen}, []Key{robin.Key}, Valid},
		"with several":         {[]Unlocked{eveOpen, annaOpen}, []Key{robin.Key}, Valid},
		"from someone unknown": {[]Unlocked{annaOpen}, nil, Unknown},
	} {
		if d, err := Decrypt(raw, tt.keys, tt.known, time.Now); err != nil || !bytes.Equal(d.Data, text) || d.Signature != tt.want || (d.Signer == robin.Fingerprint) != (tt.want == Valid) {
			t.Errorf("%s: %v, %v", name, d.Signature, err)
		}
	}
	if _, err := Decrypt(raw, []Unlocked{eveOpen}, []Key{robin.Key}, time.Now); err != ErrNotForUs {
		t.Errorf("for eve: %v", err)
	}
	if _, err := Decrypt(raw, nil, []Key{robin.Key, anna.Key}, time.Now); err != ErrNotForUs {
		t.Errorf("without a key: %v", err)
	}

	unsigned, err := Encrypt(text, []Key{anna.Key}, nil, time.Now)
	must(t, err)
	if d, err := Decrypt(unsigned, []Unlocked{annaOpen}, []Key{robin.Key}, time.Now); err != nil || d.Signature != Unsigned {
		t.Errorf("unsigned: %v, %v", d.Signature, err)
	}
	for _, broken := range []string{"", "hello", "-----BEGIN PGP MESSAGE-----", string(unsigned[:len(unsigned)/2])} {
		if d, err := Decrypt([]byte(broken), []Unlocked{annaOpen}, nil, time.Now); err == nil || d.Data != nil {
			t.Errorf("%.40q was read: %q", broken, d.Data)
		}
	}
}

// Someone on the way changes a message. Nothing of it may be shown then.
func TestChangedMessages(t *testing.T) {
	t.Parallel()
	anna, annaOpen := generate(t, "anna@example.test")
	raw, err := Encrypt(bytes.Repeat([]byte("secret "), 5000), []Key{anna.Key}, nil, time.Now)
	must(t, err)
	binary := unarmor(t, raw)
	for at := len(binary) / 4; at < len(binary); at += len(binary) / 23 {
		changed := bytes.Clone(binary)
		changed[at] ^= 1
		if d, err := Decrypt(changed, []Unlocked{annaOpen}, nil, time.Now); err == nil || d.Data != nil {
			t.Errorf("changed at %d of %d: %d bytes, %v", at, len(binary), len(d.Data), err)
		}
	}
	if d, err := Decrypt(binary[:len(binary)-30], []Unlocked{annaOpen}, nil, time.Now); err == nil || d.Data != nil {
		t.Errorf("cut off: %v", err)
	}
}

func TestSigning(t *testing.T) {
	t.Parallel()
	robin, open := generate(t, "robin@example.test")
	other, _ := generate(t, "eve@example.test")
	text := []byte("Content-Type: text/plain\r\n\r\nHello\r\n")
	signature, hash, err := Sign(text, open, time.Now)
	must(t, err)
	if hash != "pgp-sha512" && hash != "pgp-sha256" {
		t.Errorf("hash %s", hash)
	}
	if got, signer := Verify(text, signature, []Key{other.Key, robin.Key}, time.Now); got != Valid || signer != robin.Fingerprint {
		t.Errorf("%s, %s", got, signer)
	}
	if got, _ := Verify(text, signature, []Key{other.Key}, time.Now); got != Unknown {
		t.Errorf("unknown: %s", got)
	}
	if got, signer := Verify(append(text, '!'), signature, []Key{robin.Key}, time.Now); got != Wrong || signer != "" {
		t.Errorf("changed: %s", got)
	}
	for _, s := range []string{"", "x", "-----BEGIN PGP SIGNATURE-----"} {
		if got, _ := Verify(text, []byte(s), []Key{robin.Key}, time.Now); got != Wrong && got != Unsigned {
			t.Errorf("%q: %s", s, got)
		}
	}
}

// --- another program ----------------------------------------------------------------------

type gnupg struct {
	t    *testing.T
	home string
}

// keysToTry is more than one for libgcrypt 1.12.0, which Ubuntu 26.04 has. When GnuPG unlocks an imported key for the first time, it computes
// it again to check it. With that version, this goes wrong for many keys on Curve25519, see https://dev.gnupg.org/T8094, and
// GnuPG says "Bad passphrase". Whoever has made the key: it depends on its number.
func keysToTry(t *testing.T) int {
	t.Helper()
	version, err := exec.Command("gpg", "--version").Output()
	must(t, err)
	if regexp.MustCompile(`(?m)^libgcrypt 1\.12\.0\b`).Match(version) {
		return 20
	}
	return 1
}

// withNewKeys lets GnuPG open something with keys of ours that it has imported. open makes new ones each time. If none of them work, but some
// that GnuPG has made itself do, something is wrong with ours.
func withNewKeys(t *testing.T, open func() error) {
	t.Helper()
	tries := keysToTry(t)
	var err error
	for range tries {
		if err = open(); err == nil {
			return
		}
	}
	if tries > 1 && !opensItsOwn(t, tries) {
		t.Skipf("this GnuPG cannot use any imported key, whoever has made it: %v", err)
	}
	t.Fatal(err)
}

// opensItsOwn does the same with keys of GnuPG.
func opensItsOwn(t *testing.T, tries int) bool {
	t.Helper()
	from, to := newGnuPG(t), newGnuPG(t)
	for i := range tries {
		name := fmt.Sprintf("own-%d@example.test", i)
		from.run(nil, "--quick-gen-key", name, "future-default", "default", "never")
		key, _ := from.run(nil, "--armor", "--export-secret-keys", name)
		to.run(key, "--import")
		message, _ := from.run([]byte("x"), "--encrypt", "--recipient", name)
		if _, _, err := to.try(message, "--decrypt"); err == nil {
			return true
		}
	}
	return false
}

func newGnuPG(t *testing.T) gnupg {
	t.Helper()
	if _, err := exec.LookPath("gpg"); err != nil {
		if os.Getenv("SCRINIUM_TEST_GNUPG") != "" {
			t.Fatal(err)
		}
		t.Skip("GnuPG is not installed")
	}
	home, err := os.MkdirTemp("", "gpg") // its sockets need a short path
	must(t, err)
	g := gnupg{t, home}
	t.Cleanup(func() {
		exec.Command("gpgconf", "--homedir", home, "--kill", "all").Run() //nolint:errcheck
		os.RemoveAll(home)
	})
	return g
}

func (g gnupg) try(input []byte, args ...string) (out []byte, status string, err error) {
	c := exec.Command("gpg", append([]string{"--homedir", g.home, "--batch", "--yes", "--status-fd", "2", "--trust-model", "always", "--pinentry-mode", "loopback", "--passphrase", passphrase}, args...)...)
	c.Stdin = bytes.NewReader(input)
	var messages bytes.Buffer
	c.Stderr = &messages
	if out, err = c.Output(); err != nil {
		// CI shows only the first lines of a failure, so what GnuPG says to people comes first.
		var said []string
		for line := range strings.Lines(messages.String()) {
			if strings.HasPrefix(line, "gpg: ") {
				said = append(said, strings.TrimSpace(line[5:]))
			}
		}
		err = fmt.Errorf("gpg %v: %w: %s\n%s", args, err, strings.Join(said, "; "), &messages)
	}
	return out, messages.String(), err
}

func (g gnupg) run(input []byte, args ...string) (out []byte, status string) {
	g.t.Helper()
	out, status, err := g.try(input, args...)
	if err != nil {
		g.t.Fatal(err)
	}
	return out, status
}

// GnuPG reads what Scrinium writes, and the other way round.
func TestWithGnuPG(t *testing.T) {
	t.Parallel()
	g := newGnuPG(t)
	robin, robinOpen := generate(t, "robin@example.test")
	public, err := robin.Public()
	must(t, err)
	g.run(public, "--import")
	text := []byte("Grüße\r\nfrom the other side\r\n")

	for _, algorithm := range []string{"ed25519/cert,sign+cv25519/encr", "rsa3072"} {
		name := "anna-" + algorithm[:3] + "@example.test"
		if strings.HasPrefix(algorithm, "rsa") {
			g.run(nil, "--quick-gen-key", name, algorithm, "cert,sign", "never")
			list, _ := g.run(nil, "--with-colons", "--list-keys", name)
			_, fingerprint, _ := strings.Cut(string(list), "fpr:::::::::")
			fingerprint, _, _ = strings.Cut(fingerprint, ":")
			g.run(nil, "--quick-add-key", fingerprint, algorithm, "encr", "never")
		} else {
			g.run(nil, "--quick-gen-key", name, "future-default", "default", "never")
		}
		exported, _ := g.run(nil, "--armor", "--export", name)
		keys, err := ReadPublic(exported, time.Now)
		if err != nil || len(keys) != 1 || !keys[0].Has(name) || !keys[0].CanEncrypt(time.Now) {
			t.Fatalf("%s: %+v, %v", algorithm, keys, err)
		}
		anna := keys[0]

		raw, err := Encrypt(text, []Key{anna, robin.Key}, &robinOpen, time.Now)
		must(t, err)
		if out, status := g.run(raw, "--decrypt"); !bytes.Equal(out, text) || !strings.Contains(status, "GOODSIG") {
			t.Errorf("%s: GnuPG reads %q\n%s", algorithm, out, status)
		}
		raw, _ = g.run(text, "--armor", "--encrypt", "--sign", "--local-user", name, "--recipient", "robin@example.test")
		if d, err := Decrypt(raw, []Unlocked{robinOpen}, []Key{anna}, time.Now); err != nil || !bytes.Equal(d.Data, text) || d.Signature != Valid || d.Signer != anna.Fingerprint {
			t.Errorf("%s: from GnuPG: %+v, %v", algorithm, d, err)
		}

		signature, _ := g.run(text, "--armor", "--detach-sign", "--local-user", name)
		if got, _ := Verify(text, signature, []Key{anna}, time.Now); got != Valid {
			t.Errorf("%s: signature of GnuPG: %s", algorithm, got)
		}

		// A key moves here, with everything it can do.
		secret, _ := g.run(nil, "--armor", "--export-secret-keys", name)
		moved, err := ReadPrivate(secret, passphrase, time.Now)
		must(t, err)
		open, err := moved.Unlock(passphrase, time.Now)
		must(t, err)
		raw, _ = g.run(text, "--encrypt", "--recipient", name)
		if d, err := Decrypt(raw, []Unlocked{open}, nil, time.Now); err != nil || !bytes.Equal(d.Data, text) {
			t.Errorf("%s: with the key of GnuPG: %v", algorithm, err)
		}
	}
	file := filepath.Join(g.home, "text")
	must(t, os.WriteFile(file, text, 0o600))
	signature, _, err := Sign(text, robinOpen, time.Now)
	must(t, err)
	must(t, os.WriteFile(file+".asc", signature, 0o600))
	if _, status := g.run(nil, "--verify", file+".asc", file); !strings.Contains(status, "GOODSIG") {
		t.Errorf("GnuPG about a signature:\n%s", status)
	}

	// And back: the copy of a key that Scrinium has made.
	withNewKeys(t, func() error {
		other := newGnuPG(t)
		key, _ := generate(t, "robin@example.test")
		other.run(key.Armored, "--import")
		raw, err := Encrypt(text, []Key{key.Key}, nil, time.Now)
		must(t, err)
		out, _, err := other.try(raw, "--decrypt")
		if err == nil && !bytes.Equal(out, text) {
			t.Errorf("GnuPG with the key of Scrinium: %q", out)
		}
		return err
	})
}
