// Package managesieve is a client for ManageSieve (RFC 5804), with which mail servers store the
// scripts that sort mail. It has what Scrinium needs of it. Connecting is up to package connect.
//
// What a server sends is not to be trusted: lines and answers have limits, and whoever closes the
// connection ends all waiting.
package managesieve

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxLine   = 64 << 10 // without what is in literals
	maxAnswer = 4 << 20  // of all lines of one answer. Dovecot allows scripts of 1 MB
	maxLines  = 10_000
)

// Errors of servers that do not speak the protocol.
var (
	ErrTooLong   = errors.New("the answer of the server is too long")
	ErrMalformed = errors.New("the server does not speak ManageSieve")
	// ErrNoStartTLS means that the server offers no encryption, or that something was said
	// before it that would count afterwards.
	ErrNoStartTLS = errors.New("the server does not offer STARTTLS")
)

// Refused is a NO or BYE of the server.
type Refused struct {
	// Bye means that the server ends the connection.
	Bye bool
	// Code says why, such as "QUOTA/MAXSIZE". It can be empty.
	Code string
	Text string
}

func (e *Refused) Error() string { return "the server refused: " + e.Text }

// Client is a connection. It is for one goroutine at a time.
type Client struct {
	conn net.Conn
	in   *bufio.Reader
	left int // of the current answer, in bytes
	caps map[string]string
}

// Script is one that is stored on the server.
type Script struct {
	Name   string
	Active bool // the one that sorts mail. There is one at most
}

// New reads the greeting. The caller closes conn if that fails.
func New(conn net.Conn) (*Client, error) {
	c := &Client{conn: conn, in: bufio.NewReaderSize(conn, 4096)}
	return c, c.readCaps()
}

// StartTLS encrypts the connection. What the server said before counts no more.
func (c *Client) StartTLS(cfg *tls.Config) error {
	if !c.has("STARTTLS") {
		return ErrNoStartTLS
	}
	if _, err := c.do("STARTTLS"); err != nil {
		return err
	}
	if c.in.Buffered() > 0 { // someone in between could have put it there
		return ErrNoStartTLS
	}
	conn := tls.Client(c.conn, cfg)
	if err := conn.Handshake(); err != nil {
		return err
	}
	c.conn, c.in = conn, bufio.NewReaderSize(conn, 4096)
	return c.readCaps()
}

// Login sends name and password, with the mechanism PLAIN.
func (c *Client) Login(user, password string) error {
	secret := base64.StdEncoding.EncodeToString([]byte("\x00" + user + "\x00" + password))
	if _, err := c.do(`AUTHENTICATE "PLAIN" ` + str(secret)); err != nil {
		return err
	}
	// Some offer more afterwards.
	if err := c.send("CAPABILITY"); err != nil {
		return err
	}
	return c.readCaps()
}

// OffersPlain tells whether Login can work.
func (c *Client) OffersPlain() bool {
	for _, m := range strings.Fields(c.caps["SASL"]) {
		if strings.EqualFold(m, "PLAIN") {
			return true
		}
	}
	return false
}

// Extensions are those of Sieve that scripts can use, in lower case.
func (c *Client) Extensions() []string { return strings.Fields(strings.ToLower(c.caps["SIEVE"])) }

func (c *Client) has(name string) bool {
	_, ok := c.caps[name]
	return ok
}

// List returns the names of all scripts.
func (c *Client) List() ([]Script, error) {
	lines, err := c.do("LISTSCRIPTS")
	if err != nil {
		return nil, err
	}
	var out []Script
	for _, l := range lines {
		if len(l) == 0 || !l[0].quoted {
			return nil, ErrMalformed
		}
		out = append(out, Script{Name: l[0].text, Active: len(l) > 1 && strings.EqualFold(l[1].text, "ACTIVE")})
	}
	return out, nil
}

// Get returns a script. One that does not exist is Refused with the code NONEXISTENT.
func (c *Client) Get(name string) (string, error) {
	lines, err := c.do("GETSCRIPT " + str(name))
	if err != nil {
		return "", err
	}
	if len(lines) != 1 || len(lines[0]) != 1 || !lines[0][0].quoted {
		return "", ErrMalformed
	}
	return lines[0][0].text, nil
}

// Put stores a script, in the place of one with this name. The server refuses one with mistakes.
func (c *Client) Put(name, script string) error {
	_, err := c.do("PUTSCRIPT " + str(name) + " " + literal(script))
	return err
}

// Check asks the server for mistakes in a script, without storing it. Old servers do not know that.
func (c *Client) Check(script string) error {
	_, err := c.do("CHECKSCRIPT " + literal(script))
	return err
}

// Activate makes a script the one that sorts mail.
func (c *Client) Activate(name string) error {
	_, err := c.do("SETACTIVE " + str(name))
	return err
}

// Close says goodbye and closes the connection, without waiting for an answer.
func (c *Client) Close() error {
	c.send("LOGOUT") //nolint:errcheck // the server notices anyway
	return c.conn.Close()
}

// --- the protocol ------------------------------------------------------------------

// token is a word or a string of an answer.
type token struct {
	text   string
	quoted bool // a string, and not a word such as ACTIVE
}

func (c *Client) send(line string) error {
	_, err := io.WriteString(c.conn, line+"\r\n")
	return err
}

