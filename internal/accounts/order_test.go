package accounts

import (
	"errors"
	"slices"
	"testing"
)

func TestSort(t *testing.T) {
	t.Parallel()
	s, database := newStore(t)
	add := func(userID int64, name string) int64 {
		t.Helper()
		a, err := s.Create(t.Context(), userID, Settings{Name: name, Enabled: true, Mail: mailSettings()}, MailPassword("x"))
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	check := func(what string, userID int64, want ...int64) {
		t.Helper()
		list, err := s.List(t.Context(), userID)
		var got []int64
		for _, a := range list {
			got = append(got, a.ID)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v, %v", what, got, want, err)
		}
	}
	a, b, c, other := add(1, "A"), add(1, "B"), add(1, "C"), add(2, "D")
	check("new ones are the last", 1, a, b, c)
	// As after the migration, when nobody has sorted anything.
	if _, err := database.Exec(`UPDATE accounts SET position = 0`); err != nil {
		t.Fatal(err)
	}
	check("without an order", 1, a, b, c)
	d := add(1, "E")
	check("a new one after that", 1, a, b, c, d)

	for _, step := range []struct {
		what        string
		order, want []int64
	}{
		{"all of them", []int64{c, a, d, b}, []int64{c, a, d, b}},
		{"what is missing comes after it", []int64{b}, []int64{b, c, a, d}},
		{"twice counts once", []int64{d, d, b}, []int64{d, b, c, a}},
		{"nothing", nil, []int64{d, b, c, a}},
	} {
		if err := s.Sort(t.Context(), 1, step.order); err != nil {
			t.Fatal(step.what, err)
		}
		check(step.what, 1, step.want...)
	}
	for _, bad := range [][]int64{{a, other}, {a, 99}, {0}} {
		if err := s.Sort(t.Context(), 1, bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	check("after what was refused", 1, d, b, c, a)
	check("someone else", 2, other)
}
