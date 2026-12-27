package ics

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// TaskChange is what the user wants to be different. Nil fields stay as they are.
type TaskChange struct {
	Title    *string   `json:"title"`
	Notes    *string   `json:"notes"`
	Due      *TaskDue  `json:"due"`
	Priority *Priority `json:"priority"`
	// URL is a web address, such as that of the message that the task is about.
	URL *string `json:"url"`
	// Repeat needs a due date.
	Repeat *Repeat `json:"repeat"`
	// Reminder counts from the due date.
	Reminder *ReminderChange `json:"reminder"`
	// Done of a repeating task means the date that is due. The task then moves to its next one.
	Done *bool `json:"done"`
	// Parent is the UID of the task that it belongs to, or empty for none.
	Parent *string `json:"-"`
}

// taskEditor changes the text of one object with a task.
type taskEditor struct {
	*editor
	tasks *Tasks
	parts map[*todo]*contentline.Component
}

// CreateTask writes a new task.
func CreateTask(uid string, c TaskChange, now time.Time) (string, error) {
	task := &contentline.Component{Name: ical.CompToDo}
	task.Add(contentline.NewProp(ical.PropUID, uid))
	task.Add(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
	task.Add(contentline.NewProp(ical.PropCreated, stamp(now)))
	task.Add(contentline.NewProp(ical.PropLastModified, stamp(now)))
	cal := &contentline.Component{Name: ical.CompCalendar}
	cal.Add(contentline.NewProp(ical.PropVersion, "2.0"))
	cal.Add(contentline.NewProp(ical.PropProductID, "-//Scrinium//Scrinium//EN"))
	cal.Parts = append(cal.Parts, contentline.Part{Child: task})
	if c.Title == nil {
		c.Title = new(string)
	}
	e, err := newTaskEditor(cal.String(), now)
	if err != nil {
		return "", err
	}
	if err := e.change(c, time.UTC); err != nil {
		return "", err
	}
	return e.result()
}

// EditTask applies c to a task, for someone in loc.
func EditTask(data string, c TaskChange, now time.Time, loc *time.Location) (string, error) {
	e, err := newTaskEditor(data, now)
	if err != nil {
		return "", err
	}
	if err := e.change(c, loc); err != nil {
		return "", err
	}
	return e.result()
}

func newTaskEditor(data string, now time.Time) (*taskEditor, error) {
	tasks, err := ParseTask(data)
	if err != nil || tasks == nil {
		return nil, ErrNotEditable
	}
	cal, err := contentline.Read(data, ical.CompCalendar)
	if err != nil {
		return nil, ErrNotEditable
	}
	list := cal.Children(ical.CompToDo)
	e := &taskEditor{&editor{cal: cal, obj: &Object{UID: tasks.UID}, now: now}, tasks, map[*todo]*contentline.Component{}}
	changed := tasks.changed
	for _, c := range list { // both have the order of the text
		switch {
		case c.Get(ical.PropRecurrenceID) == nil && e.parts[tasks.series] == nil && tasks.series != nil:
			e.parts[tasks.series] = c
		case c.Get(ical.PropRecurrenceID) != nil && len(changed) > 0:
			e.parts[changed[0]] = c
			changed = changed[1:]
		default:
			return nil, ErrNotEditable
		}
	}
	return e, nil
}

func (e *taskEditor) change(c TaskChange, loc *time.Location) error {
	if c.Done != nil && !*c.Done {
		if err := e.reopen(); err != nil {
			return err
		}
	}
	x := e.tasks.open(func(*todo) bool { return true })
	if x == nil { // it is done, and its texts can still change
		if x = e.tasks.series; x == nil {
			x = e.tasks.changed[len(e.tasks.changed)-1]
		}
	}
	part := e.parts[x]
	if part == nil { // a later date of the series, because another program has stored what was done
		part = e.parts[e.tasks.series]
		if c.Due != nil || c.Repeat != nil {
			if err := e.moveOn(x); err != nil {
				return err
			}
		}
	}
	if err := setTexts(part, c); err != nil {
		return err
	}
	if c.URL != nil {
		if err := setURL(part, *c.URL); err != nil {
			return err
		}
	}
	if c.Priority != nil && *c.Priority != x.priority() {
		number, ok := map[Priority]int{NoPriority: 0, High: 1, Medium: 5, Low: 9}[*c.Priority]
		switch {
		case !ok:
			return invalid.New(phrase.BadRequest.Say())
		case number == 0:
			part.Remove(ical.PropPriority)
		default:
			part.Set(contentline.NewProp(ical.PropPriority, strconv.Itoa(number)))
		}
	}
	if c.Parent != nil && *c.Parent != x.parent() {
		part.Keep(func(p contentline.Part) bool {
			return p.Prop == nil || p.Prop.Name != ical.PropRelatedTo || !isParent(p.Prop.Params)
		})
		if *c.Parent != "" {
			part.Add(contentline.TextProp(ical.PropRelatedTo, *c.Parent))
		}
	}
	if c.Due != nil || c.Repeat != nil {
		if err := e.changeDates(part, x, c.Due, c.Repeat); err != nil {
			return err
		}
	}
	if c.Reminder != nil {
		if err := changeTaskReminder(part, c.Reminder); err != nil {
			return err
		}
	}
	touch(part, e.now)
	if c.Done != nil && *c.Done {
		return e.finish(loc)
	}
	return nil
}

func setTexts(part *contentline.Component, c TaskChange) error {
	if c.Title != nil {
		title := contentline.Line(strings.TrimSpace(*c.Title))
		switch {
		case title == "":
			return invalid.New(phrase.TaskTitle.Say())
		case len(title) > maxTitle:
			return invalid.New(phrase.TooLong.Say())
		}
		part.Set(contentline.TextProp(ical.PropSummary, title))
	}
	if c.Notes != nil {
		if len(*c.Notes) > maxDescription {
			return invalid.New(phrase.TooLong.Say())
		}
		part.Remove("X-ALT-DESC")
		if notes := strings.TrimSpace(*c.Notes); notes == "" {
			part.Remove(ical.PropDescription)
		} else {
			part.Set(contentline.TextProp(ical.PropDescription, notes))
		}
	}
	return nil
}

// setURL only takes web addresses: programs open them with a click.
func setURL(part *contentline.Component, address string) error {
	if address == "" {
		part.Remove(ical.PropURL)
		return nil
	}
	u, err := url.Parse(address)
	if err != nil || len(address) > maxTitle || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return invalid.New(phrase.BadRequest.Say())
	}
	part.Set(contentline.NewProp(ical.PropURL, u.String()))
	return nil
}

