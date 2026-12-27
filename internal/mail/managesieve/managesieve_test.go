package managesieve

import (
	"bufio"
	"errors"
	"io"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

const greeting = "\"IMPLEMENTATION\" \"Test\"\r\n\"SIEVE\" \"FileInto vacation\"\r\n\"SASL\" \"LOGIN plain\"\r\nOK \"Ready.\"\r\n"

// talk returns a client of a server that says all of this, whatever it is asked, and what the
// client has sent once the connection is closed.
func talk(t testing.TB, says string) (*Client, func() string, error) {
	mine, other := net.Pipe()
	mine.SetDeadline(time.Now().Add(10 * time.Second)) //nolint:errcheck
	t.Cleanup(func() { mine.Close() })
	go func() {
		io.WriteString(other, says) //nolint:errcheck
	}()
	heard := make(chan string, 1)
	go func() {
		all, _ := io.ReadAll(other)
		heard <- string(all)
	}()
	c, err := New(mine)
	return c, func() string { mine.Close(); return <-heard }, err
}

func TestAnswers(t *testing.T) {
	c, _, err := talk(t, greeting+
		"\"a \\\"b\\\" \\\\\" ACTIVE\r\n{4}\r\nBüo\r\nOK\r\n"+
		"{11}\r\nkeep;\r\n# ä\r\nOK \"Done.\"\r\n"+
		"NO (QUOTA/MAXSIZE \"x\") {9}\r\ntoo\r\nlong\r\n"+
		"NO \"line 1: \\\"foo\\\"\"\r\n"+
		"bye (TRYLATER) \"later\"\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Extensions(); !reflect.DeepEqual(got, []string{"fileinto", "vacation"}) || !c.OffersPlain() {
		t.Error(got, c.OffersPlain())
	}
	list, err := c.List()
	if want := []Script{{`a "b" \`, true}, {"Büo", false}}; err != nil || !reflect.DeepEqual(list, want) {
		t.Error(list, err)
	}
	if got, err := c.Get("x"); err != nil || got != "keep;\r\n# ä" {
		t.Errorf("%q, %v", got, err)
	}
	for _, want := range []Refused{{Code: "QUOTA/MAXSIZE", Text: "too\r\nlong"}, {Text: `line 1: "foo"`}, {Bye: true, Code: "TRYLATER", Text: "later"}} {
		var refused *Refused
		if err := c.Put("x", "y"); !errors.As(err, &refused) || *refused != want {
			t.Errorf("%#v, want %#v", err, want)
		}
	}
}

func TestWhatIsSent(t *testing.T) {
	ok := "OK\r\n"
	c, heard, err := talk(t, greeting+ok+strings.TrimSuffix(greeting, "OK \"Ready.\"\r\n")+ok+ok+ok+ok)
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{c.Login("ann", "pä"), c.Put(`my "x`, "keep;\r\n"), c.Check("a"), c.Activate("scrinium")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := "AUTHENTICATE \"PLAIN\" \"AGFubgBww6Q=\"\r\nCAPABILITY\r\nPUTSCRIPT {5+}\r\nmy \"x {7+}\r\nkeep;\r\n\r\nCHECKSCRIPT {1+}\r\na\r\nSETACTIVE \"scrinium\"\r\n"
	if got := heard(); got != want {
		t.Errorf("%q\n%q", got, want)
	}
	if got := str(strings.Repeat("x", 2000)); !strings.HasPrefix(got, "{2000+}\r\n") {
		t.Error("a long string is no literal")
	}
}

func TestBadServers(t *testing.T) {
	for name, says := range map[string]string{
		"another protocol": "* OK IMAP4rev1 ready\r\n",
		"without sieve":    "\"IMPLEMENTATION\" \"x\"\r\nOK\r\n",
		"an endless line":  strings.Repeat("a", 2*maxLine),
		"an endless text":  "\"" + strings.Repeat("a", 2*maxLine),
		"endless lines":    strings.Repeat("\"a\"\r\n", 2*maxLines),
		"many literals":    strings.Repeat("{1048576}\r\n"+strings.Repeat("a", 1<<20)+"\r\n", 5),
		"a huge literal":   "{4294967295}\r\nabc",
		"a larger one":     "{99999999999999}\r\nabc",
		"a negative one":   "{-5}\r\nabc",
		"no number":        "{}\r\nabc",
		"no text":          "\"\xff\xfe\"\r\nOK\r\n",
		"a strange escape": "\"a\\n\"\r\nOK\r\n",
	} {
		c, _, err := talk(t, says)
		if !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrTooLong) {
			t.Errorf("%s: %v, %v", name, c, err)
		}
	}
	mine, other := net.Pipe()
	go func() {
		io.WriteString(other, greeting[:30]) //nolint:errcheck
		other.Close()
	}()
	if _, err := New(mine); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Error(err)
	}
}

// What was said in plain text must not count after the encryption begins.
func TestInjectedBeforeTLS(t *testing.T) {
	mine, other := net.Pipe()
	defer mine.Close()
	go func() {
		io.WriteString(other, strings.Replace(greeting, "\"SASL\"", "\"STARTTLS\"\r\n\"SASL\"", 1)) //nolint:errcheck
		bufio.NewReader(other).ReadString('\n')                                                     //nolint:errcheck
		io.WriteString(other, "OK\r\n"+greeting)                                                    //nolint:errcheck
	}()
	c, err := New(mine)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.StartTLS(nil); !errors.Is(err, ErrNoStartTLS) {
		t.Error(err)
	}
	c, _, _ = talk(t, greeting)
	if err := c.StartTLS(nil); !errors.Is(err, ErrNoStartTLS) {
		t.Error(err)
	}
}

func FuzzAnswers(f *testing.F) {
	f.Add(greeting + "\"a\" ACTIVE\r\n{3}\r\nabc\r\nOK\r\n")
	f.Add("NO (A (B \"c\")) {2}\r\nab\r\n")
	f.Add("\"SIEVE\" \"\"\r\nOK\r\n{3+}\r\nab")
	f.Fuzz(func(t *testing.T, says string) {
		c := &Client{in: bufio.NewReaderSize(strings.NewReader(says), 16)}
		if c.readCaps() != nil {
			return
		}
		for range 5 {
			if _, err := c.answer(); err != nil && !errors.As(err, new(*Refused)) {
				return
			}
		}
	})
}
