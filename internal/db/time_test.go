package db

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestTimes(t *testing.T) {
	t.Parallel()
	database, err := Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(`CREATE TABLE x (a INTEGER, b INTEGER)`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at            time.Time
		text, seconds string
	}{
		{time.Date(2026, 1, 2, 4, 4, 5, 70_999_999, time.FixedZone("", 3600)), "2026-01-02T03:04:05.070Z", "2026-01-02T03:04:05Z"},
		{time.Date(1969, 12, 31, 23, 59, 59, 999e6, time.UTC), "1969-12-31T23:59:59.999Z", "1969-12-31T23:59:59Z"},
		{time.Unix(0, 0), "1970-01-01T00:00:00.000Z", "1970-01-01T00:00:00Z"},
		{time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC), "2024-02-29T00:00:00.000Z", "2024-02-29T00:00:00Z"},
		{time.Time{}, "0001-01-01T00:00:00.000Z", "0001-01-01T00:00:00Z"},
	} {
		if _, err := database.Exec(`DELETE FROM x`); err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(`INSERT INTO x VALUES (?, ?)`, At(c.at), Maybe(c.at)); err != nil {
			t.Fatal(err)
		}
		var a Time
		var b MaybeTime
		if err := database.QueryRow(`SELECT a, b FROM x WHERE typeof(a) = 'integer'`).Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		if a.String() != c.text || a.Seconds() != c.seconds || !a.Time().Equal(c.at.Truncate(time.Millisecond)) {
			t.Errorf("%s: %s, %s", c.at, a, a.Seconds())
		}
		if c.at.IsZero() {
			if b.Valid || b.String()+b.Seconds() != "" || !b.Get().IsZero() {
				t.Errorf("none: %v", b)
			}
		} else if b != a.Some() || b.String() != c.text || b.Seconds() != c.seconds || !b.Get().Equal(a.Time()) {
			t.Errorf("%s: maybe %s", c.at, b)
		}
	}
	if OrNone(0).Valid || !OrNone(5).Valid {
		t.Error("0 is none")
	}
	// A text in such a column is an error, and not the year 1970.
	if err := database.QueryRow(`SELECT '2026-01-02T03:04:05Z'`).Scan(new(Time)); err == nil {
		t.Error("a text was read")
	}
	if err := database.QueryRow(`SELECT '2026-01-02T03:04:05Z'`).Scan(new(MaybeTime)); err == nil {
		t.Error("a text was read")
	}
	var none sql.NullString
	if err := database.QueryRow(`SELECT ?`, MaybeTime{}).Scan(&none); err != nil || none.Valid {
		t.Errorf("none is stored as %v, %v", none, err)
	}
}
