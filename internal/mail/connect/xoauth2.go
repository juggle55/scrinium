package connect

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
)

const xoauth2 = "XOAUTH2"

// withToken calls dial with an access token, if s uses them. If the server
// refuses it, dial gets one more chance with a new one: tokens can end early.
func withToken[C any](ctx context.Context, s Server, dial func(Server) (C, error)) (C, error) {
	if s.Token == nil {
		return dial(s)
	}
	var none C
	if s.Security == None {
		return none, s.explain(ctx, errPlainToken)
	}
	fetch := func(refused string) error {
		token, err := s.Token(ctx, refused)
		if err == nil {
			s.token = token
			return nil
		}
		if known := (*Error)(nil); errors.As(err, &known) {
			return known
		}
		return s.explain(ctx, err)
	}
	if err := fetch(""); err != nil {
		return none, err
	}
	client, err := dialAgain(ctx, s, dial)
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Kind != Login {
		return client, err
	}
	old := s.token
	if err := fetch(old); err != nil {
		return none, err
	}
	if s.token == old {
		return none, refusal
	}
	return dialAgain(ctx, s, dial)
}

// ErrNotConnected is an answer of Outlook.com to a valid token. Users report
// that it comes and goes from one connection to the next.
// https://learn.microsoft.com/en-us/answers/questions/5673167/imap-oauth-regression-user-is-authenticated-but-no
var ErrNotConnected = errors.New("user is authenticated but not connected")

// NotConnectedMessage explains ErrNotConnected to the user.
const NotConnectedMessage = "Microsoft accepted the sign-in, but does not open the mailbox. " +
	"Check that you signed in with exactly this address, and that IMAP is switched on in Outlook.com: Settings, Mail, Forwarding and IMAP. " +
	"If so, this is a fault at Microsoft, and Scrinium keeps trying."

// NotConnected recognises ErrNotConnected. It also occurs after the login.
func NotConnected(err *imap.Error) bool {
	return strings.Contains(strings.ToLower(err.Text), ErrNotConnected.Error())
}

const againTries = 4

var againPause = time.Second

// dialAgain gives ErrNotConnected a few more chances.
func dialAgain[C any](ctx context.Context, s Server, dial func(Server) (C, error)) (C, error) {
	var before error
	for try := 0; ; try++ {
		client, err := dial(s)
		if err != nil && ctx.Err() != nil && before != nil {
			return client, before // more useful than a timeout
		}
		before = err
		if try == againTries || !errors.Is(err, ErrNotConnected) {
			return client, err
		}
		select {
		case <-ctx.Done():
			return client, err
		case <-time.After(againPause):
		}
	}
}

// tokenLogin is the client side of XOAUTH2, as described by Google:
// https://developers.google.com/workspace/gmail/imap/xoauth2-protocol
type tokenLogin struct{ s Server }

func (l tokenLogin) Start() (mech string, response []byte, err error) {
	return xoauth2, []byte("user=" + l.s.Username + "\x01auth=Bearer " + l.s.token + "\x01\x01"), nil
}

// Next is only called if the server refuses the token: it explains that in a
// challenge and waits for an empty response before it says no. go-imap would
// send "=" for that, and the reaction to it might look like a passing problem.
// So this ends the login; the caller closes the connection.
func (tokenLogin) Next([]byte) ([]byte, error) { return nil, errToken }
