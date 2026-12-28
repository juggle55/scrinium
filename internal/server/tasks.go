package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/shares"
)

// Lists of tasks are calendars, too: changing how one looks, hiding, sharing, exporting and deleting
// it goes through the routes of calendars.

// taskRefusal is the answer with status 409 if a task is no longer as the user saw it.
type taskRefusal struct {
	Error  phrase.Text   `json:"error"`
	Reason refusalReason `json:"reason"`
	// Current is what the task looks like now, if it was changed.
	Current *calendar.TaskDetails `json:"current"`
}

// aboutTask says what is wrong in the words for tasks.
func aboutTask(err error) error {
	var conflict *calendar.TaskConflict
	switch {
	case errors.As(err, &conflict) && conflict.Current != nil:
		return &refusal{http.StatusConflict, taskRefusal{Error: phrase.TaskConflict.Say(), Reason: refusedChanged, Current: conflict.Current}}
	case errors.As(err, &conflict):
		return &refusal{http.StatusConflict, taskRefusal{Error: phrase.TaskGone.Say(), Reason: refusedDeleted}}
	case errors.Is(err, davstore.ErrNotFound):
		return refuse(http.StatusNotFound, phrase.NoTask.Say())
	case errors.Is(err, davstore.ErrNoVersions):
		return refuse(http.StatusConflict, phrase.TaskNoVersions.Say())
	case errors.Is(err, davstore.ErrUnclear):
		return refuse(http.StatusBadGateway, phrase.TaskUnclear.Say())
	case errors.Is(err, ics.ErrNotEditable):
		return refuse(http.StatusConflict, phrase.TaskNotEditable.Say())
	}
	return err
}

// taskLists has the lists as they were loaded last.
type taskLists struct {
	Lists []calendar.TaskList `json:"lists"`
	// Statuses are those of the accounts that have calendars, because the lists are among them.
	Statuses []davstore.AccountStatus `json:"statuses"`
}

func (s *server) listTaskLists(ctx context.Context, _ none) (taskLists, error) {
	list, err := s.opts.Calendar.TaskLists(ctx, userID(ctx))
	for _, c := range list {
		s.ownerState(c.Owner, calendar.Kind)
	}
	return taskLists{list, s.opts.DAVSync.Statuses(userID(ctx), calendar.Kind)}, err
}

func (s *server) createTaskList(ctx context.Context, in with[calendar.NewCalendar]) error {
	_, err := s.may(ctx, access.Write, access.CalendarServer, in.Body.AccountID)
	if err == nil {
		_, err = s.opts.TaskEditor.CreateList(ctx, in.Body)
	}
	return err
}

type whichTasks struct {
	// Done asks for the last ones that are done, instead of those that are not.
	Done bool `query:"done,omitempty"`
	zoned
}

type tasksResponse struct {
	Tasks []calendar.Task `json:"tasks"`
}

// listTasks returns all tasks that are not done, the most urgent first, or the last 200 that are.
func (s *server) listTasks(ctx context.Context, in whichTasks) (out tasksResponse, err error) {
	loc, err := timeZone(in.TimeZone)
	if err == nil {
		out.Tasks, err = s.opts.Calendar.Tasks(ctx, userID(ctx), in.Done, loc)
	}
	return out, err
}

type oneTask struct {
	byID
	zoned
}

func (s *server) getTask(ctx context.Context, in oneTask) (task calendar.TaskDetails, err error) {
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return task, err
	}
	g, err := s.mayShared(ctx, access.Read, access.Task, in.ID)
	if err == nil && g.Shared {
		_, _, err = s.sharedTask(ctx, g.Owner, in.ID)
	}
	if err == nil {
		task, err = s.opts.Calendar.Task(ctx, g.Owner, in.ID, loc)
	}
	return task, aboutTask(err)
}

// sharedTask is sharedEvent for a task.
func (s *server) sharedTask(ctx context.Context, owner, id int64) (o davstore.Object, alone bool, err error) {
	if o, err = s.opts.DAV.Object(ctx, owner, calendar.TaskKind, id); err != nil {
		return o, false, err
	}
	open, alone := ics.TaskForOthers(o.Data)
	if !open {
		return davstore.Object{}, false, davstore.ErrNotFound
	}
	return o, alone, nil
}

// taskToChange asks about a task, in the version that the user has seen, see eventToChange.
func (s *server) taskToChange(ctx context.Context, id int64, etag string, loc *time.Location) (e eventAccess, err error) {
	if e.Grant, err = s.mayShared(ctx, access.Write, access.Task, id); err == nil && e.Shared {
		var o davstore.Object
		var alone bool
		o, alone, err = s.sharedTask(ctx, e.Owner, id)
		e.collection = o.CollectionID
		switch {
		case err != nil:
		case !alone:
			err = errOthersTakePart
		case o.ETag != etag:
			// What was checked is not what would change.
			var now calendar.TaskDetails
			if now, err = s.opts.Calendar.Task(ctx, e.Owner, id, loc); err == nil {
				err = &calendar.TaskConflict{Current: &now}
			}
		}
	}
	if errors.Is(err, davstore.ErrNotFound) {
		err = &calendar.TaskConflict{}
	}
	return e, err
}

// checkedTask leaves out of a conflict what others may not see any more.
func (s *server) checkedTask(ctx context.Context, e access.Grant, id int64, err error) error {
	var conflict *calendar.TaskConflict
	if e.Shared && errors.As(err, &conflict) && conflict.Current != nil {
		if _, _, hidden := s.sharedTask(ctx, e.Owner, id); hidden != nil {
			err = &calendar.TaskConflict{}
		}
	}
	return aboutTask(forDAVReader(e, err))
}