func touch(part *contentline.Component, now time.Time) {
	modified(part, part, now)
	part.Set(contentline.NewProp(ical.PropDateTimeStamp, stamp(now)))
}

// reload reads what the text says by now.
func (e *taskEditor) reload() error {
	again, err := newTaskEditor(e.cal.String(), e.now)
	if err == nil {
		*e = *again
	}
	return err
}

// reopen takes back that a task is done.
func (e *taskEditor) reopen() error {
	if e.tasks.open(func(*todo) bool { return true }) != nil {
		return nil
	}
	x := e.tasks.series
	if x == nil || !x.done() { // the last one that was done
		x = nil
		for _, c := range e.tasks.changed {
			if c.done() && (x == nil || c.start.wall.After(x.start.wall)) {
				x = c
			}
		}
	}
	if x == nil {
		return ErrNotEditable
	}
	e.parts[x].Remove(ical.PropStatus, ical.PropCompleted, ical.PropPercentComplete)
	touch(e.parts[x], e.now)
	return e.reload()
}

// finish marks the date that is due as done.
func (e *taskEditor) finish(loc *time.Location) error {
	if err := e.reload(); err != nil {
		return err
	}
	x := e.tasks.open(func(*todo) bool { return true })
	if x == nil {
		return nil // it is done already
	}
	series := e.tasks.series
	if x.replaces == nil && series.repeats() {
		// Nobody has to make up for dates that have gone by.
		y, m, d := e.now.In(loc).Date()
		today := time.Date(y, m, d, 0, 0, 0, 0, loc)
		next := e.tasks.open(func(n *todo) bool {
			at := n.start
			if n.hasDue {
				at = n.due
			}
			return n.start.wall.After(x.start.wall) && !at.at(loc).Before(today)
		})
		if next != nil {
			// A date that was changed on its own has its own component. The series goes there, too.
			to := next.start
			if next.replaces != nil {
				to = series.inSeries(*next.replaces)
			}
			if err := e.moveOn(series.at(to)); err != nil {
				return err
			}
			part := e.parts[series]
			part.Remove(ical.PropStatus, ical.PropCompleted, ical.PropPercentComplete)
			touch(part, e.now)
			return nil
		}
	}
	part := e.parts[x]
	if part == nil {
		part = e.parts[series]
	}
	part.Set(contentline.NewProp(ical.PropStatus, "COMPLETED"))
	part.Set(contentline.NewProp(ical.PropCompleted, stamp(e.now)))
	part.Set(contentline.NewProp(ical.PropPercentComplete, "100"))
	touch(part, e.now)
	return nil
}

