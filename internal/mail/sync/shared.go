package mailsync

import (
	"errors"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

// What someone learns who works with a shared account of someone else.
var (
	// ErrOwnerHasToConnect means that the login of the owner does not work any more.
	ErrOwnerHasToConnect = errors.New("the owner has to connect the account again")
	// ErrOwnerHasNoArchive is ErrNoArchive, but only the owner can choose one.
	ErrOwnerHasNoArchive = errors.New("the owner has not chosen an archive folder")
	// ErrOwnerHasDeleted is ErrOthersDeleted, but only the owner can agree to it.
	ErrOwnerHasDeleted = errors.New("the owner has marked other messages as deleted")
	// ErrServerFailed is everything else that a mail server or the way to it can say.
	ErrServerFailed = errors.New("the mail server of the owner does not do that")
)

// ForOthers takes out of an error what only concerns the owner of an account: names of
// servers and users, and what the server has said about the login.
func ForOthers(err error) error {
	var others *ErrOthersDeleted
	var refused *connect.Error
	var answer *imap.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, accounts.ErrReadOnly):
		return err // access has the words for that
	case errors.Is(err, ErrNotRemoved):
		return ErrNotRemoved // without what the server has said
	case errors.Is(err, ErrNoArchive):
		return ErrOwnerHasNoArchive
	case errors.As(err, &others):
		return ErrOwnerHasDeleted
	case errors.As(err, &refused):
		if refused.Kind == connect.Login || refused.Kind == connect.SignIn {
			return ErrOwnerHasToConnect
		}
		return ErrServerFailed
	case accounts.Explain(err) != nil:
		return ErrOwnerHasToConnect
	case errors.As(err, &answer):
		return ErrServerFailed
	}
	return err
}
