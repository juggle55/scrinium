package cache

import (
	"sync"
	"time"
)

// leaversKept is much longer than a sync needs to store what it has loaded.
const leaversKept = 10 * time.Minute

type place struct {
	mailboxID int64
	uid       uint32
}

// leavers are the places that messages were moved away from. A sync may have loaded such a folder
// just before, and must not store them there again. No server gives a UID to another message, so
// nothing else is kept out.
type leavers struct {
	mu  sync.Mutex
	all map[place]time.Time
}

func (l *leavers) add(messages []Location) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for p, at := range l.all {
		if now.Sub(at) > leaversKept {
			delete(l.all, p)
		}
	}
	if l.all == nil {
		l.all = map[place]time.Time{}
	}
	for _, m := range messages {
		l.all[place{m.MailboxID, m.UID}] = now
	}
}

func (l *leavers) has(mailboxID int64, uid uint32) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.all[place{mailboxID, uid}]
	return ok
}

func (l *leavers) forget(messages []Location) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, m := range messages {
		delete(l.all, place{m.MailboxID, m.UID})
	}
}

// clear is for a folder whose UIDs mean something else now.
func (l *leavers) clear(mailboxID int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for p := range l.all {
		if p.mailboxID == mailboxID {
			delete(l.all, p)
		}
	}
}
