package mailsync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
)

// Action is something to do with messages.
type Action string

const (
	Seen    Action = "seen"
	Unseen  Action = "unseen"
	Flag    Action = "flag"
	Unflag  Action = "unflag"
	Tag     Action = "tag" // with Keyword
	Untag   Action = "untag"
	Move    Action = "move"
	Archive Action = "archive"
	Junk    Action = "junk"
	NotJunk Action = "notJunk" // from the junk folder to the inbox
	Trash   Action = "trash"
	Delete  Action = "delete" // for good, only in the trash
)

// These two are for package later. They are no constants, because those are what browsers can ask for.
var (
	PutAway = Action("putAway") // to the folder for later
	Return  = Action("return")  // from there to MailboxID, or to the inbox if that is 0 or gone
)

// maxLookups limits searching for moved messages one by one.
const maxLookups = 100

var (
	// ErrNoArchive means that the user has to pick a folder first.
	ErrNoArchive = errors.New("the account has no archive folder")
	// ErrOtherAccount means that a message cannot be moved to that folder.
	ErrOtherAccount = errors.New("the folder belongs to another account")
	// ErrHasRole means that a folder cannot be the archive, because it is the
	// trash, for example.
	ErrHasRole = errors.New("the folder has another purpose")
	// ErrNotInTrash means that a message must be moved to the trash first.
	ErrNotInTrash = errors.New("the message is not in the trash")
	// ErrReadElsewhere means that a message stays read, because the server says so,
	// and nothing may change there.
	ErrReadElsewhere = errors.New("the message is marked as read on the server")
	// ErrNoKeywords means that a mail server does not keep tags in a folder.
	ErrNoKeywords = errors.New("the folder keeps no keywords")
	// ErrNotRemoved means that a message is in both folders now.
	ErrNotRemoved = errors.New("the message was copied, but not removed")
)

// ErrOthersDeleted means that the server can only remove all messages marked
// as deleted at once, and that there are more than those of the request.
// Nothing was changed.
type ErrOthersDeleted struct{ Count int }

func (e *ErrOthersDeleted) Error() string {
	return fmt.Sprintf("%d other messages are marked as deleted", e.Count)
}

// Request is an action on messages of one user.
type Request struct {
	UserID       int64 // whose messages they are
	ActorID      int64 // who does it, if that is someone else
	IDs          []int64
	Action       Action
	MailboxID    int64  // only for Move
	Keyword      string // only for Tag and Untag
	AllowExpunge bool   // the user agreed to ErrOthersDeleted
	// OnlyIn is the folder where a message has to be still. Nothing happens to one that is elsewhere.
	OnlyIn int64
	// Unread are those that become unread, only for Return.
	Unread []int64
	// ReturnedAt is where they stand in the lists after Return.
	ReturnedAt time.Time
}

// Result tells what became of a message.
type Result struct {
	ID  int64
	Err error
	// MovedFrom is the folder the message was in before. It is 0 if the message
	// was not moved, or if it is not known where it is now.
	MovedFrom int64
}

