package contacts

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/juggle55/scrinium/internal/contacts/queries"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Duplicate is two contacts that may be the same.
type Duplicate struct {
	Contact int64 `json:"contact"`
	Other   int64 `json:"other"`
	// Same is what they have in common.
	Same []SameIn `json:"same"`
}

// SameIn is where two contacts are the same.
type SameIn string

const (
	SameEmail SameIn = "email"
	SamePhone SameIn = "phone"
	SameName  SameIn = "name"
)

const (
	// maxSharing is how many contacts can have the same address or number. If there are more, it is
	// that of a company or the like, and says nothing.
	maxSharing    = 5
	maxDuplicates = 200
)

// Duplicates returns contacts of a user that look the same, in address books that can be changed. Both are
// always in the same account: many have the same people at two providers, and nothing is taken from one of them.
// Those with the most in common come first.
func (s *Store) Duplicates(ctx context.Context, userID int64) ([]Duplicate, error) {
	list, err := s.contacts(ctx, `(c.user_id = ? AND c.writable AND ? <> 0)`, ` ORDER BY k.object_id`, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.OwnUIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	uids, accounts := map[int64]string{}, map[int64]int64{}
	for _, r := range rows {
		uids[r.ObjectID], accounts[r.ObjectID] = r.UID, r.AccountID
	}
	known, err := s.q.NotDuplicates(ctx, userID)
	if err != nil {
		return nil, err
	}
	different := map[[2]string]bool{}
	for _, x := range known {
		different[[2]string{x.UID, x.Other}] = true
	}

	pairs := map[[2]int64]*Duplicate{}
	found := func(a, b *Contact, same SameIn) {
		key := [2]int64{a.ID, b.ID}
		if a.ID == b.ID || different[ordered(uids[a.ID], uids[b.ID])] {
			return
		}
		if pairs[key] == nil {
			pairs[key] = &Duplicate{Contact: a.ID, Other: b.ID}
		}
		if !slices.Contains(pairs[key].Same, same) {
			pairs[key].Same = append(pairs[key].Same, same)
		}
	}
	by := func(same SameIn, keys func(c *Contact) []string, equal func(a, b *Contact) bool) {
		type inAccount struct {
			id  int64
			key string
		}
		sharing := map[inAccount][]*Contact{}
		for i := range list {
			for _, key := range keys(&list[i]) {
				here := inAccount{accounts[list[i].ID], key}
				if at := sharing[here]; key != "" && (len(at) == 0 || at[len(at)-1] != &list[i]) {
					sharing[here] = append(at, &list[i])
				}
			}
		}
		for _, all := range sharing {
			if len(all) > maxSharing {
				if same != SameName {
					continue
				}
				// Such as after several imports. One after the other is enough.
				for i := 1; i < len(all); i++ {
					found(all[i-1], all[i], same)
				}
				continue
			}
			for i, a := range all {
				for _, b := range all[i+1:] {
					if equal(a, b) {
						found(a, b, same)
					}
				}
			}
		}
	}
	always := func(a, b *Contact) bool { return true }
	by(SameEmail, func(c *Contact) (out []string) {
		for _, addr := range c.Emails {
			out = append(out, strings.ToLower(addr))
		}
		return out
	}, always)
	by(SamePhone, func(c *Contact) (out []string) {
		for _, number := range c.Phones {
			out = append(out, vcard.EndOfNumber(number))
		}
		return out
	}, func(a, b *Contact) bool {
		return slices.ContainsFunc(a.Phones, func(x string) bool {
			return slices.ContainsFunc(b.Phones, func(y string) bool { return vcard.SameNumber(x, y) })
		})
	})
	by(SameName, func(c *Contact) []string { return []string{plainName(c.Name)} }, always)

	out := []Duplicate{}
	for _, d := range pairs {
		out = append(out, *d)
	}
	slices.SortFunc(out, func(a, b Duplicate) int {
		if len(a.Same) != len(b.Same) {
			return len(b.Same) - len(a.Same)
		}
		if a.Contact != b.Contact {
			return int(a.Contact - b.Contact)
		}
		return int(a.Other - b.Other)
	})
	return out[:min(len(out), maxDuplicates)], nil
}

// plainName compares names without case, accents, signs and the order of their words: "Muster, Ada"
// is Ada Muster.
func plainName(name string) string {
	letters := strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case unicode.IsLetter(r), unicode.IsNumber(r):
			return unicode.ToLower(r)
		}
		return ' '
	}, norm.NFD.String(name))
	words := strings.Fields(letters)
	slices.Sort(words)
	return strings.Join(words, " ")
}