// mayBelow asks about the task that another one should belong to.
func (s *server) mayBelow(ctx context.Context, owner, parent int64) error {
	if parent == 0 {
		return nil
	}
	g, err := s.mayShared(ctx, access.Read, access.Task, parent)
	if err == nil && g.Owner != owner {
		err = errOnlyOwner
	}
	if err == nil && g.Shared {
		_, _, err = s.sharedTask(ctx, g.Owner, parent)
	}
	return err
}

type newTaskIn struct {
	Body partial[calendar.NewTask]
	zoned
}

func (s *server) createTask(ctx context.Context, in newTaskIn) (saved calendar.SavedTask, err error) {
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return saved, err
	}
	req := in.Body.Given
	g, err := s.mayShared(ctx, access.Write, access.Calendar, req.ListID)
	if err == nil {
		err = s.mayBelow(ctx, g.Owner, req.ParentID)
	}
	if err != nil {
		return saved, aboutTask(err)
	}
	saved, err = s.opts.TaskEditor.Create(ctx, g.Owner, req, loc)
	if err == nil && g.Shared {
		s.recordEvent(ctx, g, req.ListID, shares.Create)
	}
	return saved, aboutTask(forDAVReader(g, err))
}

type taskChangeIn struct {
	byID
	Body partial[calendar.TaskChange]
	zoned
}

// updateTask changes the fields that are given. Status 409 means that someone else was faster.
func (s *server) updateTask(ctx context.Context, in taskChangeIn) (saved calendar.SavedTask, err error) {
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return saved, err
	}
	req := in.Body.Given
	e, err := s.taskToChange(ctx, in.ID, req.ETag, loc)
	if err == nil && req.ListID != 0 {
		err = s.moveTo(ctx, e.Grant, access.Calendar, req.ListID)
	}
	if err == nil && req.ParentID != nil {
		err = s.mayBelow(ctx, e.Owner, *req.ParentID)
	}
	if err == nil && e.Shared && req.ListID != 0 && req.ListID != e.collection {
		err = s.nothingPrivateBelow(ctx, e.Grant, in.ID)
	}
	if err != nil {
		return saved, s.checkedTask(ctx, e.Grant, in.ID, err)
	}
	saved, err = s.opts.TaskEditor.By(userID(ctx)).Change(ctx, e.Owner, in.ID, req, loc)
	if err == nil && e.Shared {
		s.recordEvent(ctx, e.Grant, e.collection, shares.Change)
	}
	return saved, s.checkedTask(ctx, e.Grant, in.ID, err)
}

// nothingPrivateBelow keeps someone from moving tasks along that they cannot see.
func (s *server) nothingPrivateBelow(ctx context.Context, g access.Grant, id int64) error {
	below, err := s.opts.TaskEditor.Below(ctx, g.Owner, id)
	for _, x := range below {
		if _, alone, hidden := s.sharedTask(ctx, g.Owner, x); err == nil && (hidden != nil || !alone) {
			err = errOnlyOwner
		}
	}
	return err
}

type taskRemoval struct {
	ETag string `json:"etag"`
}

type removedTask struct {
	// Undo brings the task back for a short time.
	Undo string `json:"undo"`
}

type taskRemovalIn struct {
	byID
	Body taskRemoval
	zoned
}

// deleteTask removes a task. Those that belong to it stay.
func (s *server) deleteTask(ctx context.Context, in taskRemovalIn) (out removedTask, err error) {
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return out, err
	}
	e, err := s.taskToChange(ctx, in.ID, in.Body.ETag, loc)
	if err == nil {
		out.Undo, err = s.opts.TaskEditor.By(userID(ctx)).Delete(ctx, e.Owner, in.ID, in.Body.ETag, loc)
	}
	if err == nil && e.Shared {
		s.recordEvent(ctx, e.Grant, e.collection, shares.Delete)
	}
	return out, s.checkedTask(ctx, e.Grant, in.ID, err)
}

type undoTaskIn struct {
	Body removedTask
	zoned
}

// undoTask takes back the last change of a task, or brings back one that was deleted.
func (s *server) undoTask(ctx context.Context, in undoTaskIn) (saved calendar.SavedTask, err error) {
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return saved, err
	}
	editor := s.opts.TaskEditor.By(userID(ctx))
	g, collection, err := s.ownerOfDeleted(ctx, editor, access.Calendar, in.Body.Undo)
	if err != nil {
		return saved, aboutTask(err)
	}
	saved, err = editor.Undo(ctx, g.Owner, in.Body.Undo, loc)
	if g.Shared && err == nil {
		s.recordEvent(ctx, g, collection, shares.Restore)
	}
	return saved, aboutTask(forDAVReader(g, err))
}

// foundTasks are the tasks that a search has found: first those to do.
type foundTasks struct {
	Tasks   []calendar.Task `json:"tasks"`
	More    bool            `json:"more"`    // there are too many to return all
	Skipped bool            `json:"skipped"` // see foundContacts
}

// searchTasks finds up to 200 tasks, without those that are hidden.
func (s *server) searchTasks(ctx context.Context, in with[elsewhereRequest]) (foundTasks, error) {
	q, zone, err := in.Body.parse()
	out := foundTasks{Skipped: q.Words(false) == nil}
	if err == nil {
		out.Tasks, out.More, err = s.opts.Calendar.SearchTasks(ctx, userID(ctx), q, zone, maxFound)
	}
	return out, err
}
