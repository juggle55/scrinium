package cache

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func (e *searchEnv) exchanged(user int64, addresses ...string) string {
	e.t.Helper()
	list, err := e.store.Exchanged(e.t.Context(), user, addresses, 5)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, m := range list {
		if m.Sent {
			m.Subject += ">"
		}
		out = append(out, m.Subject)
	}
	return strings.Join(out, " ")
}

func TestExchanged(t *testing.T) {
	const anna = "anna@example.org"
	e := convEnv(t) // the user has the address me@x.test
	last := uint32(0)
	// The names of the messages say when they came.
	put := func(box string, d int, name string, change func(*Envelope)) {
		last++
		m := Envelope{UID: last, Subject: name, MessageID: name, ReceivedAt: day(d), From: Address{Addr: "x@x.test"}}
		change(&m)
		e.save(box, m)
	}
	from := func(addr string) func(*Envelope) { return func(m *Envelope) { m.From = Address{"Anna", addr} } }
	to := func(list ...string) func(*Envelope) {
		return func(m *Envelope) {
			m.From.Addr = "me@x.test"
			for _, a := range list {
				m.To = append(m.To, Address{"", a})
			}
		}
	}

	if got := e.exchanged(1, anna); got != "" {
		t.Errorf("without messages: %s", got)
	}
	put("1/INBOX", 1, "from", from(anna))
	put("2/Archive", 2, "to", to("x@x.test", "Anna@Example.ORG"))
	put("1/INBOX", 3, "cc", func(m *Envelope) { m.Cc = []Address{{"Bea", "bea@x.test"}, {"Anna", "ANNA@example.org"}} })
	// The index finds all of these.
	put("1/INBOX", 4, "longer", from("joanna@example.org"))
	put("1/INBOX", 5, "longer-domain", from("anna@example.org.uk"))
	put("1/INBOX", 6, "in-the-name", func(m *Envelope) { m.From = Address{anna, "other@x.test"} })
	put("1/INBOX", 7, "accents", to("ánna@example.org"))
	put("1/INBOX", 8, "only-the-subject "+anna, func(*Envelope) {})
	// These are left out.
	put("1/Junk", 9, "junk", from(anna))
	put("1/Trash", 10, "trash", from(anna))
	put("1/Drafts", 11, "drafts", to(anna))
	put("1/Archive", 12, "draft", func(m *Envelope) { to(anna)(m); m.Flags = Flags{`\Draft`} }) // as in "All Mail"
	put("3/INBOX", 13, "of-someone-else", from(anna))
	if got := e.exchanged(1, anna); got != "cc to> from" {
		t.Errorf("got %s", got)
	}
	if got := e.exchanged(1, "ANNA@EXAMPLE.org", "other@x.test", ""); got != "in-the-name cc to> from" {
		t.Errorf("two addresses: %s", got)
	}
	if got := e.exchanged(2, anna); got != "of-someone-else" {
		t.Errorf("of the other user: %s", got)
	}
	for _, list := range [][]string{nil, {""}, {"nobody@example.org"}, {`"`}, {`x" OR "anna`}, {"%"}, {"@"}} {
		if got := e.exchanged(1, list...); got != "" {
			t.Errorf("%q: %s", list, got)
		}
	}

	// Letters beyond ASCII, which SQLite does not know in lower case.
	put("1/INBOX", 14, "umlaut", from("JÖRG@müller.example"))
	for _, a := range []string{"jörg@müller.example", "Jörg@Müller.example", "JÖRG@MÜLLER.EXAMPLE"} {
		put("1/INBOX", 14, "as-"+a, from(a))
	}
	if got := strings.Count(e.exchanged(1, "Jörg@müller.example"), "as-"); got != 3 {
		t.Errorf("umlauts: %d of 3", got)
	}

	// A paused account.
	e.exec(`UPDATE accounts SET enabled = 0 WHERE id = 2`)
	if got := e.exchanged(1, anna); got != "cc from" {
		t.Errorf("paused: %s", got)
	}
	e.exec(`UPDATE accounts SET enabled = 1 WHERE id = 2`)

	// Only the newest.
	for i := range 6 {
		put("1/INBOX", 20+i, fmt.Sprint("n", i), from(anna))
	}
	if got := e.exchanged(1, anna); got != "n5 n4 n3 n2 n1" {
		t.Errorf("newest: %s", got)
	}
}