// Act changes messages on the server and then in the cache. Messages of the
// same folder are handled with one command. There is a result for every id.
func (m *Manager) Act(ctx context.Context, r Request) ([]Result, error) {
	messages, err := m.cache.LocateAll(ctx, r.UserID, r.IDs)
	if err != nil {
		return nil, err
	}
	var target cache.Target
	if r.Action == Return && r.MailboxID != 0 {
		if target, err = m.cache.Target(ctx, r.UserID, r.MailboxID); err != nil && !errors.Is(err, cache.ErrNoFolder) {
			return nil, err
		}
	}
	if r.Action == Move {
		if target, err = m.cache.Target(ctx, r.UserID, r.MailboxID); err != nil {
			return nil, err
		}
	}
	// Go on if the browser gives up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openTimeout)
	defer cancel()

	byAccount := map[int64]map[int64][]cache.Location{} // account, folder
	for _, l := range messages {
		if byAccount[l.AccountID] == nil {
			byAccount[l.AccountID] = map[int64][]cache.Location{}
		}
		byAccount[l.AccountID][l.MailboxID] = append(byAccount[l.AccountID][l.MailboxID], l)
	}
	results := map[int64]Result{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, folders := range byAccount {
		wg.Go(func() {
			for _, group := range folders { // they share a connection
				a := action{manager: m, Request: r, target: target, messages: group, results: map[int64]Result{}}
				err := contain.Panics(func() error { return a.run(ctx) })
				mu.Lock()
				for _, l := range group {
					result, ok := a.results[l.ID]
					if !ok {
						result = Result{ID: l.ID, Err: err}
					}
					results[l.ID] = result
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	out := make([]Result, 0, len(r.IDs))
	for _, id := range r.IDs {
		result, ok := results[id]
		if !ok {
			result = Result{ID: id, Err: ErrGone}
		}
		out = append(out, result)
	}
	return out, nil
}

// MarkHere remembers what a user has read in an account that is only read. Nothing
// changes on the server, and so a message that it counts as read stays read. owner is
// whose account it is. There is a result for every id.
func (m *Manager) MarkHere(ctx context.Context, owner, userID int64, ids []int64, seen bool) ([]Result, error) {
	messages, err := m.cache.LocateAll(ctx, owner, ids)
	if err != nil {
		return nil, err
	}
	type folder struct{ account, mailbox int64 }
	var mine []int64
	folders := map[folder]bool{}
	results := map[int64]Result{}
	for _, l := range messages {
		result := Result{ID: l.ID}
		switch {
		case !l.Seen():
			mine = append(mine, l.ID)
			folders[folder{l.AccountID, l.MailboxID}] = true
		case !seen:
			result.Err = ErrReadElsewhere
		}
		results[l.ID] = result
	}
	changed, err := m.cache.MarkHere(ctx, userID, mine, seen)
	if err != nil {
		return nil, err
	}
	if changed {
		for f := range folders {
			m.changed(userID, f.account, f.mailbox)
		}
	}
	out := make([]Result, 0, len(ids))
	for _, id := range ids {
		result, ok := results[id]
		if !ok {
			result = Result{ID: id, Err: ErrGone}
		}
		out = append(out, result)
	}
	return out, nil
}

// action is what happens to the messages of one folder.
type action struct {
	Request
	manager  *Manager
	target   cache.Target
	messages []cache.Location
	results  map[int64]Result // where it differs from the outcome of run
}

func (a *action) run(ctx context.Context) error {
	from := a.messages[0]
	if a.OnlyIn != 0 && from.MailboxID != a.OnlyIn {
		return nil
	}
	conn, err := a.manager.opener.toChange(ctx, from.AccountID)
	if err != nil {
		return err
	}
	switch a.Action {
	case Seen, Unseen, Flag, Unflag, Tag, Untag:
		for try := 1; ; try++ {
			err := a.setFlag(ctx, conn)
			if !conn.dropped(ctx, err, try) {
				return err
			}
			if conn, err = a.manager.opener.toChange(ctx, from.AccountID); err != nil {
				return err
			}
		}
	case Delete:
		if from.Role != cache.Trash {
			return ErrNotInTrash
		}
		return a.remove(ctx, conn)
	case Archive:
		if a.target, err = a.manager.cache.RoleTarget(ctx, from.AccountID, cache.Archive); errors.Is(err, cache.ErrNoFolder) {
			return ErrNoArchive
		} else if err != nil {
			return err
		}
	case Junk:
		if a.target, err = a.manager.roleTarget(ctx, from.AccountID, cache.Junk, "Junk"); err != nil {
			return err
		}
	case PutAway:
		if a.target, err = a.manager.laterFolder(ctx, from.AccountID); err != nil {
			return err
		}
	case Return:
		if from.Role != cache.Later {
			return ErrGone // someone was faster
		}
		if a.target.ID == 0 || a.target.Role == cache.Later {
			if a.target, err = a.manager.cache.RoleTarget(ctx, from.AccountID, cache.Inbox); err != nil {
				return err
			}
		}
	case NotJunk:
		if from.Role != cache.Junk {
			return nil // nobody says that it is
		}
		if a.target, err = a.manager.cache.RoleTarget(ctx, from.AccountID, cache.Inbox); err != nil {
			return err
		}
	case Trash:
		if a.target, err = a.manager.roleTarget(ctx, from.AccountID, cache.Trash, "Trash"); err != nil {
			return err
		}
	}
	// The folder can be there while the connections of whoever has made it are still to end, see
	// hold. A move that breaks off is not repeated, because the server may have done it.
	a.manager.settled(from.AccountID)
	if conn, err = a.manager.opener.toChange(ctx, from.AccountID); err != nil {
		return err
	}
	switch {
	case a.target.AccountID != from.AccountID:
		return ErrOtherAccount
	case a.target.ID == from.MailboxID:
		return nil // there already
	}
	return a.move(ctx, conn)
}

// roleTarget returns the folder with a role, and creates it if necessary. After that, the
// connection of the opener is another one.
func (m *Manager) roleTarget(ctx context.Context, accountID int64, role cache.Role, name string) (cache.Target, error) {
	return m.targetOr(ctx, accountID, role, func() error {
		return m.changeFolders(ctx, accountID, func(c *conn, _ []cache.Folder) error {
			_, err := c.roleFolder(role, name)
			return err
		})
	})
}

// targetOr returns the folder with a role, after create if there is none. Whoever asks meanwhile
// waits for that one: creating it again would end the connection that the first one uses by then.
func (m *Manager) targetOr(ctx context.Context, accountID int64, role cache.Role, create func() error) (cache.Target, error) {
	target, err := m.cache.RoleTarget(ctx, accountID, role)
	if !errors.Is(err, cache.ErrNoFolder) {
		return target, err
	}
	m.mu.Lock()
	for m.creating[accountID] != nil {
		over := m.creating[accountID]
		m.mu.Unlock()
		<-over
		m.mu.Lock()
	}
	over := make(chan struct{})
	m.creating[accountID] = over
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.creating, accountID)
		close(over)
	}()
	if target, err = m.cache.RoleTarget(ctx, accountID, role); !errors.Is(err, cache.ErrNoFolder) {
		return target, err
	}
	if err := create(); err != nil {
		return target, err
	}
	return m.cache.RoleTarget(ctx, accountID, role)
}

// CreateArchive creates a folder for archived messages.
func (m *Manager) CreateArchive(ctx context.Context, userID, accountID int64) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openTimeout)
	defer cancel()
	target, err := m.roleTarget(ctx, accountID, cache.Archive, "Archive")
	if err == nil {
		m.changed(userID, accountID, target.ID)
	}
	return err
}

// SetArchive makes an existing folder the one for archived messages.
func (m *Manager) SetArchive(ctx context.Context, userID, accountID, mailboxID int64) error {
	target, err := m.cache.Target(ctx, userID, mailboxID)
	if err != nil {
		return err
	}
	if target.AccountID != accountID {
		return ErrOtherAccount
	}
	if target.Role != "" && target.Role != cache.Archive {
		return ErrHasRole
	}
	if err := m.cache.SetArchive(ctx, target); err != nil {
		return err
	}
	m.changed(userID, accountID, mailboxID)
	return nil
}

func (m *Manager) changed(userID, accountID, mailboxID int64) {
	m.hub.Publish(userID, events.Event{Type: events.TypeMailboxChanged,
		Data: events.MailboxChanged{AccountID: accountID, MailboxID: mailboxID}})
}

// existing asks which of the messages are still on the server, and forgets the
// others. Commands ignore unknown UIDs without an error. This also finds out
// whether the connection works before anything is changed.
func (a *action) existing(ctx context.Context, c *imapclient.Client) ([]cache.Location, imap.UIDSet, error) {
	// Servers may hide what arrived since the folder was opened.
	if err := c.Noop().Wait(); err != nil {
		return nil, nil, err
	}
	var all, found imap.UIDSet
	for _, l := range a.messages {
		all.AddNum(imap.UID(l.UID))
	}
	uids, err := searchUIDs(c, &imap.SearchCriteria{UID: []imap.UIDSet{all}})
	if err != nil {
		return nil, nil, err
	}
	for _, uid := range uids {
		if all.Contains(uid) { // never touch what nobody asked for
			found.AddNum(uid)
		}
	}
	var messages []cache.Location
	var gone []uint32
	for _, l := range a.messages {
		if found.Contains(imap.UID(l.UID)) {
			messages = append(messages, l)
			continue
		}
		gone = append(gone, l.UID)
		a.results[l.ID] = Result{ID: l.ID, Err: ErrGone}
	}
	if len(gone) > 0 {
		from := a.messages[0]
		if err := a.manager.cache.Delete(ctx, from.MailboxID, gone); err != nil {
			return nil, nil, err
		}
		a.manager.changed(a.UserID, from.AccountID, from.MailboxID)
	}
	return messages, found, nil
}

// flag is what the action sets or removes. A server that does not keep a keyword would accept it, and forget it at once.
func (a *action) flag(conn *openConn) (imap.Flag, error) {
	switch a.Action {
	case Flag, Unflag:
		return imap.FlagFlagged, nil
	case Tag, Untag:
		if f := imap.Flag(a.Keyword); a.Action == Untag || conn.canKeep(f) {
			return f, nil
		}
		return "", ErrNoKeywords
	}
	return imap.FlagSeen, nil
}

func (a *action) setFlag(ctx context.Context, conn *openConn) error {
	from := a.messages[0]
	return conn.do(ctx, from, func(c *imapclient.Client) error {
		messages, uids, err := a.existing(ctx, c)
		if err != nil || len(messages) == 0 {
			return err
		}
		flag, err := a.flag(conn)
		if err != nil {
			return err
		}
		changed, err := a.manager.storeFlag(ctx, c, from.MailboxID, uids, flag, a.Action == Seen || a.Action == Flag || a.Action == Tag)
		if err == nil && a.Action == Unseen { // from when it could only be read
			ids := make([]int64, len(messages))
			for i, l := range messages {
				ids[i] = l.ID
			}
			var here bool
			here, err = a.manager.cache.MarkHere(ctx, cmp.Or(a.ActorID, a.UserID), ids, false)
			changed = changed || here
		}
		if changed {
			a.manager.changed(a.UserID, from.AccountID, from.MailboxID)
		}
		return err
	})
}

// storeFlag sets or removes a flag of messages in the open folder on the server, and then in the cache.
func (m *Manager) storeFlag(ctx context.Context, c *imapclient.Client, mailboxID int64, uids imap.UIDSet, flag imap.Flag, set bool) (changed bool, err error) {
	op := imap.StoreFlagsAdd
	if !set {
		op = imap.StoreFlagsDel
	}
	if err := c.Store(uids, &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{flag}}, nil).Close(); err != nil {
		return false, err
	}
	// What the server says now, which may include changes made elsewhere.
	fetched, err := c.Fetch(uids, &imap.FetchOptions{UID: true, Flags: true}).Collect()
	if err != nil {
		return false, err
	}
	var updates []cache.FlagUpdate
	for _, f := range fetched {
		if f.UID != 0 {
			updates = append(updates, cache.FlagUpdate{UID: uint32(f.UID), Flags: toFlags(f.Flags)})
		}
	}
	return m.cache.UpdateFlags(ctx, mailboxID, updates)
}

// remove deletes messages for good.
func (a *action) remove(ctx context.Context, conn *openConn) error {
	from := a.messages[0]
	return conn.do(ctx, from, func(c *imapclient.Client) error {
		messages, uids, err := a.existing(ctx, c)
		if err != nil || len(messages) == 0 {
			return err
		}
		if err := a.checkExpunge(c, uids); err != nil {
			return err
		}
		if err := expunge(c, uids); err != nil {
			return finalError{err}
		}
		return a.forget(ctx, messages)
	})
}

// checkExpunge makes sure that expunge removes nothing else.
func (a *action) checkExpunge(c *imapclient.Client, uids imap.UIDSet) error {
	if a.AllowExpunge {
		return nil
	}
	return othersDeleted(c, uids)
}

func othersDeleted(c *imapclient.Client, uids imap.UIDSet) error {
	if c.Caps().Has(imap.CapUIDPlus) {
		return nil
	}
	deleted, err := searchUIDs(c, &imap.SearchCriteria{Flag: []imap.Flag{imap.FlagDeleted}})
	if err != nil {
		return err
	}
	others := 0
	for _, uid := range deleted {
		if !uids.Contains(uid) {
			others++
		}
	}
	if others > 0 {
		return &ErrOthersDeleted{others}
	}
	return nil
}

// expunge removes messages. If that fails, it tries to leave them unmarked.
func expunge(c *imapclient.Client, uids imap.UIDSet) error {
	mark := func(op imap.StoreFlagsOp) error {
		return c.Store(uids, &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close()
	}
	err := mark(imap.StoreFlagsAdd)
	if err == nil {
		if c.Caps().Has(imap.CapUIDPlus) {
			err = c.UIDExpunge(uids).Close()
		} else {
			err = c.Expunge().Close()
		}
	}
	if err != nil {
		mark(imap.StoreFlagsDel) //nolint:errcheck // the first error counts
	}
	return err
}

func (a *action) forget(ctx context.Context, messages []cache.Location) error {
	var uids []uint32
	for _, l := range messages {
		uids = append(uids, l.UID)
	}
	from := a.messages[0]
	err := a.manager.cache.Delete(ctx, from.MailboxID, uids)
	a.manager.changed(a.UserID, from.AccountID, from.MailboxID)
	return err
}

func (a *action) move(ctx context.Context, conn *openConn) error {
	from := a.messages[0]
	return conn.do(ctx, from, func(c *imapclient.Client) error {
		messages, uids, err := a.existing(ctx, c)
		if err != nil || len(messages) == 0 {
			return err
		}
		if !c.Caps().Has(imap.CapMove) {
			if err := a.checkExpunge(c, uids); err != nil {
				return err
			}
		}
		if a.Action == Return {
			if err := a.markUnread(c, messages); err != nil {
				return err
			}
			if messages, uids, err = a.withoutCopies(ctx, conn, messages, uids); err != nil || len(messages) == 0 {
				return err
			}
		}
		unlearn, err := teach(conn, uids, from.Role, a.target.Role)
		if err != nil {
			return err
		}
		validity, dest, err := transfer(c, uids, a.target.Name)
		if err != nil {
			unlearn()
			a.manager.Poke(from.AccountID) // some may be there already
			return finalError{err}
		}
		return a.moved(ctx, conn, messages, validity, dest)
	})
}

// transfer moves messages of the open folder to another one. Without MOVE, that removes
// everything that is marked as deleted, see othersDeleted.
func transfer(c *imapclient.Client, uids imap.UIDSet, to string) (validity uint32, dest []imap.UID, err error) {
	if c.Caps().Has(imap.CapMove) {
		data, err := c.Move(uids, to).Wait()
		if err != nil {
			return 0, nil, err
		}
		return data.UIDValidity, destUIDs(data.SourceUIDs, data.DestUIDs, uids), nil
	}
	// Not Client.Move: it sends all commands at once, so the messages
	// would be lost if the server refuses to copy them.
	data, err := c.Copy(uids, to).Wait()
	if err != nil {
		return 0, nil, err
	}
	if err := expunge(c, uids); err != nil {
		return 0, nil, fmt.Errorf("%w: %w", ErrNotRemoved, err)
	}
	return data.UIDValidity, destUIDs(data.SourceUIDs, data.DestUIDs, uids), nil
}

// teach marks messages of the open folder as junk or not, because the filters of some
// servers learn from that. What is about to go to the trash says nothing. A server that
// refuses it still moves the messages. The function that it returns takes it back.
func teach(conn *openConn, uids imap.UIDSet, from, to cache.Role) (undo func(), err error) {
	is, isNot := imap.FlagJunk, imap.FlagNotJunk
	switch {
	case from == to || to == cache.Trash || from != cache.Junk && to != cache.Junk:
		return func() {}, nil
	case to != cache.Junk:
		is, isNot = isNot, is
	}
	mark := func(op imap.StoreFlagsOp, flag imap.Flag) error {
		if !conn.canKeep(flag) {
			return nil
		}
		err := conn.client.Store(uids, &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{flag}}, nil).Close()
		var refused *imap.Error
		if errors.As(err, &refused) {
			return nil
		}
		return err
	}
	if err := errors.Join(mark(imap.StoreFlagsDel, isNot), mark(imap.StoreFlagsAdd, is)); err != nil {
		return nil, err
	}
	return func() { mark(imap.StoreFlagsDel, is) }, nil //nolint:errcheck // the first error counts
}

// canKeep says whether the selected folder stores a keyword.
func (c *openConn) canKeep(flag imap.Flag) bool {
	return slices.ContainsFunc(c.keeps, func(f imap.Flag) bool {
		return f == imap.FlagWildcard || strings.EqualFold(string(f), string(flag))
	})
}

// destUIDs returns the new UIDs in the order of the old ones, or nil if the
// server did not name them all.
func destUIDs(source, dest imap.NumSet, sent imap.UIDSet) []imap.UID {
	from, err1 := listUIDs(source)
	to, err2 := listUIDs(dest)
	want, err3 := listUIDs(sent)
	if err1 != nil || err2 != nil || err3 != nil || !slices.Equal(from, want) || len(to) != len(want) {
		return nil
	}
	return to
}

// moved updates the cache after messages were moved. From here on errors must
// not look like the move failed.
func (a *action) moved(ctx context.Context, conn *openConn, messages []cache.Location, validity uint32, dest []imap.UID) error {
	from := a.messages[0]
	slices.SortFunc(messages, func(x, y cache.Location) int { return cmp.Compare(x.UID, y.UID) }) // like dest
	uids := map[int64]uint32{}
	if len(messages) == 1 && len(dest) == 1 {
		uids[messages[0].ID] = uint32(dest[0])
	} else {
		var err error
		if validity, uids, err = lookup(conn, a.target.Name, messages, dest); err != nil {
			slog.Warn("cannot follow moved messages", "account", from.AccountID, "err", err)
		}
	}
	mark, err := a.manager.cache.Bookmark(ctx, a.target.ID)
	if err != nil || mark.UIDValidity != 0 && mark.UIDValidity != validity {
		uids = nil // the next sync starts anew
	}

	var known, unknown []cache.Location
	for _, l := range messages {
		if uids[l.ID] != 0 {
			known = append(known, l)
		} else {
			unknown = append(unknown, l)
		}
	}
	if err := a.manager.cache.Move(ctx, known, a.target, validity, uids, a.ReturnedAt); err != nil {
		slog.Warn("cannot follow moved messages", "account", from.AccountID, "err", err)
		known, unknown = nil, messages
	}
	for _, l := range known {
		a.results[l.ID] = Result{ID: l.ID, MovedFrom: from.MailboxID}
	}
	if err := a.forget(ctx, unknown); err != nil {
		slog.Warn("cannot follow moved messages", "account", from.AccountID, "err", err)
	}
	if len(unknown) > 0 {
		a.manager.Poke(from.AccountID) // loads them again
	}
	a.manager.changed(a.UserID, from.AccountID, a.target.ID)
	return nil
}

// lookup finds moved messages in their new folder. go-imap sorts the UIDs the
// server names, so with several it is not certain which is which. A wrong
// guess could later delete the wrong message, so compare the Message-IDs.
func lookup(conn *openConn, folder string, messages []cache.Location, dest []imap.UID) (validity uint32, uids map[int64]uint32, err error) {
	uids = map[int64]uint32{}
	if dest == nil && len(messages) > maxLookups {
		return 0, uids, nil
	}
	c := conn.client
	conn.selected = "" // the next request opens its folder again
	sel, err := c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return 0, uids, err
	}
	if dest != nil {
		fetched, err := c.Fetch(imap.UIDSetNum(dest...), &imap.FetchOptions{UID: true, Envelope: true}).Collect()
		if err != nil {
			return 0, uids, err
		}
		ids := map[imap.UID]string{}
		for _, f := range fetched {
			if f.Envelope != nil {
				ids[f.UID] = f.Envelope.MessageID
			}
		}
		for i, l := range messages {
			if id, ok := ids[dest[i]]; ok && id == l.MessageID && id != "" {
				uids[l.ID] = uint32(dest[i])
			}
		}
		return sel.UIDValidity, uids, nil
	}
	for _, l := range messages {
		if l.MessageID == "" {
			continue
		}
		found, err := searchMessageID(c, l.MessageID)
		if err != nil {
			return 0, uids, err
		}
		if len(found) == 1 {
			uids[l.ID] = uint32(found[0])
		}
	}
	return sel.UIDValidity, uids, nil
}
