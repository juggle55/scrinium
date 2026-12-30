package calendar

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// NewTask is a task to create.
type NewTask struct {
	ListID int64 `json:"listId"`
	ics.TaskChange
	// ParentID is a task in the same list that it belongs to, or 0.
	ParentID int64 `json:"parentId,omitempty"`
}

// TaskChange is what the user changed.
type TaskChange struct {
	// ETag is the one of the task when the user saw it.
	ETag string `json:"etag"`
	// ListID moves the task to another list, with those that belong to it. 0 leaves it.
	ListID int64 `json:"listId,omitempty"`
	ics.TaskChange
	// ParentID is a task in the same list that it belongs to, or 0 for none. Nil leaves it.
	ParentID *int64 `json:"parentId"`
}

// SavedTask is a task after a change.
type SavedTask struct {
	Task TaskDetails `json:"task"`
	// Undo brings back what was there before, for a short time. It is empty if that is not
	// possible.
	Undo string `json:"undo"`
	// Warning is missing if everything worked. The server may not store all of a task.
	Warning phrase.Text `json:"warning,omitempty"`
}

// TaskConflict means that the task is no longer as the user saw it.
type TaskConflict struct {
	// Current is what it looks like now, or nil if it was deleted.
	Current *TaskDetails
}

func (*TaskConflict) Error() string { return "the task was changed elsewhere" }

// TaskEditor changes tasks and their lists.
type TaskEditor struct {
	store *Store
	dav   *davstore.Editor
}

// NewTaskEditor returns a TaskEditor. It starts a sync after each change.
func NewTaskEditor(store *Store, sync *davstore.Syncer) *TaskEditor {
	return &TaskEditor{store, davstore.NewEditor(store.dav, sync, TaskKind)}
}

// By returns a TaskEditor for someone who changes what others share with them, see davstore.
func (d *TaskEditor) By(userID int64) *TaskEditor { return &TaskEditor{d.store, d.dav.By(userID)} }

// Deleted is that of davstore.
func (d *TaskEditor) Deleted(userID int64, undo string) (owner, collectionID int64, ok bool) {
	return d.dav.Deleted(userID, undo)
}

// Forget drops what is kept for Undo of a user who was deleted.
func (d *TaskEditor) Forget(userID int64) { d.dav.Forget(userID) }

// CreateList adds a list where the user has their calendars.
func (d *TaskEditor) CreateList(ctx context.Context, c NewCalendar) (id int64, err error) {
	if err := CheckLook(&c.Name, &c.Color); err != nil {
		return 0, err
	}
	return d.dav.CreateCollection(ctx, c.AccountID, func(ctx context.Context, client *dav.Client, path string) error {
		return client.MakeCalendar(ctx, path, c.Name, c.Color, "VTODO")
	})
}

// Create stores a new task.
func (d *TaskEditor) Create(ctx context.Context, userID int64, n NewTask, loc *time.Location) (SavedTask, error) {
	to, err := d.dav.Target(ctx, userID, n.ListID)
	if err != nil {
		return SavedTask{}, err
	}
	if n.ParentID != 0 {
		if n.Parent, err = d.parent(ctx, userID, 0, to.ID, n.ParentID); err != nil {
			return SavedTask{}, err
		}
	}
	text, err := ics.CreateTask(davstore.NewUID(), n.TaskChange, time.Now())
	if err != nil {
		return SavedTask{}, err
	}
	s, err := d.dav.Session(ctx, to.AccountID)
	if err != nil {
		return SavedTask{}, err
	}
	id, err := s.Create(to, text)
	if err != nil {
		return SavedTask{}, d.refused(s.Ctx, err, to.ID, text)
	}
	out, _, err := d.saved(s.Ctx, userID, id, text, loc)
	return out, err
}

