package connect

import (
	"context"
	"errors"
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
	client, err := dial(s)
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
	return dial(s)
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
