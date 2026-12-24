package secrets

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testBox(t *testing.T, first byte) *Box {
	t.Helper()
	key := make([]byte, keySize)
	for i := range key {
		key[i] = first + byte(i)
	}
	box, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	return box
}

// Made with Node's crypto module: key 00..1f, nonce a0..ab. If this fails,
// the stored format changed and existing credentials can no longer be read.
func TestOpenFixedVector(t *testing.T) {
	sealed, _ := hex.DecodeString("018367ba5ea0a1a2a3a4a5a6a7a8a9aaab8e6d125920b9309fa1d9f92352c1c42d89398b676a838acf310c")
	got, err := testBox(t, 0).Open(sealed, "account:42:secret")
	if err != nil || string(got) != "hunter2 ü" {
		t.Errorf("Open = %q, %v", got, err)
	}
}

func TestSealOpen(t *testing.T) {
	box := testBox(t, 0)
	a, err := box.Seal([]byte("secret"), "account:1:secret")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := box.Seal([]byte("secret"), "account:1:secret")
	if bytes.Equal(a, b) {
		t.Error("sealing twice gives the same value, want a random nonce")
	}
	if bytes.Contains(a, []byte("secret")) {
		t.Error("plaintext is visible")
	}
	if got, err := box.Open(a, "account:1:secret"); err != nil || string(got) != "secret" {
		t.Errorf("Open = %q, %v", got, err)
	}
}

func TestOpenDetectsTampering(t *testing.T) {
	box := testBox(t, 0)
	sealed, _ := box.Seal([]byte("secret"), "account:1:secret")
	for i := range sealed {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1
		if _, err := box.Open(changed, "account:1:secret"); err == nil {
			t.Errorf("change in byte %d not detected", i)
		}
	}
	for n := range sealed {
		if _, err := box.Open(sealed[:n], "account:1:secret"); err == nil {
			t.Errorf("cut to %d bytes not detected", n)
		}
	}
	if _, err := box.Open(sealed, "account:2:secret"); !errors.Is(err, ErrMalformed) {
		t.Errorf("value moved to another row: %v, want ErrMalformed", err)
	}
}

func TestOtherKeyAndNoKey(t *testing.T) {
	sealed, _ := testBox(t, 0).Seal([]byte("secret"), "x")
	other := testBox(t, 1)
	if _, err := other.Open(sealed, "x"); !errors.Is(err, ErrOtherKey) {
		t.Errorf("other key: %v, want ErrOtherKey", err)
	}
	if other.Matches(sealed) || !testBox(t, 0).Matches(sealed) {
		t.Error("Matches does not tell keys apart")
	}

	var none *Box
	if _, err := none.Seal([]byte("x"), "x"); !errors.Is(err, ErrNoKey) {
		t.Errorf("Seal without key: %v", err)
	}
	if _, err := none.Open(sealed, "x"); !errors.Is(err, ErrNoKey) {
		t.Errorf("Open without key: %v", err)
	}
	if none.Matches(sealed) {
		t.Error("Matches without key")
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(GenerateKey() + "\n")
	if _, err := Load(path); err != nil {
		t.Errorf("generated key: %v", err)
	}
	for _, bad := range []string{"", "not base64!", "c2hvcnQ="} {
		write(bad)
		if _, err := Load(path); err == nil {
			t.Errorf("key file %q accepted", bad)
		}
	}
	if _, err := Load(path + ".missing"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
}

func TestExposed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	for mode, want := range map[os.FileMode]bool{0o600: false, 0o400: false, 0o640: true, 0o644: true} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if got := Exposed(path); got != want {
			t.Errorf("%v: %v", mode, got)
		}
		os.Remove(path)
	}
}
