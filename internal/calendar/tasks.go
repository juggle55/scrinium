package calendar

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/search"
)

// readTask reads an object without events.
func readTask(data, uid string) (string, davstore.Index, error) {
	task, err := ics.ParseTask(data)
	if err != nil {
		return "", nil, err
	}
	if task == nil {
		return uid, nil, nil
	}
	now := task.Now(time.UTC)
	var doneAt db.MaybeTime
	if now.Done {
		doneAt = db.Maybe(now.DoneAt)
	}
	return task.UID, func(ctx context.Context, tx *sql.Tx, collectionID, objectID int64) error {
		q := queries.New(tx)
		return errors.Join(
			q.AddTask(ctx, queries.AddTaskParams{ObjectID: objectID, CollectionID: collectionID, Done: now.Done, DoneAt: doneAt, Parent: now.Parent}),
			q.IndexTask(ctx, queries.IndexTaskParams{ID: objectID, Text: task.Text()}),
			q.TaskWasRead(ctx, objectID),
		)
	}, nil
}

// TaskList is a calendar that can hold tasks. Most hold nothing else.
type TaskList struct {
	ID        int64  `json:"id"`
	AccountID *int64 `json:"accountId"` // null for what others share
	Name      string `json:"name"`
	Color     string `json:"color"` // like that of a calendar
	// Open is how many tasks there are to do.
	Open           int  `json:"open"`
	ReadOnly       bool `json:"readOnly"`
	ServerReadOnly bool `json:"serverReadOnly"`
	Hidden         bool `json:"hidden"`
	Unreadable     int  `json:"unreadable"`
	// NoRepeats means that the server does not store repeating tasks: it has refused one, or left
	// out the repetition.
	NoRepeats bool `json:"noRepeats"`
	// Owner is only set for a list that someone else shares, see Calendar.
	Owner *davstore.Owner `json:"owner,omitempty"`
}

