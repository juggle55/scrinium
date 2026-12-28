package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/juggle55/scrinium/internal/contacts/queries"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/davstore"
)

// groupKind is another view of address books: the vCards that are lists of contacts.
var groupKind = func() *davstore.Kind {
	k := *Kind
	k.Table, k.Others, k.Of = "contact_groups", nil, Kind
	return &k
}()

func indexGroup(ctx context.Context, q *queries.Queries, collectionID, objectID int64, c *vcard.Card) error {
	if err := q.AddGroup(ctx, queries.AddGroupParams{ObjectID: objectID, CollectionID: collectionID, Name: c.Name}); err != nil {
		return err
	}
	for i, m := range c.Members {
		p := queries.AddGroupMemberParams{GroupID: objectID, Position: int64(i), UID: m}
		if addr, ok := vcard.MailMember(m); ok {
			p.UID, p.Addr = "", addr
		}
		if err := q.AddGroupMember(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// Group is a list of contacts.
type Group struct {
	// ID is 0 for a group that is only a name in each of its contacts. There is one of each name.
	ID            int64  `json:"id"`
	AddressBookID int64  `json:"addressBookId"` // 0 like the id
	Name          string `json:"name"`
	// Members are contacts that the user sees.
	Members []int64 `json:"members"`
	// Addresses are members that are no contacts.
	Addresses []string `json:"addresses"`
	// Unknown counts members that are not there, or that others do not share.
	Unknown int `json:"unknown"`
}

// Groups returns all groups that a user sees: those that are stored on their own, and then the names
// in contacts.
func (s *Store) Groups(ctx context.Context, userID int64) ([]Group, error) {
	out := []Group{}
	at := map[int64]int{}
	groups, err := s.q.Groups(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		at[g.ObjectID] = len(out)
		out = append(out, Group{ID: g.ObjectID, AddressBookID: g.CollectionID, Name: g.Name, Members: []int64{}, Addresses: []string{}})
	}
	members, err := s.q.GroupMembers(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		i, ok := at[m.GroupID]
		if !ok {
			continue // new since the first query
		}
		switch g := &out[i]; {
		case m.Addr != "":
			g.Addresses = append(g.Addresses, m.Addr)
		case m.ContactID == 0:
			g.Unknown++
		default:
			g.Members = append(g.Members, m.ContactID)
		}
	}
	names, err := s.q.Categories(ctx, userID)
	if err != nil {
		return nil, err
	}
	for i, x := range names {
		if i == 0 || names[i-1].Name != x.Name {
			out = append(out, Group{Name: x.Name, Members: []int64{}, Addresses: []string{}})
		}
		g := &out[len(out)-1]
		g.Members = append(g.Members, x.ObjectID)
	}
	return out, nil
}

// BookOfGroup returns the address book that a group is in.
func (s *Store) BookOfGroup(ctx context.Context, userID, id int64) (int64, error) {
	o, err := s.dav.Object(ctx, userID, groupKind, id)
	return o.CollectionID, err
}

// NewGroup is a group to create.
type NewGroup struct {
	AddressBookID int64   `json:"addressBookId"`
	Name          string  `json:"name"`
	Members       []int64 `json:"members"`
}

// GroupChange is what should be different. Others may have changed the group meanwhile: only this
// changes, so that nobody has to decide.
type GroupChange struct {
	Name   string  `json:"name,omitempty"` // empty leaves it
	Add    []int64 `json:"add,omitempty"`
	Remove []int64 `json:"remove,omitempty"`
	// ForgetUnknown removes the members that the account has no contact for.
	ForgetUnknown bool `json:"forgetUnknown,omitempty"`
}

// uids returns the UIDs of contacts for a group in an account, which has to be theirs, too: other programs
// see only that one. With 0, any will do. One without a UID gets one, because a group could not name it.
func (d *Editor) uids(ctx context.Context, userID, accountID int64, contacts []int64) (out []string, err error) {
	for _, id := range contacts {
		var uid string
		err := again(func() error {
			o, err := d.store.dav.Object(ctx, userID, Kind, id)
			if err != nil {
				return err
			}
			if accountID != 0 && o.AccountID != accountID {
				return davstore.ErrOtherAccount
			}
			c, err := vcard.Parse(o.Data)
			if err != nil {
				return err
			}
			if uid = c.UID; uid != "" {
				return nil
			}
			s, o, err := d.dav.Open(ctx, userID, id, o.ETag)
			if err != nil {
				return err
			}
			uid = davstore.NewUID()
			text, err := vcard.Edit(o.Data, uid, vcard.Change{}, time.Now())
			if err != nil {
				return err
			}
			return s.Replace(o, text)
		})
		if err != nil {
			return nil, err
		}
		out = append(out, uid)
	}
	return out, nil
}

// again repeats a change that does not depend on what the user has seen, if someone else was
// faster.
func again(change func() error) (err error) {
	for range 5 {
		if err = change(); !errors.Is(err, davstore.ErrStale) {
			return err
		}
	}
	return err
}

// CreateGroup stores a new group. Its members are in the same account.
func (d *Editor) CreateGroup(ctx context.Context, userID int64, g NewGroup) (id int64, err error) {
	to, err := d.groups.Target(ctx, userID, g.AddressBookID)
	if err != nil {
		return 0, err
	}
	// What is wrong with the name shows before a contact gets a UID.
	if _, err := vcard.CreateGroup("", vcard.GroupChange{Name: &g.Name}, time.Now()); err != nil {
		return 0, err
	}
	add, err := d.uids(ctx, userID, to.AccountID, g.Members)
	if err != nil {
		return 0, err
	}
	text, err := vcard.CreateGroup(davstore.NewUID(), vcard.GroupChange{Name: &g.Name, Add: add}, time.Now())
	if err != nil {
		return 0, err
	}
	s, err := d.groups.Session(ctx, to.AccountID)
	if err != nil {
		return 0, err
	}
	return s.Create(to, text)
}

// ChangeGroup gives a group another name or other members.
func (d *Editor) ChangeGroup(ctx context.Context, userID, id int64, c GroupChange) error {
	change := vcard.GroupChange{}
	if c.Name != "" {
		change.Name = &c.Name
	}
	group, err := d.store.dav.Object(ctx, userID, groupKind, id)
	if err != nil {
		return err
	}
	if change.Add, err = d.uids(ctx, userID, group.AccountID, c.Add); err != nil {
		return err
	}
	if change.Remove, err = d.uids(ctx, userID, group.AccountID, c.Remove); err != nil {
		return err
	}
	return again(func() error {
		o, err := d.store.dav.Object(ctx, userID, groupKind, id)
		if err != nil {
			return err
		}
		next := change
		if c.ForgetUnknown {
			unknown, err := d.unknown(ctx, o.AccountID, o.Data)
			if err != nil {
				return err
			}
			next.Remove = slices.Concat(next.Remove, unknown)
		}
		return d.replaceGroup(ctx, userID, o, next)
	})
}

func (d *Editor) replaceGroup(ctx context.Context, userID int64, o davstore.Object, c vcard.GroupChange) error {
	text, err := vcard.EditGroup(o.Data, c, time.Now())
	if err != nil {
		return err
	}
	s, o, err := d.groups.Open(ctx, userID, o.ID, o.ETag)
	if err != nil {
		return err
	}
	return s.Replace(o, text)
}

// unknown returns the members of a group for which there is no contact.
func (d *Editor) unknown(ctx context.Context, accountID int64, data string) (out []string, err error) {
	c, err := vcard.Parse(data)
	if err != nil {
		return nil, err
	}
	for _, m := range c.Members {
		if _, ok := vcard.MailMember(m); !ok {
			out = append(out, m)
		}
	}
	list, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	known, err := d.store.q.KnownUIDs(ctx, queries.KnownUIDsParams{AccountID: accountID, UIDs: string(list)})
	return slices.DeleteFunc(out, func(uid string) bool { return slices.Contains(known, uid) }), err
}

// SetCategory puts a contact into a group that is only a name, or takes it out.
func (d *Editor) SetCategory(ctx context.Context, userID, id int64, name string, member bool) error {
	return again(func() error {
		o, err := d.store.dav.Object(ctx, userID, Kind, id)
		if err != nil {
			return err
		}
		text, err := vcard.Edit(o.Data, davstore.NewUID(), vcard.Change{Category: &vcard.CategoryChange{Name: name, Remove: !member}}, time.Now())
		if err != nil {
			return err
		}
		s, o, err := d.dav.Open(ctx, userID, id, o.ETag)
		if err != nil {
			return err
		}
		return s.Replace(o, text)
	})
}

// DeleteGroup removes a group, but none of its contacts. The result is for UndoGroup.
func (d *Editor) DeleteGroup(ctx context.Context, userID, id int64) (undo string, err error) {
	err = again(func() error {
		o, err := d.store.dav.Object(ctx, userID, groupKind, id)
		if err != nil {
			return err
		}
		s, o, err := d.groups.Open(ctx, userID, id, o.ETag)
		if err != nil {
			return err
		}
		if err := s.Remove(o); err != nil {
			return err
		}
		undo = d.groups.Keep(userID, o, "")
		return nil
	})
	return undo, err
}

// DeletedGroup says whose group someone can bring back, and in which address book it was.
func (d *Editor) DeletedGroup(userID int64, undo string) (owner, collectionID int64, ok bool) {
	return d.groups.Deleted(userID, undo)
}

// UndoGroup stores a deleted group again.
func (d *Editor) UndoGroup(ctx context.Context, userID int64, undo string) error {
	_, err := d.groups.Undo(ctx, userID, undo)
	return err
}