// moveOn makes a later date the first one of the series.
func (e *taskEditor) moveOn(to *todo) error {
	s := e.tasks.series
	part := e.parts[s]
	by := to.start.wall.Sub(s.start.wall)
	if by <= 0 {
		return nil
	}
	if r := s.rule; r != nil && r.opt.Count > 0 {
		gone := 0
		next := r.iterator()
		for wall, ok := next(); ok && wall.Before(to.start.wall) && gone < r.opt.Count; wall, ok = next() {
			gone++
		}
		var rule []string
		for p := range strings.SplitSeq(part.Value(ical.PropRecurrenceRule), ";") {
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(p)), "COUNT=") {
				p = "COUNT=" + strconv.Itoa(max(1, r.opt.Count-gone))
			}
			rule = append(rule, p)
		}
		part.Set(contentline.NewProp(ical.PropRecurrenceRule, strings.Join(rule, ";")))
	}
	if s.starts {
		part.Set(likeProp(ical.PropDateTimeStart, part.Get(ical.PropDateTimeStart), to.start))
	}
	if like := part.Get(ical.PropDue); like != nil {
		part.Set(likeProp(ical.PropDue, like, to.due))
	}
	for _, alarm := range part.Children(ical.CompAlarm) {
		p := alarm.Get(ical.PropTrigger)
		if p == nil {
			continue
		}
		if at, err := time.Parse(wallFormat+"Z", strings.TrimSpace(p.Value)); err == nil {
			p = withParams(p, func(ical.Params) {})
			p.Value = at.Add(by).Format(wallFormat) + "Z"
			alarm.Set(p)
		}
		alarm.Remove(propAcknowledged)
	}
	return nil
}

// changeDates writes a new due date and a new rule. x is what the task was before.
func (e *taskEditor) changeDates(part *contentline.Component, x *todo, due *TaskDue, repeat *Repeat) error {
	to, has := x.due, x.hasDue
	if due != nil {
		if has = due.At != ""; has {
			var err error
			if to, err = e.readDue(*due, x); err != nil {
				return err
			}
		}
	}
	rule := repeat != nil && repeat.Unit != Never
	if !has {
		if rule || repeat == nil && x.repeats() {
			return invalid.New(phrase.TaskRepeatNeedsDue.Say())
		}
		// Apple's programs write the same date as the start.
		if x.starts && x.hasDue && x.start.same(x.due) {
			part.Remove(ical.PropDateTimeStart)
		}
		part.Remove(ical.PropDue, ical.PropDuration, ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates)
		// What counts from the due date has nothing to count from.
		part.Keep(func(p contentline.Part) bool { return p.Child == nil || p.Child.Name != ical.CompAlarm })
		return nil
	}
	if rule {
		if err := repeat.check(to); err != nil {
			return err
		}
		r := parseRule(repeat.String(to), to)
		first, ok := r.iterator()()
		if r.ignored || !ok {
			return invalid.New(phrase.EventNeverHappens.Say())
		}
		to.wall = first
	}
	if !x.hasDue || !to.same(x.due) || part.Get(ical.PropDue) == nil {
		like := e.dueLike(part, x, to)
		// The start goes along, if it is another one. Both have to be of the same type.
		if x.starts {
			start := to
			if x.hasDue && x.start.date == to.date && x.due.date == to.date {
				start = x.start
				start.wall = start.wall.Add(to.wall.Sub(x.due.wall))
				start.zone = to.zone
			}
			if start.wall.After(to.wall) {
				start = to
			}
			part.Set(likeProp(ical.PropDateTimeStart, like, start))
		}
		part.Remove(ical.PropDuration)
		part.Set(likeProp(ical.PropDue, like, to))
	}
	if repeat == nil {
		return nil
	}
	if !rule {
		part.Remove(ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates)
		if x.starts && x.hasDue && x.start.same(x.due) {
			part.Remove(ical.PropDateTimeStart) // it was only there for the rule
		}
		return nil
	}
	if !x.starts { // some programs repeat only what has a start
		start := *part.Get(ical.PropDue)
		start.Name = ical.PropDateTimeStart
		part.Set(&start)
	}
	part.Remove(ical.PropRecurrenceDates, ical.PropExceptionDates)
	part.Set(contentline.NewProp(ical.PropRecurrenceRule, repeat.String(to)))
	return nil
}