// TaskLists returns the lists as they were loaded last, and then those that others share.
func (s *Store) TaskLists(ctx context.Context, userID int64) ([]TaskList, error) {
	rows, err := s.q.TaskLists(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []TaskList{}
	for _, c := range rows {
		out = append(out, TaskList{ID: c.ID, AccountID: davstore.Of(c.AccountID), Name: c.Name, Color: c.Color, Open: int(c.Open), ReadOnly: !c.Writable, ServerReadOnly: c.ReadOnly, Hidden: c.Hidden,
			Unreadable: int(c.Unreadable), NoRepeats: c.RepeatsLost})
	}
	shared, err := s.q.SharedTaskLists(ctx, userID)
	for _, c := range shared {
		out = append(out, TaskList{ID: c.ID, Name: c.Name, Color: c.Color, Open: int(c.Open), ReadOnly: !c.Writable, ServerReadOnly: !c.Writable, Hidden: c.Hidden,
			NoRepeats: c.RepeatsLost, Owner: &davstore.Owner{Name: c.Owner, ShareID: c.ShareID, UserID: c.OwnerID, AccountID: c.AccountID}})
	}
	return out, err
}

// Task is a task as lists show it.
type Task struct {
	ID     int64 `json:"id"`
	ListID int64 `json:"listId"`
	// ParentID is the task in the same list that it belongs to, or 0.
	ParentID int64 `json:"parentId"`
	// ETag names the version, see TaskChange.
	ETag  string `json:"etag"`
	Title string `json:"title"`
	// Due is an RFC 3339 time in UTC, or a day like 2026-01-31 if AllDay is set. It is empty
	// without a due date.
	Due      string       `json:"due"`
	AllDay   bool         `json:"allDay"`
	Priority ics.Priority `json:"priority"`
	// Repeats means that it moves to its next date when it is done.
	Repeats bool `json:"repeats"`
	Done    bool `json:"done"`
	// DoneAt is an RFC 3339 time, or empty if nobody knows.
	DoneAt string `json:"doneAt,omitempty"`
	// HasNotes is whether there is more to read.
	HasNotes bool `json:"hasNotes"`
	// Busy is a private task of someone else. Nothing else is there, and it cannot be opened.
	Busy bool `json:"busy,omitempty"`

	due time.Time
}

func toTask(id, listID, parentID int64, etag string, t ics.Task) Task {
	out := Task{ID: id, ListID: listID, ParentID: parentID, ETag: etag, Title: t.Title, AllDay: t.AllDay, Priority: t.Priority, Repeats: t.Repeats, Done: t.Done, HasNotes: t.Notes != "", due: t.Due}
	switch {
	case t.Due.IsZero():
	case t.AllDay:
		out.Due = t.Day
	default:
		out.Due = t.Due.UTC().Format(time.RFC3339)
	}
	if t.Done && !t.DoneAt.IsZero() {
		out.DoneAt = t.DoneAt.UTC().Format(time.RFC3339)
	}
	return out
}

const maxDone = 200

// Tasks returns what there is to do, for someone in loc, the most urgent first, also in the lists
// that others share. With done, it returns the last ones that are done instead.
func (s *Store) Tasks(ctx context.Context, userID int64, done bool, loc *time.Location) ([]Task, error) {
	var rows []queries.OpenTasksRow
	var err error
	if done {
		var list []queries.DoneTasksRow
		list, err = s.q.DoneTasks(ctx, queries.DoneTasksParams{UserID: userID, MaxTasks: maxDone})
		for _, r := range list {
			rows = append(rows, queries.OpenTasksRow(r))
		}
	} else {
		rows, err = s.q.OpenTasks(ctx, userID)
	}
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for _, r := range rows {
		if r.Shared {
			if open, _ := ics.TaskForOthers(r.Data); !open {
				if !done {
					out = append(out, Task{ID: r.ID, ListID: r.CollectionID, Busy: true})
				}
				continue
			}
		}
		task, err := ics.ParseTask(r.Data)
		if err != nil || task == nil {
			continue // cannot happen, it was readable before
		}
		out = append(out, toTask(r.ID, r.CollectionID, r.ParentID, r.Etag, task.Now(loc)))
	}
	if !done {
		slices.SortStableFunc(out, urgent)
	}
	return out, nil
}

var priorities = map[ics.Priority]int{ics.High: 0, ics.Medium: 1, ics.NoPriority: 2, ics.Low: 3}

// urgent puts first what is due first. What has no date comes last.
func urgent(a, b Task) int {
	return cmp.Or(compare(a.Due == "", b.Due == ""), a.due.Compare(b.due), compare(!a.AllDay, !b.AllDay), cmp.Compare(priorities[a.Priority], priorities[b.Priority]), strings.Compare(a.Title, b.Title))
}

func compare(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// TaskDetails is everything about a task.
type TaskDetails struct {
	Task
	ics.TaskDetails
}

// Task returns one task.
func (s *Store) Task(ctx context.Context, userID, id int64, loc *time.Location) (TaskDetails, error) {
	o, err := s.dav.Object(ctx, userID, TaskKind, id)
	if err != nil {
		return TaskDetails{}, err
	}
	return s.details(ctx, o, loc)
}

func (s *Store) details(ctx context.Context, o davstore.Object, loc *time.Location) (out TaskDetails, err error) {
	task, err := ics.ParseTask(o.Data)
	if err != nil || task == nil {
		return out, davstore.ErrNotFound
	}
	now := task.Now(loc)
	parent := int64(0)
	if now.Parent != "" {
		parent, err = s.q.TaskParent(ctx, queries.TaskParentParams{CollectionID: o.CollectionID, UID: now.Parent, ID: o.ID})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
	}
	return TaskDetails{toTask(o.ID, o.CollectionID, parent, o.ETag, now), task.Details(now)}, nil
}

// taskReminders returns what is due after from and not after to.
func (s *Store) taskReminders(ctx context.Context, userID int64, from, to time.Time, loc *time.Location) (out []Reminder, err error) {
	rows, err := s.q.TasksWithAlarms(ctx, userID)
	for _, r := range rows {
		if r.Shared {
			if open, _ := ics.TaskForOthers(r.Data); !open {
				continue
			}
		}
		task, err := ics.ParseTask(r.Data)
		if err != nil || task == nil {
			continue
		}
		for _, due := range task.Reminders(from, to, loc) {
			now := task.Now(loc)
			at := now.Due
			if at.IsZero() {
				at = due.At
			}
			sum := sha256.Sum256([]byte(r.UID + "\x00" + due.Name))
			out = append(out, Reminder{TaskID: r.ID, NoDate: now.Due.IsZero(), Occurrence: Occurrence{Title: now.Title, AllDay: now.AllDay}, At: due.At, Start: at, End: at, Mark: sum[:]})
		}
	}
	return out, err
}

// SearchTasks finds tasks with all words of the query: first what there is to do, the most urgent
// first, and then what is done. It leaves out hidden lists and private tasks of others.
func (s *Store) SearchTasks(ctx context.Context, userID int64, q search.Query, loc *time.Location, limit int) (found []Task, more bool, err error) {
	if q = q.Words(false); q == nil {
		return []Task{}, false, nil
	}
	where, args := []string{davstore.Searchable}, []any{userID, userID, userID}
	for _, c := range q {
		condition, values := search.Find("task_search", "t.object_id", c.Text, "text")
		if c.Not {
			condition = "NOT " + condition
		}
		where, args = append(where, condition), append(args, values...)
	}
	// Not in a .sql file, because the conditions depend on the query.
	rows, err := s.db.QueryContext(ctx, `SELECT o.id, o.collection_id, o.etag, o.data, c.user_id <> ? FROM tasks AS t
		JOIN dav_objects AS o ON o.id = t.object_id JOIN dav_collections AS c ON c.id = t.collection_id
		WHERE `+strings.Join(where, " AND ")+` ORDER BY t.done, t.done_at DESC, o.id LIMIT ?`, append(args, maxSearched)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	found = []Task{}
	for rows.Next() {
		var id, list int64
		var etag, data string
		var shared bool
		if err := rows.Scan(&id, &list, &etag, &data, &shared); err != nil {
			return nil, false, err
		}
		if shared {
			if open, _ := ics.TaskForOthers(data); !open {
				continue // not even that there is one
			}
		}
		if task, err := ics.ParseTask(data); err == nil && task != nil {
			found = append(found, toTask(id, list, 0, etag, task.Now(loc)))
		}
	}
	slices.SortStableFunc(found, func(a, b Task) int {
		if a.Done || b.Done {
			return compare(a.Done, b.Done)
		}
		return urgent(a, b)
	})
	if len(found) > limit {
		return found[:limit], true, rows.Err()
	}
	return found, false, rows.Err()
}

// maxSearched is how many tasks a search reads. Whoever has more hits needs another word.
const maxSearched = 2000