func ordered(a, b string) [2]string { return [2]string{min(a, b), max(a, b)} }

// NotTheSame remembers that two contacts of a user are not the same.
func (d *Editor) NotTheSame(ctx context.Context, userID, contact, other int64) error {
	uids, err := d.uids(ctx, userID, 0, []int64{contact, other})
	if err != nil {
		return err
	}
	pair := ordered(vcard.Ref(uids[0]), vcard.Ref(uids[1]))
	if pair[0] == pair[1] {
		return nil // copies of one contact in two address books, which nothing tells apart
	}
	return d.store.q.AddNotDuplicate(ctx, queries.AddNotDuplicateParams{UserID: userID, UID: pair[0], Other: pair[1]})
}

// Merger is two contacts that should become one.
type Merger struct {
	// Keep stays, in its address book. Remove goes into it. Both have the version that the user saw.
	Keep       int64      `json:"keep"`
	KeepETag   string     `json:"keepEtag"`
	Remove     int64      `json:"remove"`
	RemoveETag string     `json:"removeEtag"`
	Take       vcard.Take `json:"take"`
}

// MergePreview is what one contact would be made of two.
type MergePreview struct {
	Contact Details `json:"contact"`
	// Dropped are lines that have no place in it.
	Dropped []string `json:"dropped"`
}

// open loads both contacts, and makes sure that they are those that the user saw.
func (d *Editor) open(ctx context.Context, userID int64, m Merger) (s *davstore.Session, keep, remove davstore.Object, err error) {
	if m.Keep == m.Remove {
		return nil, keep, remove, davstore.ErrNotFound
	}
	s, keep, err = d.dav.Open(ctx, userID, m.Keep, m.KeepETag)
	if err != nil {
		return nil, keep, remove, d.explain(ctx, err, userID, m.Keep)
	}
	_, remove, err = d.dav.Open(ctx, userID, m.Remove, m.RemoveETag)
	if err == nil && remove.AccountID != keep.AccountID {
		return nil, keep, remove, davstore.ErrOtherAccount
	}
	return s, keep, remove, d.explain(ctx, err, userID, m.Remove)
}

// PreviewMerge changes nothing.
func (d *Editor) PreviewMerge(ctx context.Context, userID int64, m Merger) (p MergePreview, err error) {
	_, keep, remove, err := d.open(ctx, userID, m)
	if err != nil {
		return p, err
	}
	text, dropped, err := vcard.Merge(keep.Data, remove.Data, davstore.NewUID(), m.Take, time.Now())
	if err != nil {
		return p, err
	}
	c, err := vcard.Parse(text)
	if err != nil {
		return p, err
	}
	keep.Data = text
	return MergePreview{details(keep, c), append([]string{}, dropped...)}, nil
}

// Merged is one contact that was made of two.
type Merged struct {
	Saved
	// Undo is for UndoMerge. It is empty if the other one is still there.
	Undo string `json:"undo,omitempty"`
}

