package contacts

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
	"github.com/juggle55/scrinium/internal/search"
)

func query(t testing.TB, text string) search.Query {
	t.Helper()
	q, err := search.Parse(text, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestSearch(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	sim.SetBook("alice", "h", "Hidden")
	sim.SetBook("bob", "b", "B")
	put := func(name string, extra ...string) {
		sim.Put("alice", "a", strings.ReplaceAll(name, " ", ""), davtest.Contact(name, name, extra...))
	}
	put("Zoë Öztürk", "EMAIL:zoe@example.org", "TEL:+49 170 1234567", "NOTE:Mag Boote, 100%")
	put("Ada Boot", "NICKNAME:Adi", "TEL:0170/99-88", "ORG:Werft")
	put("Bo", "ORG:Bootshaus", "TEL:0431 170", "PHOTO;ENCODING=b;TYPE=JPEG:"+base64.StdEncoding.EncodeToString([]byte("\xff\xd8\xffqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq")))
	put("Group", "KIND:group")
	sim.Put("alice", "h", "h", davtest.Contact("h", "Hidden Boot"))
	sim.Put("bob", "b", "b", davtest.Contact("b", "Bob Boot"))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Login(2, "bob", davtest.SimPassword)
	b.Wait("both", func() bool { return b.Count(`SELECT COUNT(*) FROM contacts`) == 5 })
	b.Exec(`UPDATE dav_collections SET hidden = 1 WHERE name = 'Hidden'`)

	for _, tt := range []struct{ query, want string }{
		{"boot", "Ada Boot, Bo, Zoë Öztürk"}, {"oztur", "Zoë Öztürk"}, {"ÖZT", "Zoë Öztürk"}, {"öz", "Zoë Öztürk"}, {"ÖZ", "Zoë Öztürk"}, {"boot -ada", "Bo, Zoë Öztürk"},
		{"adi werft", "Ada Boot"}, {"example.org", "Zoë Öztürk"}, {"100%", "Zoë Öztürk"}, {"0%", "Zoë Öztürk"}, {"group", ""}, {`"ada boot"`, "Ada Boot"}, {`"boot ada"`, ""},
		{"0170 1", "Zoë Öztürk, Ada Boot"}, {"0170 12", "Zoë Öztürk"}, {"0170", "Ada Boot, Bo, Zoë Öztürk"}, {"+49 (170) 12-34", "Zoë Öztürk"}, {"0049170", "Zoë Öztürk"}, {"0170 9988", "Ada Boot"}, {"9988", "Ada Boot"},
		{"ada 0170 99", "Ada Boot"}, {"0170 99 ada", "Ada Boot"}, {"99 ada 0170", "Ada Boot"}, {`"0170 1"`, "Zoë Öztürk"}, {"0431 170", "Bo"}, {"0170 -99", "Bo, Zoë Öztürk"}, {"17", "Ada Boot, Bo, Zoë Öztürk"},
		{"boot from:x", ""}, {"boot after:2026-01-01", ""}, {"-boot", ""}, {"", ""}, {"qqqq", ""}, {"PHOTO", ""},
		{`xx" OR "boot`, ""}, {"boot*", ""}, {"name:boot", ""}, {"NEAR(boot", ""}, {"{name}", ""}, {"--", ""},
	} {
		found, more, err := b.store.Search(context.Background(), 1, query(t, tt.query), 100)
		var got []string
		for _, c := range found {
			got = append(got, c.Name)
		}
		if err != nil || more || strings.Join(got, ", ") != tt.want {
			t.Errorf("%s: got %s, want %s, %v", tt.query, strings.Join(got, ", "), tt.want, err)
		}
	}
	if found, more, err := b.store.Search(context.Background(), 1, query(t, "boot"), 2); err != nil || len(found) != 2 || !more {
		t.Errorf("limit: %+v %v %v", found, more, err)
	}
	if found, _, err := b.store.Search(context.Background(), 2, query(t, "boot"), 100); err != nil || len(found) != 1 || found[0].Name != "Bob Boot" {
		t.Errorf("bob finds %+v %v", found, err)
	}
}

// BenchmarkSearch searches 5000 contacts:
//
//	go test ./internal/contacts -run '^$' -bench Search -benchtime 10x
func BenchmarkSearch(b *testing.B) {
	names := strings.Fields("Ada Bo Cem Dörte Émile Fatma Gülay Hanna Ines Jörg Kim Lena Mia Noah Öznur Paul Ruth Sven Tom Ümit")
	store := NewStore(storetest.Filled(b, Kind, 5000, func(i int) string {
		return davtest.Contact(fmt.Sprint(i), fmt.Sprintf("%s Beispiel %d", names[i%len(names)], i), fmt.Sprintf("EMAIL:p%d@example.org", i),
			fmt.Sprintf("TEL:+49 170 %07d", i*97), fmt.Sprintf("ORG:Firma %d", i%300), "NOTE:"+strings.Repeat("Lorem ipsum dolor ", 10))
	}))
	for _, text := range []string{"beispiel", "ada", "example beispiel", "0170 1", "ip", "nothing", "q9", "beispiel -ada"} {
		q := query(b, text)
		b.Run(text, func(b *testing.B) {
			for b.Loop() {
				if _, _, err := store.Search(context.Background(), 1, q, 200); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