// parent returns the UID of a task that another one can belong to. id is that one, or 0.
func (d *TaskEditor) parent(ctx context.Context, userID, id, listID, parentID int64) (*string, error) {
	wrong := invalid.New(phrase.TaskParent.Say())
	o, err := d.store.dav.Object(ctx, userID, TaskKind, parentID)
	if err != nil {
		return nil, err
	}
	task, err := ics.ParseTask(o.Data)
	if err != nil || task == nil || task.UID == "" || o.CollectionID != listID || parentID == id {
		return nil, wrong
	}
	below, err := d.below(ctx, userID, id, listID)
	for _, x := range below {
		if x == parentID {
			return nil, wrong
		}
	}
	return &task.UID, err
}

// below returns the tasks that belong to one, and those that belong to them, the nearest first.
func (d *TaskEditor) below(ctx context.Context, userID, id, listID int64) (ids []int64, err error) {
	if id == 0 {
		return nil, nil
	}
	o, err := d.store.dav.Object(ctx, userID, TaskKind, id)
	if err != nil {
		return nil, err
	}
	task, err := ics.ParseTask(o.Data)
	if err != nil || task == nil || task.UID == "" {
		return nil, nil
	}
	family, err := d.store.q.TaskFamily(ctx, listID)
	children := map[string][]queries.TaskFamilyRow{}
	for _, x := range family {
		children[x.Parent] = append(children[x.Parent], x)
	}
	seen := map[int64]bool{id: true} // others may have written a circle
	for next := []string{task.UID}; len(next) > 0; next = next[1:] {
		for _, x := range children[next[0]] {
			if !seen[x.ID] {
				seen[x.ID] = true
				ids, next = append(ids, x.ID), append(next, x.UID)
			}
		}
	}
	return ids, err
}

// Below returns the tasks that belong to one, and those that belong to them.
func (d *TaskEditor) Below(ctx context.Context, userID, id int64) ([]int64, error) {
	o, err := d.store.dav.Object(ctx, userID, TaskKind, id)
	if err != nil {
		return nil, err
	}
	return d.below(ctx, userID, id, o.CollectionID)
}

// Change changes a task, or moves it to another list.
func (d *TaskEditor) Change(ctx context.Context, userID, id int64, c TaskChange, loc *time.Location) (SavedTask, error) {
	s, o, err := d.dav.Open(ctx, userID, id, c.ETag)
	if err != nil {
		return SavedTask{}, d.explain(ctx, err, userID, id, loc)
	}
	moves := c.ListID != 0 && c.ListID != o.CollectionID
	switch {
	case moves:
		c.Parent = new(string) // it stays behind
	case c.ParentID != nil && *c.ParentID == 0:
		c.Parent = new(string)
	case c.ParentID != nil:
		if c.Parent, err = d.parent(ctx, userID, id, o.CollectionID, *c.ParentID); err != nil {
			return SavedTask{}, err
		}
	}
	text, err := ics.EditTask(o.Data, c.TaskChange, time.Now(), loc)
	if err != nil {
		return SavedTask{}, err
	}
	if moves {
		return d.move(s, userID, o, c.ListID, text, loc)
	}
	if err := s.Replace(o, text); err != nil {
		return SavedTask{}, d.explain(s.Ctx, d.refused(s.Ctx, err, o.CollectionID, text), userID, id, loc)
	}
	out, now, err := d.saved(s.Ctx, userID, id, text, loc)
	if err == nil && now.ETag != "" {
		out.Undo = d.dav.Keep(userID, o, now.ETag)
	}
	return out, err
}

// move takes a task to another list, together with those that belong to it.
func (d *TaskEditor) move(s *davstore.Session, userID int64, o davstore.Object, listID int64, text string, loc *time.Location) (SavedTask, error) {
	to, err := d.dav.Target(s.Ctx, userID, listID)
	if err != nil {
		return SavedTask{}, err
	}
	below, err := d.below(s.Ctx, userID, o.ID, o.CollectionID)
	if err != nil {
		return SavedTask{}, err
	}
	id, twice, err := s.Move(o, to, text)
	if err != nil {
		return SavedTask{}, d.explain(s.Ctx, d.refused(s.Ctx, err, to.ID, text), userID, o.ID, loc)
	}
	left := false
	for _, child := range below {
		x, err := d.store.dav.Object(s.Ctx, userID, TaskKind, child)
		if err == nil {
			var both bool
			_, both, err = s.Move(x, to, x.Data)
			twice = twice || both
		}
		left = left || err != nil
	}
	out, _, err := d.saved(s.Ctx, userID, id, text, loc)
	if left {
		out.Warning = phrase.Join(out.Warning, phrase.TaskPartsLeft.Say())
	}
	if twice {
		out.Warning = phrase.Join(out.Warning, phrase.TaskTwice.Say())
	}
	return out, err
}

