package mailsync

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/phrase"
)

// TestForOthers is about what someone learns of an error in an account of someone else.
func TestForOthers(t *testing.T) {
	answer := &imap.Error{Type: imap.StatusResponseTypeNo, Text: "alice@secret.test is over quota"}
	for _, c := range []struct {
		name      string
		err, want error
	}{
		{"nothing", nil, nil},
		{"gone", ErrGone, ErrGone},
		{"not in the trash", ErrNotInTrash, ErrNotInTrash},
		{"copied, but not removed", finalError{fmt.Errorf("%w: %w", ErrNotRemoved, answer)}, ErrNotRemoved},
		{"no archive", ErrNoArchive, ErrOwnerHasNoArchive},
		{"others deleted", &ErrOthersDeleted{3}, ErrOwnerHasDeleted},
		{"login", &connect.Error{Kind: connect.Login, Message: phrase.WrongLogin.Say()}, ErrOwnerHasToConnect},
		{"no password", accounts.ErrPasswordNeeded, ErrOwnerHasToConnect},
		{"not reachable", &connect.Error{Kind: connect.Unreachable, Err: errors.New("dial secret.test")}, ErrServerFailed},
		{"what the server says", finalError{answer}, ErrServerFailed},
	} {
		got := ForOthers(c.err)
		if !errors.Is(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if got != nil && strings.Contains(got.Error(), "secret") {
			t.Errorf("%s says %v", c.name, got)
		}
	}
}
