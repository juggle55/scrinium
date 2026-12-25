package accounts

import (
	"context"
	"errors"
	"strings"

	"github.com/juggle55/scrinium/internal/accounts/queries"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
)

// maxImageSenders is more than anyone reads through.
const maxImageSenders = 2000

// SetAuthServer stores the name with which the server of an account signs its
// checks of senders, see mime.AuthResults. An empty name ends the trust.
func (s *Store) SetAuthServer(ctx context.Context, userID, id int64, server string) error {
	found, err := s.q.SetAuthServer(ctx, queries.SetAuthServerParams{AuthServer: server, ID: id, UserID: userID})
	if err == nil && found == 0 {
		return ErrNotFound
	}
	return err
}

// UnnamedAuthServer reports whether the servers of an account are known to
// leave out their name.
func (a Account) UnnamedAuthServer() bool {
	return a.Provider == "microsoft" || strings.HasSuffix(a.IMAPHost, ".office365.com") || strings.HasSuffix(a.IMAPHost, ".outlook.com")
}

// ImageSenders returns the addresses whose images are loaded without asking.
func (s *Store) ImageSenders(ctx context.Context, userID int64) ([]string, error) {
	list, err := s.q.ImageSenders(ctx, userID)
	if err != nil {
		return nil, err
	}
	return append([]string{}, list...), nil // not nil: it becomes [] in JSON
}

// AddImageSender adds an address to them.
func (s *Store) AddImageSender(ctx context.Context, userID int64, address string) error {
	list, err := mime.ParseAddresses(address)
	var wrong *mime.AddressError
	if errors.As(err, &wrong) {
		return invalid.New(wrong.Reason)
	} else if err != nil {
		return err
	} else if len(list) != 1 {
		return invalid.New(phrase.BadEmail.Say())
	}
	return s.q.AddImageSender(ctx, queries.AddImageSenderParams{UserID: userID, Address: strings.ToLower(list[0].Addr), Max: maxImageSenders})
}

// RemoveImageSender takes one away again.
func (s *Store) RemoveImageSender(ctx context.Context, userID int64, address string) error {
	return s.q.RemoveImageSender(ctx, queries.RemoveImageSenderParams{UserID: userID, Address: strings.ToLower(address)})
}

// LoadsImages reports whether images of a sender are loaded without asking, if
// the message is really from them.
func (s *Store) LoadsImages(ctx context.Context, userID int64, address string) (bool, error) {
	return s.q.LoadsImages(ctx, queries.LoadsImagesParams{UserID: userID, Address: strings.ToLower(address)})
}
