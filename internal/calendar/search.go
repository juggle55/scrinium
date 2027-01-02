package calendar

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/search"
)

// match is an event that a search has found, before its text is read.
type match struct {
	id, calendarID int64
	// keys are the occurrences whose own text has the words. An empty one
	// stands for the event or the series.
	keys        map[string]bool
	repeats     bool
	shared      bool      // by someone else
	first, last time.Time // last is zero without an end
}

// Search finds events with all words of the query: first what takes place from
// today on, the nearest first, and then what is over, the latest first. A
// series is there once, with its next or last date. Hidden calendars are left
// out, and private events of others are not found. more means that there are others.
func (s *Store) Search(ctx context.Context, userID int64, q search.Query, now time.Time, loc *time.Location, limit int) (found []Occurrence, more bool, err error) {
	if q = q.Words(true); q == nil {
		return []Occurrence{}, false, nil
	}
	y, m, d := now.In(loc).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, loc)
	from, to := period(q)
	matches, err := s.matches(ctx, userID, q, from, to)
	if err != nil {
		return nil, false, err
	}

	// Reading an event takes much longer than finding it. The time is known
	// well enough to read only those that may get into the result.
	r := reader{s, from, to, today, loc, ics.NewBudget()}
	upcoming, past := nearest{limit: limit + 1}, nearest{limit: limit + 1, latest: true}
	var maybe []match
	for _, m := range matches {
		if m.last.IsZero() || !m.last.Before(today) {
			maybe = append(maybe, m)
		}
	}
	begin := func(m match) time.Time {
		if m.repeats && m.first.Before(today) {
			return today
		}
		return m.first
	}
	slices.SortFunc(maybe, func(a, b match) int { return begin(a).Compare(begin(b)) })
	read := map[int64]bool{}
	for _, m := range maybe {
		if upcoming.full(begin(m)) {
			break
		}
		read[m.id] = true
		o, ok, err := r.read(ctx, m)
		if err != nil {
			return nil, false, err
		}
		if ok && (!o.start.Before(today) || o.end.After(today)) {
			upcoming.add(o)
		} else if ok {
			past.add(o)
		}
	}
	past.limit -= len(upcoming.list)
	if past.limit > 0 {
		slices.SortFunc(matches, func(a, b match) int { return b.last.Compare(a.last) })
		for _, m := range matches {
			if read[m.id] {
				continue
			}
			if past.full(m.last) {
				break
			}
			o, ok, err := r.read(ctx, m)
			if err != nil {
				return nil, false, err
			}
			if ok {
				past.add(o)
			}
		}
	}
	found = append(append([]Occurrence{}, upcoming.list...), past.list[:max(0, min(past.limit, len(past.list)))]...)
	if len(found) > limit {
		return found[:limit], true, nil
	}
	return found, false, nil
}

// period returns the time that before: and after: allow.
func period(q search.Query) (from, to time.Time) {
	for _, c := range q {
		switch {
		case c.Kind != search.Before && c.Kind != search.After:
		case (c.Kind == search.After) != c.Not:
			if c.Time.After(from) {
				from = c.Time
			}
		case to.IsZero() || c.Time.Before(to):
			to = c.Time
		}
	}
	return from, to
}

func (s *Store) matches(ctx context.Context, userID int64, q search.Query, from, to time.Time) ([]match, error) {
	where, args := []string{davstore.Searchable, "c.kind = 'calendar'"}, []any{userID, userID, userID}
	for _, c := range q {
		if c.Kind != search.Any {
			continue
		}
		sql, values := search.Find("event_search", "t.id", c.Text, "text")
		if c.Not {
			sql = "NOT " + sql
		}
		where, args = append(where, sql), append(args, values...)
	}
	if !from.IsZero() {
		where, args = append(where, "(e.last_at IS NULL OR e.last_at >= ?)"), append(args, db.At(from))
	}
	if !to.IsZero() {
		where, args = append(where, "e.first_at < ?"), append(args, db.At(to))
	}
	// Not in a .sql file, because the conditions depend on the query.
	rows, err := s.db.QueryContext(ctx, `SELECT t.object_id, e.collection_id, t.key, t.repeats, e.first_at, e.last_at, c.user_id <> ? FROM event_texts AS t
		JOIN events AS e ON e.object_id = t.object_id JOIN dav_collections AS c ON c.id = e.collection_id
		WHERE `+strings.Join(where, " AND ")+` ORDER BY t.object_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []match
	for rows.Next() {
		var m match
		var key string
		var first db.Time
		var last db.MaybeTime
		if err := rows.Scan(&m.id, &m.calendarID, &key, &m.repeats, &first, &last, &m.shared); err != nil {
			return nil, err
		}
		if n := len(out); n > 0 && out[n-1].id == m.id {
			out[n-1].keys[key] = true
			out[n-1].repeats = true
			continue
		}
		m.keys, m.first = map[string]bool{key: true}, first.Time()
		m.last = last.Get()
		out = append(out, m)
	}
	return out, rows.Err()
}

// reader finds out when events take place.
type reader struct {
	store           *Store
	from, to, today time.Time
	loc             *time.Location
	budget          *ics.Budget
}

func (r reader) read(ctx context.Context, m match) (Occurrence, bool, error) {
	data, err := r.store.q.EventData(ctx, m.id)
	if errors.Is(err, sql.ErrNoRows) { // deleted meanwhile
		return Occurrence{}, false, nil
	}
	if err != nil {
		return Occurrence{}, false, err
	}
	if m.shared {
		if open, _ := ics.ForOthers(data); !open {
			return Occurrence{}, false, nil // not even that there is one
		}
	}
	obj, err := ics.Parse(data)
	if err != nil {
		return Occurrence{}, false, nil // cannot happen, it was readable before
	}
	o, ok := obj.Near(r.from, r.to, r.today, r.loc, m.keys, r.budget)
	if !ok {
		return Occurrence{}, false, nil
	}
	return toOccurrence(m.id, m.calendarID, o, r.loc), true, nil
}

// nearest keeps the first occurrences, or with latest the last ones.
type nearest struct {
	list   []Occurrence
	limit  int
	latest bool
}

func (n *nearest) compare(a, b Occurrence) int {
	c := a.start.Compare(b.start)
	if n.latest {
		c = -c
	}
	return cmp.Or(c, strings.Compare(a.Title, b.Title), cmp.Compare(a.EventID, b.EventID))
}

func (n *nearest) add(o Occurrence) {
	at, _ := slices.BinarySearchFunc(n.list, o, n.compare)
	n.list = slices.Insert(n.list, at, o)
}

// full reports whether nothing that begins at this time or behind it can get
// into the list any more.
func (n *nearest) full(at time.Time) bool {
	if len(n.list) < n.limit {
		return false
	}
	edge := n.list[n.limit-1].start
	if n.latest {
		return at.Before(edge)
	}
	return at.After(edge)
}
