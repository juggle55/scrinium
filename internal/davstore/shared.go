package davstore

import (
	"errors"

	"github.com/juggle55/scrinium/internal/dav"
)

// What someone learns who works with a calendar or an address book of someone else.
var (
	// ErrOwnerHasToConnect means that the login of the owner does not work any more.
	ErrOwnerHasToConnect = errors.New("the owner has to connect the calendar server again")
	// ErrServerFailed is everything else that the server or the way to it can say.
	ErrServerFailed = errors.New("the calendar server of the owner does not do that")
)

// ForOthers takes out of an error what only concerns the owner: names of servers and what
// they have said about the login.
func ForOthers(err error) error {
	var failed *dav.Error
	switch {
	case errors.Is(err, ErrPasswordNeeded), errors.As(err, &failed) && failed.Kind == dav.Login:
		return ErrOwnerHasToConnect
	case errors.Is(err, dav.ErrRefused):
		return err // the server keeps what it was asked to delete
	case failed != nil:
		return ErrServerFailed
	}
	return err
}
