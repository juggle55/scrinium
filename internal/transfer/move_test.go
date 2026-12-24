package transfer

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
)

// TestMoveBack moves an event away and back again. RustiCal remembers that it
// was there.
func TestMoveBack(t *testing.T) {
	davtest.Each(t, "frank", func(t *testing.T, server davtest.Server) {
		ctx := context.Background()
		names := []string{fmt.Sprint("A ", time.Now().UnixNano()), fmt.Sprint("B ", time.Now().UnixNano())}
		for _, name := range names {
			server.MakeCalendar(t, name, "#aa3300", "VEVENT")
		}
		b := storetest.New(t, server.URL.String(), calendar.Kind)
		b.Login(1, server.Username, server.Password)
		b.Wait("a sync", func() bool { return b.Sync.Resting(1, calendar.Kind) })
		editor := davstore.NewEditor(b.Store, b.Sync, calendar.Kind)
		var to []davstore.Collection
		for _, name := range names {
			var id int64
			if err := b.DB.QueryRow(`SELECT id FROM dav_collections WHERE name = ?`, name).Scan(&id); err != nil {
				t.Fatal(err)
			}
			c, err := editor.Target(ctx, 1, id)
			if err != nil {
				t.Fatal(err)
			}
			to = append(to, c)
		}
		s, err := editor.Session(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		text := davtest.Event(davstore.NewUID(), "20260105T090000Z", "Moving")
		id, err := s.Create(to[0], text)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []davstore.Collection{to[1], to[0], to[1]} {
			o, err := b.Store.Object(ctx, 1, calendar.Kind, id)
			if err != nil {
				t.Fatal(err)
			}
			var twice bool
			if id, twice, err = s.Move(o, c, text); err != nil || twice {
				t.Fatalf("to %s: twice %v, %v", c.Name, twice, err)
			}
		}
	})
}
