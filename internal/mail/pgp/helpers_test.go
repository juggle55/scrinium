package pgp

import (
	"bytes"
	"io"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
)

type subkey = openpgp.Subkey

func unarmor(t *testing.T, raw []byte) []byte {
	t.Helper()
	block, err := armor.Decode(bytes.NewReader(raw))
	must(t, err)
	out, err := io.ReadAll(block.Body)
	must(t, err)
	return out
}
