package cache

import (
	"testing"
	"time"
)

// TestSyncAfterMove stores what a sync has loaded before a message was moved away.
func TestSyncAfterMove(t *testing.T) {
	e := convEnv(t)
	from, to := e.boxes["1/INBOX"], e.boxes["1/Archive"]
	loaded := []Envelope{mail(1, "Ada", "one"), mail(2, "Bob", "two")}
	save := func(want bool, uids ...uint32) {
		t.Helper()
		changed, err := e.store.Save(t.Context(), from, loaded)
		if err != nil || changed != want {
			t.Errorf("changed %v, %v", changed, err)
		}
		got, err := e.store.UIDs(t.Context(), from)
		if err != nil || len(got) != len(uids) {
			t.Errorf("in the folder: %v, %v, want %v", got, err, uids)
		}
		for _, uid := range uids {
			if _, ok := got[uid]; !ok {
				t.Errorf("%d is missing", uid)
			}
		}
	}
	save(true, 1, 2)
	ids, err := e.store.IDs(t.Context(), from, loaded)
	if err != nil {
		t.Fatal(err)
	}
	l, err := e.store.Locate(t.Context(), 1, ids[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.Move(t.Context(), []Location{l}, Target{ID: to, AccountID: 1}, 1, map[int64]uint32{l.ID: 9}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	save(false, 2)
	// With a new validity, the UID can be that of another message.
	if err := e.store.BeginAgain(t.Context(), from, 2, true); err != nil {
		t.Fatal(err)
	}
	save(true, 1, 2)
}