func TestExchangedCopies(t *testing.T) {
	const anna = "anna@example.org"
	e := convEnv(t)
	at := func(minute int) time.Time { return day(1).Add(time.Duration(minute) * time.Minute) }
	letter := func(uid uint32, id string, minute int, from, to string) Envelope {
		return Envelope{UID: uid, Subject: id, MessageID: id, ReceivedAt: at(minute), From: Address{Addr: from}, To: []Address{{Addr: to}}}
	}
	// In two folders, and in more than the first look has room for.
	e.folders(1, "INBOX", "Archive", "Trash", "Junk", "INBOX.Projects.2026", "a", "b", "c", "d", "e", "f")
	for i, box := range []string{"INBOX", "Archive", "INBOX.Projects.2026", "a", "b", "c", "d", "e", "f"} {
		for n := range 6 {
			e.save("1/"+box, letter(uint32(n+1), fmt.Sprint("n", n), n*60+i, anna, "me@x.test"))
		}
	}
	if got := e.exchanged(1, anna); got != "n5 n4 n3 n2 n1" {
		t.Errorf("got %s", got)
	}
	// The one in the inbox opens, although the others came later.
	list, err := e.store.Exchanged(t.Context(), 1, []string{anna}, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.MailboxID != e.boxes["1/INBOX"] || m.AccountID != 1 {
			t.Errorf("%+v is not in the inbox %d", m, e.boxes["1/INBOX"])
		}
	}

	// From one account of the user to the other one, and to Anna. The copy in the Sent folder
	// says who has written it, even if nobody knows the address.
	boxes, _, err := e.store.SyncFolders(t.Context(), 1, []Folder{{Name: "INBOX", Role: Inbox}, {Name: "Sent", Role: Sent}})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range boxes {
		e.boxes["1/"+b.Name] = b.ID
	}
	e.exec(`DELETE FROM messages`)
	e.save("1/Sent", letter(1, "both", 1, "alias@x.test", anna))
	e.save("2/INBOX", letter(1, "both", 2, "alias@x.test", anna))
	// Without a message id, nobody knows whether two are the same.
	e.save("1/INBOX", letter(20, "", 3, anna, "me@x.test"), letter(21, "", 4, anna, "me@x.test"))
	list, err = e.store.Exchanged(t.Context(), 1, []string{anna}, 5)
	if err != nil || len(list) != 3 {
		t.Fatalf("%+v %v", list, err)
	}
	if m := list[2]; m.Subject != "both" || !m.Sent || m.MailboxID != e.boxes["2/INBOX"] || m.AccountID != 2 {
		t.Errorf("%+v", m)
	}
}

// BenchmarkExchanged looks for the latest messages with someone among 100,000:
//
//	go test ./internal/mail/cache -run '^$' -bench Exchanged -benchtime 20x
func BenchmarkExchanged(b *testing.B) {
	e := convEnv(b)
	r := rand.New(rand.NewSource(1))
	boxes := []string{"1/INBOX", "2/INBOX", "1/Archive", "2/Archive", "1/Sent", "2/Sent", "1/Trash", "2/Junk"}
	const total, batch = 100_000, 200
	for i := 0; i < total; i += batch {
		box := boxes[i/batch%len(boxes)]
		list := make([]Envelope, batch)
		for j := range list {
			n := i + j + 1
			who := Address{"Someone", fmt.Sprintf("p%d@example.org", r.Intn(500))}
			switch {
			case n%5 == 0:
				who.Addr = "common@example.org"
			case n%5 == 1:
				who.Addr = "notrare@example.org" // the index finds it for rare@example.org
			}
			m := Envelope{UID: uint32(n), MessageID: fmt.Sprint("m", n), Subject: fmt.Sprint("Subject of number ", n), From: who, To: []Address{{"Me", "me@x.test"}}, Cc: []Address{{"Bea", "bea@x.test"}},
				ReceivedAt: time.Unix(1.4e9+int64(r.Intn(3e8)), 0)}
			if strings.HasSuffix(box, "Sent") {
				m.From, m.To = m.To[0], []Address{who}
			}
			list[j] = m
		}
		e.save(box, list...)
	}
	e.save("1/INBOX", Envelope{UID: 1_000_000, MessageID: "old", Subject: "old", From: Address{Addr: "once@example.org"}, ReceivedAt: time.Unix(1.3e9, 0)})
	for _, bench := range []struct {
		name string
		addr []string
		want int
	}{
		{"common", []string{"common@example.org"}, 5}, {"in every message", []string{"bea@x.test"}, 5}, {"one of 500", []string{"p7@example.org"}, 5},
		{"only the oldest", []string{"once@example.org"}, 1}, {"never", []string{"nobody@example.org"}, 0}, {"never, but 20,000 are similar", []string{"rare@example.org"}, 0},
		{"ten addresses", strings.Fields("p1@example.org p2@example.org p3@example.org p4@example.org p5@example.org p6@example.org p7@example.org p8@example.org p9@example.org common@example.org"), 5},
	} {
		b.Run(bench.name, func(b *testing.B) {
			for b.Loop() {
				if list, err := e.store.Exchanged(b.Context(), 1, bench.addr, 5); err != nil || len(list) != bench.want {
					b.Fatal(len(list), err)
				}
			}
		})
	}
}
