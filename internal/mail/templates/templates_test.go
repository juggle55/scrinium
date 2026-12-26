package templates

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/rich"
)

func TestTemplates(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x'), (2, 'bob', 'x')`); err != nil {
		t.Fatal(err)
	}
	s := NewStore(database)
	names := func(user int64) string {
		t.Helper()
		list, err := s.List(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range list {
			out = append(out, x.Name+":"+x.Text)
		}
		return strings.Join(out, " ")
	}
	b, err := s.Add(ctx, 1, Content{Name: " Thanks\n a lot ", Subject: "Thanks", Text: "Thank you"})
	if err != nil || b.Name != "Thanks a lot" {
		t.Fatalf("%+v %v", b, err)
	}
	doc := &rich.Doc{{Kind: rich.Paragraph, Spans: []rich.Span{{Text: "Hi", Bold: true}}}, {Kind: rich.Picture, Image: &rich.Image{Upload: 1}}}
	if a, err := s.Add(ctx, 1, Content{Name: "absent", Text: "something else", Rich: doc}); err != nil || a.Text != "*Hi*" || len(a.Rich.Images()) != 0 {
		t.Fatalf("%+v %v", a, err)
	}
	if got := names(1); got != "absent:*Hi* Thanks a lot:Thank you" || names(2) != "" {
		t.Errorf("alice has %q, bob %q", got, names(2))
	}
	list, _ := s.List(ctx, 1)
	if list[0].Rich == nil || list[1].Rich != nil {
		t.Errorf("%+v", list)
	}

	if err := s.Change(ctx, 2, b.ID, Content{Name: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob changes it: %v", err)
	}
	if err := s.Delete(ctx, 2, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob deletes it: %v", err)
	}
	if err := s.Change(ctx, 1, b.ID, Content{Name: "Bye", Text: "Bye"}); err != nil || names(1) != "absent:*Hi* Bye:Bye" {
		t.Errorf("changed: %v, %q", err, names(1))
	}
	if err := s.Delete(ctx, 1, b.ID); err != nil || names(1) != "absent:*Hi*" {
		t.Errorf("deleted: %v, %q", err, names(1))
	}

	var wrong *invalid.Error
	for what, c := range map[string]Content{
		"no name": {Name: " \n"}, "a long name": {Name: strings.Repeat("ä", 101)}, "a long subject": {Name: "x", Subject: strings.Repeat("x", 1001)}, "a long text": {Name: "x", Text: strings.Repeat("x", maxText+1)},
	} {
		if _, err := s.Add(ctx, 1, c); !errors.As(err, &wrong) {
			t.Errorf("%s: %v", what, err)
		}
	}
	for i := range Max - 1 {
		if _, err := s.Add(ctx, 1, Content{Name: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Add(ctx, 1, Content{Name: "one more"}); !errors.As(err, &wrong) {
		t.Errorf("more than %d: %v", Max, err)
	}
	if _, err := s.Add(ctx, 2, Content{Name: "of bob"}); err != nil {
		t.Errorf("bob: %v", err)
	}
}

func TestFromMessage(t *testing.T) {
	for text, want := range map[string]string{
		"Hello\n\nThanks\n\n-- \nAda\n":                                  "Hello\n\nThanks",
		"Thanks\n\n-- \nAda\n\nOn Monday, Bob wrote:\n> Hi\n> -- \n> B":  "Thanks",
		"Thanks\n\nOn Monday, Bob wrote:\n> Hi":                          "Thanks",
		"Look\n\n---------- Forwarded message ----------\nFrom: x\n\nHi": "Look",
		"\n\n": "",
	} {
		if got := FromMessage(Content{Text: text}).Text; got != want {
			t.Errorf("%q becomes %q", text, got)
		}
		d := rich.FromText(text)
		if got := FromMessage(Content{Rich: &d}).Rich.Text(); got != want {
			t.Errorf("formatted, %q becomes %q", text, got)
		}
	}
}
