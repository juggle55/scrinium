package mailsync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

// Lists show the start of each text. The sync loads it after the messages themselves,
// from the first bytes of their first text part: first for what is in a list on someone's
// screen, then for new mail, then for the newest messages of each folder. All others
// wait until a list shows them.

const (
	previewBatch  = 50       // messages that are read at once, so that nothing waits long for them
	inboxPreviews = 200      // newest messages that get one without being shown: two pages of a list
	otherPreviews = 50       // the same for each other folder, of which there may be hundreds
	maxWanted     = 1000     // messages that wait for one; the others get it when a list shows them
	previewStart  = 4 << 10  // bytes of a text, enough for 200 characters in any encoding
	previewHTML   = 8 << 10  // the same for HTML
	previewMore   = 32 << 10 // if that was only a quotation or a style sheet
	previewReads  = 3        // for one message at most
	previewDepth  = 20       // of parts inside of others
)

// errPreviews means that the connection was lost while it loaded previews.
var errPreviews = errors.New("the connection was lost while loading previews")

// previewQueue has the messages that need a preview soon, by their ids. Each list has the
// next one first.
type previewQueue struct {
	wake chan struct{} // there is something new

	mu      sync.Mutex
	shown   []int64 // in a list on someone's screen
	arrived []int64
}

// add puts messages in front of others.
func (q *previewQueue) add(list *[]int64, ids []int64) {
	if len(ids) == 0 {
		return
	}
	q.mu.Lock()
	known := make(map[int64]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	all := slices.Clone(ids)
	for _, id := range *list {
		if !known[id] {
			all = append(all, id)
		}
	}
	*list = all[:min(len(all), maxWanted)]
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// take removes the next ones.
func (q *previewQueue) take(n int) (ids []int64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, list := range []*[]int64{&q.shown, &q.arrived} {
		k := min(n-len(ids), len(*list))
		ids = append(ids, (*list)[:k]...)
		*list = (*list)[k:]
	}
	return ids
}

func (q *previewQueue) empty() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.shown)+len(q.arrived) == 0
}

// ShowPreviews loads the previews of messages in a list soon, if they have none. It does
// not wait for them.
func (m *Manager) ShowPreviews(messages []cache.Message) {
	byAccount := map[int64][]int64{}
	for i := range messages {
		if msg := &messages[i]; msg.NeedsPreview() {
			byAccount[msg.AccountID] = append(byAccount[msg.AccountID], msg.ID)
		}
	}
	for accountID, ids := range byAccount {
		m.statusMu.Lock()
		q := m.previews[accountID] // none if the account is paused
		m.statusMu.Unlock()
		if q != nil {
			q.add(&q.shown, ids)
		}
	}
}

// wantPreviews does the same for new messages.
func (w *worker) wantPreviews(ctx context.Context, mailboxID int64, envelopes []cache.Envelope) error {
	envelopes = envelopes[max(0, len(envelopes)-maxWanted):]
	byUID, err := w.cache.IDs(ctx, mailboxID, envelopes)
	if err != nil {
		return err
	}
	var ids []int64
	for _, uid := range slices.Backward(slices.Sorted(maps.Keys(byUID))) {
		ids = append(ids, byUID[uid])
	}
	w.wanted.add(&w.wanted.arrived, ids)
	return nil
}

// previewsWanted reports whether someone waits for previews, and it makes sense to try.
func (w *worker) previewsWanted() bool {
	return !w.wanted.empty() && !time.Now().Before(w.previewsFrom)
}

// loadPreviews loads what is wanted, and then what the newest messages of some folders are
// missing. It stops between two batches if it is interrupted, but not before the first one:
// a server that is always busy would never get there.
func (w *worker) loadPreviews(ctx context.Context, c *conn, boxes []cache.SyncBox, interrupted func() bool) error {
	for !time.Now().Before(w.previewsFrom) {
		list, err := w.nextPreviews(ctx, boxes)
		if err != nil || len(list) == 0 {
			return err
		}
		batches := w.batches(list)
		for i, batch := range batches {
			err := w.previewBatch(ctx, c, batch)
			if err == nil && !interrupted() && !time.Now().Before(w.previewsFrom) {
				continue
			}
			for _, rest := range batches[i+1:] {
				w.wanted.add(&w.wanted.arrived, ids(rest))
			}
			return err
		}
	}
	return nil
}

func ids(list []cache.NoPreview) (out []int64) {
	for _, m := range list {
		out = append(out, m.ID)
	}
	return out
}

