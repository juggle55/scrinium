package auth

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // what every app expects, and all right for an HMAC
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"time"
)

// Codes from an app are those of RFC 6238, with the values that every app takes for granted:
// HMAC-SHA-1, six digits, and a new code every 30 seconds.
const (
	codeDigits = 6
	codePeriod = 30 // seconds
	// codeSlack is how many codes before and after the current one count, for clocks that are a bit off.
	codeSlack = 1
)

func codeAt(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(step)))
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%0*d", codeDigits, binary.BigEndian.Uint32(sum[at:])&0x7fffffff%1_000_000)
}

// stepOf finds out when a code was shown.
func stepOf(key []byte, code string, now time.Time) (step int64, ok bool) {
	current := now.Unix() / codePeriod
	for at := current - codeSlack; at <= current+codeSlack; at++ {
		if subtle.ConstantTimeCompare([]byte(codeAt(key, at)), []byte(code)) == 1 {
			step, ok = at, true
		}
	}
	return step, ok
}
