// Package imaptest records what a mail server is asked for in tests.
package imaptest

import (
	"io"
	"net"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// Log stands in front of a mail server and writes down what Scrinium asks
// it for.
type Log struct {
	Port int
	mu   sync.Mutex
	all  []string
}

// Tagged finds a command, without its tag.
var Tagged = regexp.MustCompile(`(?m)^T\d+ ([^\r\n]*)\r?$`)

// Record starts one in front of a server. It ends with the test.
func Record(t *testing.T, server string) *Log {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	log := &Log{Port: l.Addr().(*net.TCPAddr).Port}
	var conns sync.WaitGroup
	t.Cleanup(func() { l.Close(); conns.Wait() })
	conns.Go(func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			conns.Go(func() {
				defer client.Close()
				to, err := net.Dial("tcp", server)
				if err != nil {
					return
				}
				defer to.Close()
				conns.Go(func() {
					io.Copy(client, to) //nolint:errcheck
					client.Close()
				})
				var line []byte
				buf := make([]byte, 32<<10)
				for {
					n, err := client.Read(buf)
					line = append(line, buf[:n]...)
					if end := strings.LastIndexByte(string(line), '\n') + 1; end > 0 {
						log.add(string(line[:end]))
						line = line[end:]
					}
					if _, writeErr := to.Write(buf[:n]); err != nil || writeErr != nil {
						return
					}
				}
			})
		}
	})
	return log
}

func (l *Log) add(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, m := range Tagged.FindAllStringSubmatch(text, -1) {
		l.all = append(l.all, m[1])
	}
}

// Commands returns everything so far, without the tags.
func (l *Log) Commands() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.all...)
}

// Harmless reports whether a command changes nothing. FETCH is one of them if it does not
// load a body without PEEK, which marks a message as read. SELECT is not, because the
// server then forgets which messages are new.
func Harmless(command string) bool { return harmless.MatchString(command) }

var harmless = regexp.MustCompile(`^(CAPABILITY|LOGIN|AUTHENTICATE|ENABLE|ID|NOOP|LOGOUT|LIST|STATUS|EXAMINE|UNSELECT|IDLE|(UID )?(SEARCH|FETCH))\b`)

// OnlyRead checks everything that the server was asked for so far.
func (l *Log) OnlyRead(t *testing.T) {
	t.Helper()
	all := l.Commands()
	bodies := 0
	for _, c := range all {
		if strings.Contains(c, "BODY.PEEK[") {
			bodies++
		}
		if !harmless.MatchString(c) || strings.Contains(strings.ReplaceAll(c, "BODY.PEEK[", ""), "BODY[") || strings.Contains(c, "RFC822") && !strings.Contains(c, "RFC822.SIZE") {
			t.Errorf("the server was asked for %s", c)
		}
	}
	if bodies == 0 {
		t.Errorf("no message was loaded: %q", all)
	}
}