func (e *taskEditor) readDue(due TaskDue, x *todo) (to moment, err error) {
	format := formTime
	if due.AllDay {
		format = time.DateOnly
	}
	wall, err := time.Parse(format, due.At)
	if err != nil || wall.Year() < minYear || wall.Year() > maxYear {
		return to, invalid.New(phrase.TaskDue.Say())
	}
	to = moment{wall: wall, date: due.AllDay}
	switch {
	case due.AllDay || due.TimeZone == "":
	case x.hasDue && x.due.zone != nil && due.TimeZone == x.when().TimeZone:
		to.zone = x.due.zone
		if wall.Equal(x.due.wall.Truncate(time.Minute)) {
			to.wall = x.due.wall // the form does not show seconds
		}
	default:
		loc := location(due.TimeZone)
		if loc == nil {
			return to, invalid.New(phrase.EventZone.Say())
		}
		to.zone = ianaZone{loc}
	}
	return to, nil
}

// dueLike shows how to write times in the zone of to.
func (e *taskEditor) dueLike(part *contentline.Component, x *todo, to moment) *ical.Prop {
	if x.hasDue && to.zone == x.due.zone && !x.due.date {
		for _, name := range []string{ical.PropDue, ical.PropDateTimeStart} {
			if p := part.Get(name); p != nil {
				return p
			}
		}
	}
	p := contentline.NewProp(ical.PropDue, "")
	if to.zone == nil {
		return p
	}
	if name := to.zone.name(); name == "UTC" {
		p.Value = "Z"
	} else {
		p.Params.Set(ical.ParamTimezoneID, name)
	}
	return p
}

// changeTaskReminder is changeReminder, counted from the due date (RFC 5545, section 3.2.14).
func changeTaskReminder(part *contentline.Component, r *ReminderChange) error {
	if r.SecondsBefore != nil && part.Get(ical.PropDue) == nil {
		return invalid.New(phrase.TaskReminderNeedsDue.Say())
	}
	if err := changeReminder(part, r); err != nil {
		return err
	}
	for _, alarm := range part.Children(ical.CompAlarm) {
		alarm.Set(withParams(alarm.Get(ical.PropTrigger), func(params ical.Params) {
			params.Set(ical.ParamRelated, "END")
			delete(params, ical.ParamValue) // it can have been a date
		}))
		alarm.Remove(propAcknowledged)
	}
	return nil
}

// result returns the text, after adding time zones that are missing and checking that it can be
// read again.
func (e *taskEditor) result() (string, error) {
	if err := e.addZones(); err != nil {
		return "", err
	}
	text := e.cal.String()
	if len(text) > maxSize {
		return "", invalid.New(phrase.TooLong.Say())
	}
	again, err := ParseTask(text)
	if err != nil || again == nil || again.UID != e.tasks.UID || len(again.changed) != len(e.tasks.changed) {
		return "", ErrNotEditable
	}
	return text, nil
}

// Kept names what a server has not stored of a task, although it was sent. Some store only simple
// tasks: Open-Xchange has no repetition.
func Kept(sent, stored string) (repeats, reminders, parent bool) {
	a, err := ParseTask(sent)
	b, err2 := ParseTask(stored)
	if err != nil || err2 != nil || a == nil || b == nil {
		return true, true, true
	}
	x, y := a.Now(time.UTC), b.Now(time.UTC)
	return !x.Repeats || y.Repeats, len(x.now.alarms) <= len(y.now.alarms), x.Parent == y.Parent
}

// HasTask is whether an object is a task.
func HasTask(data string) bool {
	t, err := ParseTask(data)
	return err == nil && t != nil
}

// Repeats tells whether a text has a repeating task.
func Repeats(data string) bool {
	t, err := ParseTask(data)
	return err == nil && t != nil && (t.series == nil || t.series.repeats())
}