// Merge makes one contact of two: first the one that stays gets everything, then the other one is
// deleted, and then groups get the one that stays. If something breaks in between, there is more
// than needed, instead of less.
func (d *Editor) Merge(ctx context.Context, userID int64, m Merger) (out Merged, err error) {
	s, keep, remove, err := d.open(ctx, userID, m)
	if err != nil {
		return out, err
	}
	text, _, err := vcard.Merge(keep.Data, remove.Data, davstore.NewUID(), m.Take, time.Now())
	if err != nil {
		return out, err
	}
	// Known before anything has changed.
	from, _, _ := Kind.Read(remove.Data)
	to, _, _ := Kind.Read(text)
	groups, err := d.store.q.GroupsWith(ctx, queries.GroupsWithParams{UID: vcard.Ref(from), AccountID: keep.AccountID})
	if err != nil {
		return out, err
	}
	if err := s.Replace(keep, text); err != nil {
		return out, d.explain(s.Ctx, err, userID, m.Keep)
	}
	if out.Saved, err = d.saved(s.Ctx, userID, m.Keep); err != nil {
		return out, err
	}
	if err := s.Remove(remove); err != nil {
		// Both are there. The one that stays has everything already.
		slog.Warn("cannot delete a contact after it was merged", "err", err)
		out.Warning = phrase.MergedButKept.Say()
		return out, nil
	}
	undo := undoneMerge{userID: userID, keep: d.dav.Keep(userID, keep, out.Contact.ETag), removed: d.dav.Keep(userID, remove, ""), from: from, to: to}
	for _, id := range groups {
		had, err := d.exchange(s.Ctx, userID, id, from, to)
		if err != nil {
			slog.Warn("cannot change a group after contacts were merged", "err", err)
			out.Warning = phrase.MergedNotInGroups.Say()
			continue
		}
		undo.groups = append(undo.groups, changedGroup{id, had})
	}
	out.Undo = d.merges.add(undo)
	return out, nil
}

// exchange puts one contact into a group in the place of another one. It tells whether it was
// there before.
func (d *Editor) exchange(ctx context.Context, userID, group int64, from, to string) (had bool, err error) {
	err = again(func() error {
		o, err := d.store.dav.Object(ctx, userID, groupKind, group)
		if err != nil {
			return err
		}
		c, err := vcard.Parse(o.Data)
		if err != nil {
			return err
		}
		had = slices.Contains(c.Members, vcard.Ref(to))
		return d.replaceGroup(ctx, userID, o, vcard.GroupChange{Add: []string{to}, Remove: []string{from}})
	})
	return had, err
}

// UndoMerge brings both contacts and their groups back. The warning says what is not as before.
func (d *Editor) UndoMerge(ctx context.Context, userID int64, key string) (warning phrase.Text, err error) {
	x, ok := d.merges.get(userID, key)
	if !ok {
		return nil, davstore.ErrUndoTooLate
	}
	ctx = context.WithoutCancel(ctx)
	// The other way round: at first there is more than needed.
	if _, err := d.dav.Undo(ctx, userID, x.removed); err != nil {
		return nil, err
	}
	d.merges.remove(key)
	if _, err := d.dav.Undo(ctx, userID, x.keep); err != nil {
		slog.Warn("cannot undo what has changed in a contact by merging", "err", err)
		warning = phrase.MergeHalfUndone.Say()
	}
	for _, g := range x.groups {
		change := vcard.GroupChange{Add: []string{x.from}}
		if !g.hadBoth {
			change.Remove = []string{x.to}
		}
		err := again(func() error {
			o, err := d.store.dav.Object(ctx, userID, groupKind, g.id)
			if errors.Is(err, davstore.ErrNotFound) {
				return nil // deleted meanwhile
			}
			if err != nil {
				return err
			}
			return d.replaceGroup(ctx, userID, o, change)
		})
		if err != nil {
			slog.Warn("cannot undo the change of a group", "err", err)
			warning = phrase.MergeHalfUndone.Say()
		}
	}
	return warning, nil
}

type changedGroup struct {
	id int64
	// hadBoth means that the contact that stays was a member already.
	hadBoth bool
}

// undoneMerge is what UndoMerge needs. The contacts are with those that were deleted, which also
// says when it is too late.
type undoneMerge struct {
	userID        int64
	keep, removed string
	from, to      string // UIDs
	groups        []changedGroup
}

type merges struct {
	mu   sync.Mutex
	keys []string // the oldest first
	list map[string]undoneMerge
}

const maxMerges = 100 // of all users

func (m *merges) add(x undoneMerge) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := rand.Text()
	m.keys = append(m.keys, key)
	m.list[key] = x
	if len(m.keys) > maxMerges {
		delete(m.list, m.keys[0])
		m.keys = m.keys[1:]
	}
	return key
}

func (m *merges) get(userID int64, key string) (undoneMerge, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	x, ok := m.list[key]
	return x, ok && x.userID == userID
}

func (m *merges) remove(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.list, key)
}

func (m *merges) forget(userID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, x := range m.list {
		if x.userID == userID {
			delete(m.list, key)
		}
	}
}
