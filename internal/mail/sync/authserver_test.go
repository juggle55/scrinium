package mailsync

import (
	"fmt"
	"testing"

	"github.com/juggle55/scrinium/internal/mail/mime"
)

func TestJudgeAuthServer(t *testing.T) {
	make := func(n int, server string, domains int) (out [][]byte) {
		for i := range n {
			head := ""
			if server != "" {
				head = "Authentication-Results: " + server + "; dmarc=pass header.from=x.test\r\n"
			}
			if server == mime.UnnamedServer {
				head = "Authentication-Results: spf=pass smtp.mailfrom=x.test\r\n"
			}
			out = append(out, fmt.Appendf(nil, "%sFrom: a@d%d.test\r\n\r\n", head, i%domains))
		}
		return out
	}
	join := func(lists ...[][]byte) (out [][]byte) {
		for _, l := range lists {
			out = append(out, l...)
		}
		return out
	}
	for _, c := range []struct {
		name    string
		heads   [][]byte
		unnamed bool
		want    string
	}{
		{"all of them", make(20, "MX.own.test", 5), false, "mx.own.test"},
		{"some without", join(make(20, "mx.own.test", 5), make(10, "", 3)), false, "mx.own.test"},
		{"a forged one between", join(make(20, "mx.own.test", 5), make(1, "evil.test", 1)), false, "mx.own.test"},
		{"no server, and one sender who forges", join(make(30, "", 9), make(15, "evil.test", 1)), false, ""},
		{"only one sender", make(20, "mx.own.test", 1), false, ""},
		{"too few", make(4, "mx.own.test", 4), false, ""},
		{"two servers", join(make(10, "a.test", 5), make(10, "b.test", 5)), false, ""},
		{"mostly without", join(make(8, "mx.own.test", 5), make(12, "", 5)), false, ""},
		{"without a name", make(20, mime.UnnamedServer, 5), false, ""},
		{"without a name, at Microsoft", make(20, mime.UnnamedServer, 5), true, mime.UnnamedServer},
		{"none", make(20, "", 5), true, ""},
		{"empty", nil, true, ""},
	} {
		if got := judgeAuthServer(c.heads, c.unnamed); got.Server != c.want || got.Messages != len(c.heads) {
			t.Errorf("%s: %+v, want %q", c.name, got, c.want)
		}
	}
}
