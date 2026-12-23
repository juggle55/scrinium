package connect

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

func TestNotConnectedIsTriedAgain(t *testing.T) {
	againPause = time.Millisecond
	t.Cleanup(func() { againPause = time.Second })
	s := Server{Host: "example.com", Port: 993, Security: TLS}
	refusal := func(kind imap.StatusResponseType, text string) error {
		return &imap.Error{Type: kind, Text: text}
	}
	for _, c := range []struct {
		name      string
		err       error
		fails     int // so many times, then it works
		wantTries int
		wantKind  Kind
	}{
		{"as NO", refusal(imap.StatusResponseTypeNo, "User is authenticated but not connected."), 2, 3, 0},
		{"as BAD", refusal(imap.StatusResponseTypeBad, "User is authenticated but not connected."), 2, 3, 0},
		{"for good", refusal(imap.StatusResponseTypeNo, "User is authenticated but not connected."), 99, 1 + againTries, Other},
		{"a real refusal", refusal(imap.StatusResponseTypeNo, "AUTHENTICATE failed."), 99, 1, Login},
	} {
		tries, renewals := 0, 0
		s.Token = func(context.Context, string) (string, error) { renewals++; return "same", nil }
		_, err := withToken(context.Background(), s, func(s Server) (int, error) {
			if tries++; tries <= c.fails {
				return 0, s.explain(context.Background(), c.err)
			}
			return 0, nil
		})
		if tries != c.wantTries {
			t.Errorf("%s: %d tries, want %d", c.name, tries, c.wantTries)
		}
		if c.wantTries <= c.fails {
			wantKind(t, err, c.wantKind, "")
		} else if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if c.wantKind != Login && renewals != 1 {
			t.Errorf("%s: %d tokens fetched, want 1", c.name, renewals)
		}
	}

	// Running out of time must not hide the reason.
	ctx, cancel := context.WithCancel(context.Background())
	tries := 0
	_, err := dialAgain(ctx, s, func(s Server) (int, error) {
		if tries++; tries == 1 {
			return 0, s.explain(ctx, refusal(imap.StatusResponseTypeNo, "User is authenticated but not connected."))
		}
		cancel()
		return 0, s.explain(ctx, context.Canceled)
	})
	if !errors.Is(err, ErrNotConnected) {
		t.Errorf("out of time: %v", err)
	}
}
