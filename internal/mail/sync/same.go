package mailsync

import (
	"context"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

// Whether a folder on the server is one that Scrinium knows. What users have chosen hangs from a folder: who may see it, and
// what they have read in it. Above all, a share must not pass to another folder, so in doubt it is not the same. The name
// proves nothing, because anyone can delete a folder and make another one with its name. Nor does UIDVALIDITY alone:
// some servers give the same to folders that are made at the same time.

// evidenceEach is how many of the newest and of the oldest messages are compared.
const evidenceEach = 5

// proven says whether enough messages were found again: half of them, but at least three, or all if there are fewer.
func proven(found, asked int) bool {
	return asked > 0 && found >= min(asked, max(3, (asked+1)/2))
}

// recognizeFolders finds the folders that another program has renamed since the last time, and renames them in
// the cache, so that they keep their messages, shares and what was read. folders are those on the server. It costs nothing
// unless one is missing and another one is new.
func recognizeFolders(ctx context.Context, store *cache.Store, accountID int64, c *conn, folders []cache.Folder) (renamed []int64, err error) {
	boxes, err := store.Boxes(ctx, accountID)
	if err != nil {
		return nil, err
	}
	var missing []cache.SyncBox
	for _, b := range boxes {
		if b.UIDValidity != 0 && !slices.ContainsFunc(folders, func(f cache.Folder) bool { return f.Name == b.Name }) {
			missing = append(missing, b)
		}
	}
	if len(missing) == 0 {
		return nil, nil
	}
	evidence := map[int64][]cache.Evidence{}
	for _, b := range missing {
		if evidence[b.ID], err = store.Evidence(ctx, b.ID, evidenceEach); err != nil {
			return nil, err
		}
	}

	// Which of the missing ones each new folder could be.
	type pair struct {
		old cache.SyncBox
		now string
	}
	var pairs []pair
	possible := map[string][]cache.SyncBox{} // by their UIDs alone
	for _, f := range folders {
		if slices.ContainsFunc(boxes, func(b cache.SyncBox) bool { return b.Name == f.Name }) {
			continue
		}
		status, err := c.Status(f.Name, &imap.StatusOptions{UIDNext: true, UIDValidity: true}).Wait()
		if skip, err := skippable(err); err != nil {
			return nil, err
		} else if skip {
			continue
		}
		for _, b := range missing {
			if status.UIDValidity == b.UIDValidity && (status.UIDNext == 0 || uint32(status.UIDNext) >= b.UIDNext) {
				possible[f.Name] = append(possible[f.Name], b)
			}
		}
		same, err := c.sameByUID(f.Name, possible[f.Name], evidence)
		if err != nil {
			return nil, err
		}
		for _, b := range same {
			pairs = append(pairs, pair{b, f.Name})
		}
	}

	// If it could be another one as well, nobody knows.
	names := map[int64]string{}
	for _, p := range pairs {
		if !slices.ContainsFunc(pairs, func(o pair) bool { return o != p && (o.now == p.now || o.old.ID == p.old.ID) }) {
			names[p.old.ID] = p.now
		}
	}
	// A folder without messages to compare goes with the one that it is inside of, if it has the same place there.
	for _, b := range missing {
		if len(evidence[b.ID]) > 0 || b.Delimiter == "" {
			continue
		}
		for _, around := range missing {
			now, known := names[around.ID]
			inside, ok := strings.CutPrefix(b.Name, around.Name+b.Delimiter)
			if !known || !ok {
				continue
			}
			name := now + b.Delimiter + inside
			if slices.ContainsFunc(possible[name], func(o cache.SyncBox) bool { return o.ID == b.ID }) && !slices.ContainsFunc(pairs, func(p pair) bool { return p.now == name }) {
				names[b.ID] = name
			}
		}
	}
	for _, b := range missing {
		if name, ok := names[b.ID]; ok {
			// Without a delimiter, so that only this one is renamed: those inside have to prove it, too.
			if err := store.Rename(ctx, accountID, cache.Folder{Name: b.Name}, name); err != nil {
				return renamed, err
			}
			renamed = append(renamed, b.ID)
		}
	}
	return renamed, nil
}

// sameByUID opens a folder, and returns those of boxes whose messages are there, with the same UIDs. One other message
// with such a UID is enough to say that it is not that folder.
func (c *conn) sameByUID(name string, boxes []cache.SyncBox, evidence map[int64][]cache.Evidence) (same []cache.SyncBox, err error) {
	var uids []imap.UID
	for _, b := range boxes {
		for _, e := range evidence[b.ID] {
			uids = append(uids, imap.UID(e.UID))
		}
	}
	if len(uids) == 0 {
		return nil, nil
	}
	if _, err := c.Select(name, &imap.SelectOptions{ReadOnly: true, CondStore: c.condStore}).Wait(); err != nil {
		_, err = skippable(err)
		return nil, err
	}
	there, err := c.messageIDs(uids)
	if err != nil {
		return nil, err
	}
	for _, b := range boxes {
		if sameMessages(evidence[b.ID], there) {
			same = append(same, b)
		}
	}
	return same, nil
}

// sameMessages compares what is known of a folder with the messages that have these UIDs on the server.
func sameMessages(known []cache.Evidence, there map[uint32]string) bool {
	found := 0
	for _, e := range known {
		id, ok := there[e.UID]
		if ok && id != e.MessageID {
			return false
		}
		if ok {
			found++
		}
	}
	return proven(found, len(known))
}

// messageIDs returns the Message-IDs of messages in the open folder.
func (c *conn) messageIDs(uids []imap.UID) (map[uint32]string, error) {
	messages, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, Envelope: true}).Collect()
	if err != nil {
		return nil, err
	}
	there := map[uint32]string{}
	for _, m := range messages {
		if m.UID != 0 && m.Envelope != nil {
			there[uint32(m.UID)] = m.Envelope.MessageID
		}
	}
	return there, nil
}

// beginsAnew says what has become of a folder that has its old name, but whose UIDs may mean something else. anew
// means that they do, and same that it still is the same folder, such as after it was restored.
func (w *worker) beginsAnew(ctx context.Context, c *conn, box cache.SyncBox, mark cache.Bookmark, sel *imap.SelectData) (anew, same bool, err error) {
	if mark == (cache.Bookmark{}) {
		return false, false, nil
	}
	other := mark.UIDValidity != sel.UIDValidity
	if !other && (sel.UIDNext == 0 || uint32(sel.UIDNext) >= mark.UIDNext) {
		return false, false, nil
	}
	known, err := w.cache.Evidence(ctx, box.ID, evidenceEach)
	if err != nil {
		return false, false, err
	}
	if !other {
		// UIDs never go back, but a few servers count from the last message that is still there.
		var uids []imap.UID
		for _, e := range known {
			uids = append(uids, imap.UID(e.UID))
		}
		if len(uids) > 0 {
			there, err := c.messageIDs(uids)
			if err != nil || sameMessages(known, there) {
				return false, false, err
			}
		}
	}
	found := 0
	for _, e := range known {
		uids, err := searchMessageID(c.Client, e.MessageID)
		if err != nil {
			return false, false, err
		}
		if len(uids) > 0 {
			found++
		}
	}
	return true, proven(found, len(known)), nil
}