// do sends a command and returns the lines before the OK.
func (c *Client) do(command string) ([][]token, error) {
	if err := c.send(command); err != nil {
		return nil, err
	}
	return c.answer()
}

func (c *Client) readCaps() error {
	lines, err := c.answer()
	if err != nil {
		return err
	}
	c.caps = map[string]string{}
	for _, l := range lines {
		if len(l) == 0 || !l[0].quoted {
			return ErrMalformed
		}
		value := ""
		if len(l) > 1 {
			value = l[1].text
		}
		c.caps[strings.ToUpper(l[0].text)] = value
	}
	if !c.has("SIEVE") {
		return ErrMalformed
	}
	return nil
}

// answer reads lines until OK, NO or BYE.
func (c *Client) answer() ([][]token, error) {
	c.left = maxAnswer
	var lines [][]token
	for {
		line, err := c.line()
		if err != nil {
			return nil, err
		}
		if len(line) > 0 && !line[0].quoted {
			switch strings.ToUpper(line[0].text) {
			case "OK":
				return lines, nil
			case "NO", "BYE":
				return nil, refusal(line)
			}
			return nil, ErrMalformed
		}
		if lines = append(lines, line); len(lines) > maxLines {
			return nil, ErrTooLong
		}
	}
}

// refusal reads NO (CODE) "text". The code can have parameters, which are left out.
func refusal(line []token) *Refused {
	e := &Refused{Bye: strings.EqualFold(line[0].text, "BYE")}
	depth := 0
	for _, t := range line[1:] {
		switch {
		case !t.quoted && t.text == "(":
			depth++
		case !t.quoted && t.text == ")":
			depth--
		case depth > 0:
			if e.Code == "" && !t.quoted {
				e.Code = strings.ToUpper(t.text)
			}
		case t.quoted:
			e.Text = t.text
		}
	}
	return e
}

func (c *Client) byte() (byte, error) {
	if c.left--; c.left < 0 {
		return 0, ErrTooLong
	}
	b, err := c.in.ReadByte()
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return b, err
}

// line reads the tokens until the end of a line, which can go on after literals.
func (c *Client) line() (tokens []token, err error) {
	var word strings.Builder
	end := func() {
		if word.Len() > 0 {
			tokens = append(tokens, token{text: word.String()})
			word.Reset()
		}
	}
	size := 0
	for {
		b, err := c.byte()
		if err != nil {
			return nil, err
		}
		if size++; size > maxLine {
			return nil, ErrTooLong
		}
		switch b {
		case '\n':
			end()
			return tokens, nil
		case '\r', ' ', '\t':
			end()
		case '(', ')':
			end()
			tokens = append(tokens, token{text: string(b)})
		case '"':
			end()
			text, err := c.quoted()
			if err != nil {
				return nil, err
			}
			if size += len(text); size > maxLine {
				return nil, ErrTooLong
			}
			tokens = append(tokens, token{text, true})
		case '{':
			end()
			text, err := c.literal()
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, token{text, true})
		default:
			word.WriteByte(b)
		}
	}
}

// quoted reads the rest of a string in quotes.
func (c *Client) quoted() (string, error) {
	var text strings.Builder
	for {
		b, err := c.byte()
		if err != nil {
			return "", err
		}
		switch b {
		case '"':
			return valid(text.String())
		case '\r', '\n', 0:
			return "", ErrMalformed
		case '\\':
			if b, err = c.byte(); err != nil {
				return "", err
			}
			if b != '"' && b != '\\' {
				return "", ErrMalformed
			}
		}
		if text.Len() >= maxLine {
			return "", ErrTooLong
		}
		text.WriteByte(b)
	}
}

// literal reads the rest of {size}, the end of the line, and as many bytes.
func (c *Client) literal() (string, error) {
	var digits []byte
	for {
		b, err := c.byte()
		if err != nil {
			return "", err
		}
		if b == '}' {
			break
		}
		if digits = append(digits, b); len(digits) > 10 {
			return "", ErrMalformed
		}
	}
	size, err := strconv.ParseUint(strings.TrimSuffix(string(digits), "+"), 10, 32)
	if err != nil {
		return "", ErrMalformed
	}
	for _, want := range "\r\n" {
		if b, err := c.byte(); err != nil {
			return "", err
		} else if b != byte(want) {
			return "", ErrMalformed
		}
	}
	if c.left -= int(size); c.left < 0 {
		return "", ErrTooLong
	}
	// It grows with what arrives, and not with what was announced.
	var text strings.Builder
	n, err := io.CopyN(&text, c.in, int64(size))
	if err != nil {
		if errors.Is(err, io.EOF) && n < int64(size) {
			err = io.ErrUnexpectedEOF
		}
		return "", err
	}
	return valid(text.String())
}

func valid(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", ErrMalformed
	}
	return s, nil
}

// maxQuoted is what servers have to accept in quotes (RFC 5804, section 4).
const maxQuoted = 1024

// str writes a string in quotes, or as a literal if it would not fit there.
func str(s string) string {
	if len(s) > maxQuoted || strings.ContainsAny(s, "\"\\\r\n\x00") {
		return literal(s)
	}
	return `"` + s + `"`
}

func literal(s string) string { return fmt.Sprintf("{%d+}\r\n%s", len(s), s) }