func (w *worker) nextPreviews(ctx context.Context, boxes []cache.SyncBox) ([]cache.NoPreview, error) {
	for ids := w.wanted.take(previewBatch); len(ids) > 0; ids = w.wanted.take(previewBatch) {
		// Some may be gone, or were opened meanwhile.
		if list, err := w.cache.StillWithoutPreview(ctx, w.id, ids); err != nil || len(list) > 0 {
			return list, err
		}
	}
	for _, box := range boxes {
		newest := otherPreviews
		if box.Role == cache.Inbox {
			newest = inboxPreviews
		}
		if list, err := w.cache.WithoutPreview(ctx, box.ID, newest, previewBatch); err != nil || len(list) > 0 {
			return list, err
		}
	}
	return nil, nil
}

// batches puts messages of the same folder together. Those that have failed once are
// alone, so that one that breaks something does not keep the others from their previews.
func (w *worker) batches(list []cache.NoPreview) (out [][]cache.NoPreview) {
	byBox := map[int64]int{} // where they are in out
	for _, m := range list {
		if i, ok := byBox[m.MailboxID]; ok && !w.failedPreviews[m.ID] {
			out[i] = append(out[i], m)
			continue
		}
		if !w.failedPreviews[m.ID] {
			byBox[m.MailboxID] = len(out)
		}
		out = append(out, []cache.NoPreview{m})
	}
	return out
}

// previewBatch loads the previews of some messages in one folder. A message that fails
// for the second time gets an empty one, until someone opens it. The errors that it
// returns are the ones that end the use of the connection.
func (w *worker) previewBatch(ctx context.Context, c *conn, batch []cache.NoPreview) error {
	texts, failure := w.readPreviews(ctx, c, batch)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var found []cache.Preview
	var again []int64
	for _, m := range batch {
		text, ok := texts[imap.UID(m.UID)]
		if !ok && !w.failedPreviews[m.ID] {
			w.failedPreviews[m.ID] = true
			again = append(again, m.ID)
			continue
		}
		delete(w.failedPreviews, m.ID)
		found = append(found, cache.Preview{NoPreview: m, Snippet: text})
	}
	w.wanted.add(&w.wanted.arrived, again)
	changed, err := w.cache.AddPreviews(ctx, found)
	if err != nil {
		return err
	}
	if changed {
		w.publish(w.userID, events.Event{Type: events.TypePreviewsLoaded, Data: events.MailboxChanged{AccountID: w.id, MailboxID: batch[0].MailboxID}})
	}
	if failure == nil {
		w.previewBackoff.Worked()
		return nil
	}
	wait := w.previewBackoff.Next()
	w.previewsFrom = time.Now().Add(wait)
	// Not the error itself, which could quote what it could not read.
	var refused *imap.Error
	alive := errors.As(failure, &refused) || errors.Is(failure, errOtherFolder)
	w.log.Warn("cannot load previews", "messages", len(batch), "connected", alive, "wait", wait.Round(time.Second))
	if !alive {
		c.Close()
		return errPreviews
	}
	return nil
}

// errOtherFolder means that the UIDs belong to a folder that had the same name.
var errOtherFolder = errors.New("the folder was replaced")

// textPart is where a text is in a message.
type textPart struct {
	path []int // empty if it is all of the message
	mime.TextPart
}

// textReader reads the preview of one message.
type textReader struct {
	subject string
	parts   []textPart // that may have the text, the next one first
	raw     []byte     // what is there of it
	size    int        // what was asked for last
	reads   int        // answers so far
}

// next returns what to fetch.
func (r *textReader) next() *imap.FetchItemBodySection {
	part := r.parts[0]
	r.size = previewStart
	if len(r.raw) > 0 {
		r.size = previewMore
	} else if part.HTML {
		r.size = previewHTML
	}
	section := &imap.FetchItemBodySection{Part: part.path, Peek: true, Partial: &imap.SectionPartial{Offset: int64(len(r.raw)), Size: int64(r.size)}}
	if len(part.path) == 0 {
		section.Specifier = imap.PartSpecifierText
	}
	return section
}

// read returns the preview, if data was enough for one.
func (r *textReader) read(data []byte) (text string, done bool) {
	r.reads++
	first := len(r.raw) == 0
	r.raw = append(r.raw, data...)
	part := r.parts[0].TextPart
	part.Subject, part.Cut = r.subject, len(data) >= r.size
	contain.Panics(func() error { //nolint:errcheck // it stays empty
		text = mime.Preview(r.raw, part)
		return nil
	})
	if text == "" && !(first && part.Cut) {
		r.parts, r.raw = r.parts[1:], nil
	}
	return text, text != "" || len(r.parts) == 0
}