// Delete removes a task. Those that belong to it stay. One that is gone already, on the server or by a sync that has
// noticed it, counts as deleted, but then there may be nothing to undo.
func (d *TaskEditor) Delete(ctx context.Context, userID, id int64, etag string, loc *time.Location) (undo string, err error) {
	s, o, err := d.dav.Open(ctx, userID, id, etag)
	if err == nil {
		ctx, err = s.Ctx, s.Remove(o)
	}
	if err != nil {
		var conflict *TaskConflict
		if err = d.explain(ctx, err, userID, id, loc); errors.As(err, &conflict) && conflict.Current == nil {
			return "", nil
		}
		return "", err
	}
	return d.dav.Keep(userID, o, ""), nil
}

// Undo stores what was there before again.
func (d *TaskEditor) Undo(ctx context.Context, userID int64, undo string, loc *time.Location) (SavedTask, error) {
	id, err := d.dav.Undo(ctx, userID, undo)
	if err != nil {
		return SavedTask{}, err
	}
	task, err := d.store.Task(context.WithoutCancel(ctx), userID, id, loc)
	return SavedTask{Task: task}, err
}

// saved returns a task after a change, and says what the server has left out of it.
func (d *TaskEditor) saved(ctx context.Context, userID, id int64, sent string, loc *time.Location) (out SavedTask, o davstore.Object, err error) {
	if o, err = d.store.dav.Object(ctx, userID, TaskKind, id); err != nil {
		return out, o, err
	}
	if out.Task, err = d.store.details(ctx, o, loc); err != nil {
		return out, o, err
	}
	repeats, reminders, parent := ics.Kept(sent, o.Data)
	if !repeats {
		out.Warning = phrase.Join(out.Warning, phrase.TaskRepeatLost.Say())
	}
	if !reminders {
		out.Warning = phrase.Join(out.Warning, phrase.TaskReminderLost.Say())
	}
	if !parent {
		out.Warning = phrase.Join(out.Warning, phrase.TaskParentLost.Say())
	}
	if ics.Repeats(sent) {
		err = d.store.q.SetRepeatsLost(ctx, queries.SetRepeatsLostParams{RepeatsLost: !repeats, ID: o.CollectionID})
	}
	return out, o, err
}

// refused explains why a server does not accept a task. Some have no repetition, and say no more
// than that the request is wrong.
func (d *TaskEditor) refused(ctx context.Context, err error, listID int64, text string) error {
	if !ics.Repeats(text) || !dav.HasStatus(err, http.StatusBadRequest) && !dav.HasStatus(err, http.StatusForbidden) && !dav.HasStatus(err, http.StatusUnprocessableEntity) {
		return err
	}
	return errors.Join(invalid.New(phrase.TaskNoRepeats.Say()), d.store.q.SetRepeatsLost(ctx, queries.SetRepeatsLostParams{RepeatsLost: true, ID: listID}))
}

// explain turns ErrStale into a conflict with the version that the server has now.
func (d *TaskEditor) explain(ctx context.Context, err error, userID, id int64, loc *time.Location) error {
	if !errors.Is(err, davstore.ErrStale) {
		return err
	}
	current, err := d.store.Task(ctx, userID, id, loc)
	if errors.Is(err, davstore.ErrNotFound) {
		return &TaskConflict{}
	}
	if err != nil {
		return err
	}
	return &TaskConflict{&current}
}
