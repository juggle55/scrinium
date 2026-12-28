package accounts

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/secrets"
)

func senderStore(t *testing.T) (*Store, Account) {
	t.Helper()
	ctx := context.Background()
	database, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if _, err := database.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x'), (2, 'bob', 'x')`); err != nil {
		t.Fatal(err)
	}
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(database, box)
	a, err := s.Create(ctx, 1, Settings{Mail: &MailSettings{Email: "me@example.org", Username: "me", IMAPHost: "x", IMAPPort: 1, IMAPSecurity: connect.TLS, SMTPHost: "x", SMTPPort: 1, SMTPSecurity: connect.TLS}}, MailPassword("password"))
	if err != nil {
		t.Fatal(err)
	}
	return s, a
}

func TestSenders(t *testing.T) {
	ctx := context.Background()
	s, a := senderStore(t)
	if len(a.Senders()) != 1 || a.Senders()[0].Address != "me@example.org" || !a.Senders()[0].Main || !a.Senders()[0].Default || !a.Senders()[0].NeedsName {
		t.Fatalf("a new account has %+v", a.Senders())
	}
	main := a.Senders()[0].ID
	must := func(out Sender, err error) Sender {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	ptr := func(s string) *string { return &s }
	yes := true

	if got := must(s.ChangeSender(ctx, 1, a.ID, main, SenderChange{Name: ptr(" ")})); got.NeedsName || got.Name != "" {
		t.Errorf("without a name: %+v", got)
	}
	shop := must(s.AddSender(ctx, 1, a.ID, NewSender{Address: " Shop@example.org ", Name: "Shop, \"Ü\"", Signature: "-- \r\nZoë\r\nShop  \r\n\r\n"}))
	if shop.Address != "Shop@example.org" || shop.Signature != "Zoë\nShop" || shop.Default || shop.Main {
		t.Errorf("added %+v", shop)
	}
	if got := must(s.ChangeSender(ctx, 1, a.ID, shop.ID, SenderChange{Default: &yes})); !got.Default || got.Signature != "Zoë\nShop" {
		t.Errorf("default %+v", got)
	}
	if got, err := s.Get(ctx, 1, a.ID); err != nil || got.DefaultSender().ID != shop.ID || !got.Senders()[0].Main || got.Senders()[0].Default {
		t.Errorf("%+v %v", got.Senders(), err)
	}

	var wrong *invalid.Error
	for _, in := range []NewSender{{Address: ""}, {Address: "x"}, {Address: "ü@x.test"}, {Address: "a@x.test, b@x.test"}, {Address: "SHOP@example.org"},
		{Address: "ME@example.org"}, {Address: "a@x.test\r\nBcc: b@x.test"},
		{Address: "a@x.test", Name: "a\r\nBcc: b@x.test"}, {Address: "a@x.test", Name: strings.Repeat("ü", 101)},
		{Address: "a@x.test", Signature: strings.Repeat("ü", 5001)}} {
		if out, err := s.AddSender(ctx, 1, a.ID, in); !errors.As(err, &wrong) {
			t.Errorf("%.80q: %+v %v", in, out, err)
		}
	}
	if err := s.RemoveSender(ctx, 1, a.ID, main); !errors.As(err, &wrong) {
		t.Errorf("removed the main address: %v", err)
	}

	// The main one follows the account, unless that address is taken.
	email := func(to string) error {
		_, err := s.Update(ctx, 1, a.ID, func(in *Settings) error { in.Mail.Email = to; return nil }, Passwords{})
		return err
	}
	if err := email("shop@example.org"); !errors.As(err, &wrong) {
		t.Errorf("two entries for one address: %v", err)
	}
	if err := email("new@example.org"); err != nil {
		t.Error(err)
	}
	if got, _ := s.Get(ctx, 1, a.ID); got.Senders()[0].Address != "new@example.org" || got.Senders()[0].ID != main {
		t.Errorf("after a change of the account: %+v", got.Senders())
	}

	// Bob has no access, not even through an account of his own.
	other, err := s.Create(ctx, 2, a.Settings(), MailPassword("password"))
	if err != nil {
		t.Fatal(err)
	}
	for account, want := range map[int64]error{a.ID: ErrNotFound, other.ID: ErrNoSender} {
		if _, err := s.ChangeSender(ctx, 2, account, shop.ID, SenderChange{Name: ptr("x")}); !errors.Is(err, want) {
			t.Errorf("bob changes: %v, want %v", err, want)
		}
		if err := s.RemoveSender(ctx, 2, account, shop.ID); !errors.Is(err, want) {
			t.Errorf("bob removes: %v, want %v", err, want)
		}
	}
	if _, err := s.AddSender(ctx, 2, a.ID, NewSender{Address: "bob@x.test"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob adds: %v", err)
	}
	if list, err := s.List(ctx, 2); err != nil || len(list) != 1 || len(list[0].Senders()) != 1 {
		t.Errorf("bob sees %+v %v", list, err)
	}

	if err := s.RemoveSender(ctx, 1, a.ID, shop.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, 1, a.ID); len(got.Senders()) != 1 || !got.Senders()[0].Default {
		t.Errorf("the default is gone: %+v", got.Senders())
	}
}

func TestSenderFor(t *testing.T) {
	a := Account{Mail: &Mail{Senders: []Sender{{ID: 1, Address: "me@x.test", Main: true}, {ID: 2, Address: "Shop@x.test"}, {ID: 3, Address: "work@x.test", Default: true}}}}
	list := func(addrs ...string) (out []mime.Address) {
		for _, x := range addrs {
			out = append(out, mime.Address{Addr: x})
		}
		return out
	}
	bob := list("bob@x.test")
	for _, c := range []struct {
		name string
		m    mime.Message
		want int64
	}{
		{"To", mime.Message{From: bob, To: list("carol@x.test", "me@x.test")}, 1},
		{"Cc", mime.Message{From: bob, To: list("carol@x.test"), Cc: list("me@x.test")}, 1},
		{"To before Cc", mime.Message{From: bob, To: list("shop@x.test"), Cc: list("me@x.test")}, 2},
		{"upper case", mime.Message{From: bob, To: list("SHOP@X.TEST")}, 2},
		{"plus", mime.Message{From: bob, To: list("me+a+b@x.test")}, 1},
		{"exact before plus", mime.Message{From: bob, To: list("me+a@x.test"), Cc: list("shop@x.test")}, 2},
		{"mailing list", mime.Message{From: bob, To: list("list@x.test"), DeliveredTo: []string{"other@x.test", "shop@x.test"}}, 2},
		{"To before Delivered-To", mime.Message{From: bob, To: list("shop@x.test"), DeliveredTo: []string{"me@x.test"}}, 2},
		{"none", mime.Message{From: bob, To: list("list@x.test")}, 3},
		{"no recipients", mime.Message{}, 3},
		{"my own", mime.Message{From: list("shop@x.test"), To: list("me@x.test")}, 2},
		{"similar", mime.Message{From: bob, To: list("+me@x.test", "me@x.test.evil", "notme@x.test")}, 3},
	} {
		if got := a.SenderFor(&c.m); got.ID != c.want {
			t.Errorf("%s: %s, want %d", c.name, got.Address, c.want)
		}
	}
}