// readPreviews reads the texts of messages in one folder. Those that fail are missing in
// the answer, and those without a text have an empty one. Nothing changes on the server.
func (w *worker) readPreviews(ctx context.Context, c *conn, batch []cache.NoPreview) (map[imap.UID]string, error) {
	// go-imap's commands do not take a context.
	ctx, cancel := context.WithTimeout(ctx, w.opts.PreviewTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()

	texts := map[imap.UID]string{}
	folder := batch[0]
	sel, err := c.Select(folder.Mailbox, &imap.SelectOptions{ReadOnly: true, CondStore: c.condStore}).Wait()
	if err != nil {
		return texts, err
	}
	if sel.UIDValidity != folder.UIDValidity {
		return texts, errOtherFolder // the next sync notices, too
	}
	var set imap.UIDSet
	subjects := map[imap.UID]string{}
	for _, m := range batch {
		set.AddNum(imap.UID(m.UID))
		subjects[imap.UID(m.UID)] = m.Subject
	}
	structures, err := c.Fetch(set, &imap.FetchOptions{UID: true, BodyStructure: &imap.FetchItemBodyStructure{Extended: true}}).Collect()
	if err != nil {
		return texts, err
	}
	reading := map[imap.UID]*textReader{}
	for _, m := range structures {
		if _, ok := subjects[m.UID]; !ok || m.BodyStructure == nil {
			continue
		}
		if parts := textParts(m.BodyStructure, nil); len(parts) > 0 {
			reading[m.UID] = &textReader{subject: subjects[m.UID], parts: parts}
		} else {
			texts[m.UID] = ""
		}
	}

	for range previewReads {
		// One command for all that have their text at the same place.
		type request struct {
			section *imap.FetchItemBodySection
			uids    imap.UIDSet
		}
		requests := map[string]*request{}
		for _, uid := range slices.Sorted(maps.Keys(reading)) {
			section := reading[uid].next()
			key := fmt.Sprint(section.Part, *section.Partial)
			if requests[key] == nil {
				requests[key] = &request{section: section}
			}
			requests[key].uids.AddNum(uid)
		}
		for _, key := range slices.Sorted(maps.Keys(requests)) {
			err := c.fetchPart(requests[key].uids, requests[key].section, func(uid imap.UID, data []byte) {
				if r := reading[uid]; r != nil {
					if text, done := r.read(data); done {
						texts[uid] = text
						delete(reading, uid)
					}
				}
			})
			if err != nil {
				return texts, err
			}
		}
	}
	for uid, r := range reading {
		if r.reads == previewReads { // that is enough
			texts[uid] = ""
		}
	}
	return texts, nil
}

// fetchPart passes on the section of each message, but never more than was asked for.
func (c *conn) fetchPart(uids imap.UIDSet, section *imap.FetchItemBodySection, found func(uid imap.UID, data []byte)) error {
	cmd := c.Fetch(uids, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}})
	var readErr error
	for m := cmd.Next(); m != nil; m = cmd.Next() {
		var uid imap.UID
		var data []byte
		answered := false
		for item := m.Next(); item != nil; item = m.Next() {
			switch item := item.(type) {
			case imapclient.FetchItemDataUID:
				uid = item.UID
			case imapclient.FetchItemDataBodySection:
				answered = true
				if item.Literal != nil && readErr == nil {
					data, readErr = io.ReadAll(io.LimitReader(item.Literal, section.Partial.Size))
				}
			}
		}
		if answered && readErr == nil {
			found(uid, data)
		}
	}
	return cmp.Or(cmd.Close(), readErr)
}

// textParts returns the parts that are the text of a message, in the order in which
// package mime would take them: a plain text comes before the same one in HTML.
func textParts(bs imap.BodyStructure, path []int) (out []textPart) {
	switch bs := bs.(type) {
	case *imap.BodyStructureSinglePart:
		d := bs.Disposition()
		kind := bs.MediaType()
		if kind != "text/plain" && kind != "text/html" || bs.Filename() != "" || d != nil && strings.EqualFold(d.Value, "attachment") {
			return nil
		}
		part := textPart{path: path, TextPart: mime.TextPart{HTML: kind == "text/html", Encoding: bs.Encoding}}
		for name, value := range bs.Params {
			if strings.EqualFold(name, "charset") {
				part.Charset = value
			}
		}
		return []textPart{part}
	case *imap.BodyStructureMultiPart:
		if len(path) > previewDepth {
			return nil
		}
		for i, child := range bs.Children {
			out = append(out, textParts(child, append(slices.Clone(path), i+1))...)
		}
		if strings.EqualFold(bs.Subtype, "alternative") {
			slices.SortStableFunc(out, func(a, b textPart) int {
				switch {
				case a.HTML == b.HTML:
					return 0
				case b.HTML:
					return -1
				}
				return 1
			})
		}
	}
	return out
}
