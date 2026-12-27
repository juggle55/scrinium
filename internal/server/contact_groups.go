package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/shares"
)

// errNoGroup is for a group that is not there.
var errNoGroup = errors.New("no such group of contacts")

func groupError(err error) error {
	switch {
	case errors.Is(err, errNoGroup):
		return refuse(http.StatusNotFound, phrase.NoGroup.Say())
	case errors.Is(err, davstore.ErrStale):
		return refuse(http.StatusConflict, phrase.GroupBusy.Say())
	}
	return contactError(err)
}

// listContactGroups returns all groups, also those of hidden address books, and those that others
// share.
func (s *server) listContactGroups(ctx context.Context, _ none) ([]contacts.Group, error) {
	return s.opts.Contacts.Groups(ctx, userID(ctx))
}

// mayGroup asks about each contact that a group should name. They have to be of the owner of the
// group, because a UID means nothing elsewhere.
func (s *server) mayGroup(ctx context.Context, owner int64, ids ...int64) error {
	for _, id := range ids {
		g, err := s.mayShared(ctx, access.Read, access.Contact, id)
		if err != nil {
			return err
		}
		if g.Owner != owner {
			return refuse(http.StatusBadRequest, phrase.GroupMembers.Say())
		}
	}
	return nil
}

// createdGroup is a group that was just created.
type createdGroup struct {
	ID int64 `json:"id"`
}

func (s *server) createContactGroup(ctx context.Context, in with[contacts.NewGroup]) (out createdGroup, err error) {
	g, err := s.mayShared(ctx, access.Write, access.AddressBook, in.Body.AddressBookID)
	if err == nil {
		err = s.mayGroup(ctx, g.Owner, in.Body.Members...)
	}
	if err == nil {
		out.ID, err = s.opts.ContactsEditor.CreateGroup(ctx, g.Owner, in.Body)
		err = forDAVReader(g, err)
	}
	if err == nil {
		s.recordContact(ctx, g, in.Body.AddressBookID, shares.Create)
	}
	return out, groupError(err)
}

// groupToChange also returns the address book, for the log of what others change.
func (s *server) groupToChange(ctx context.Context, id int64) (g access.Grant, book int64, err error) {
	if g, err = s.mayShared(ctx, access.Write, access.ContactGroup, id); err == nil && g.Shared {
		book, err = s.opts.Contacts.BookOfGroup(ctx, g.Owner, id)
	}
	return g, book, err
}

// updateContactGroup changes the name or the members. There is no conflict, see GroupChange.
func (s *server) updateContactGroup(ctx context.Context, in byIDWith[contacts.GroupChange]) error {
	g, book, err := s.groupToChange(ctx, in.ID)
	if err == nil {
		err = s.mayGroup(ctx, g.Owner, append(append([]int64{}, in.Body.Add...), in.Body.Remove...)...)
	}
	if err == nil {
		err = forDAVReader(g, s.opts.ContactsEditor.ChangeGroup(ctx, g.Owner, in.ID, in.Body))
	}
	if err == nil {
		s.recordContact(ctx, g, book, shares.Change)
	}
	return groupError(err)
}

func (s *server) deleteContactGroup(ctx context.Context, in byID) (removed removedContact, err error) {
	g, book, err := s.groupToChange(ctx, in.ID)
	if err == nil {
		removed.Undo, err = s.opts.ContactsEditor.By(userID(ctx)).DeleteGroup(ctx, g.Owner, in.ID)
		err = forDAVReader(g, err)
	}
	if err == nil {
		s.recordContact(ctx, g, book, shares.Delete)
	}
	return removed, groupError(err)
}

func (s *server) undoDeleteContactGroup(ctx context.Context, in with[removedContact]) error {
	editor := s.opts.ContactsEditor.By(userID(ctx))
	g, book, err := s.ownerOfDeleted(ctx, deletedGroups{editor}, access.AddressBook, in.Body.Undo)
	if err == nil {
		err = forDAVReader(g, editor.UndoGroup(ctx, g.Owner, in.Body.Undo))
	}
	if err == nil {
		s.recordContact(ctx, g, book, shares.Restore)
	}
	return groupError(err)
}

type deletedGroups struct{ *contacts.Editor }

func (d deletedGroups) Deleted(userID int64, undo string) (owner, collectionID int64, ok bool) {
	return d.DeletedGroup(userID, undo)
}

// contactCategory says whether a contact is in a group that is only a name.
type contactCategory struct {
	Name   string `json:"name"`
	Member bool   `json:"member"`
}

func (s *server) setContactCategory(ctx context.Context, in byIDWith[contactCategory]) error {
	g, book, err := s.contactToChange(ctx, in.ID)
	if err == nil {
		err = forDAVReader(g, s.opts.ContactsEditor.SetCategory(ctx, g.Owner, in.ID, in.Body.Name, in.Body.Member))
	}
	if err == nil {
		s.recordContact(ctx, g, book, shares.Change)
	}
	if errors.Is(err, davstore.ErrNotFound) {
		err = &contacts.Conflict{}
	}
	return groupError(err)
}
