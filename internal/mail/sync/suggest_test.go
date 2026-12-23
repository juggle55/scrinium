package mailsync

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/cache"
)

// Addresses from mail, as they are stored with the messages.
func TestSuggest(t *testing.T) {
	e := newEnv(t)
	e.start(password)
	e.manager.Close() // it would remove folders that only exist here
	ctx := context.Background()
	boxes, _, err := e.cache.SyncFolders(ctx, e.account.ID, []cache.Folder{{Name: "INBOX", Role: "inbox"}, {Name: "Sent", Role: "sent"}, {Name: "Junk", Role: "junk"}})
	e.must(err)
	save := func(box int, uid uint32, day int, from cache.Address, to ...cache.Address) {
		_, err := e.cache.Save(ctx, boxes[box].ID, []cache.Envelope{{UID: uid, From: from, To: to, ReceivedAt: time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC)}})
		e.must(err)
	}
	me := cache.Address{Addr: "alice@example.test"}
	save(0, 1, 1, cache.Address{Name: "Bob Old", Addr: "bob@x.test"}, me)
	save(0, 2, 5, cache.Address{Name: "Bob Builder", Addr: "Bob@x.test"}, me)
	save(0, 3, 6, cache.Address{Addr: "bob@x.test"}, me) // keeps the name
	save(0, 4, 9, cache.Address{Name: "Bobby", Addr: "bobby@y.test"}, cache.Address{Name: "100% real_name", Addr: "z@z.test"})
	save(1, 1, 2, me, cache.Address{Name: "Carol Bobson", Addr: "carol@x.test"})
	save(2, 1, 9, cache.Address{Name: "Bob Spam", Addr: "bob@spam.test"}, me)

	known := contacts.NewStore(davstore.NewStore(e.db, nil, nil))
	for query, want := range map[string]string{
		"bob": "carol@x.test bobby@y.test bob@x.test", "BUILD": "bob@x.test", "x.t": "carol@x.test bob@x.test",
		"100%": "z@z.test", "%": "", "real_": "z@z.test", "a_ice": "", " ": "", "alice@": "alice@example.test",
	} {
		list, err := known.Suggest(ctx, userID, query, 8)
		e.must(err)
		var got []string
		for _, a := range list {
			got = append(got, strings.ToLower(a.Addr))
			if strings.EqualFold(a.Addr, "bob@x.test") && a.Name != "Bob Builder" {
				t.Errorf("name = %q", a.Name)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: %v, want %s", query, got, want)
		}
	}
	if list, err := known.Suggest(ctx, 2, "bob", 8); err != nil || len(list) != 0 {
		t.Errorf("another user sees %v, %v", list, err)
	}
}
