package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/shares"
)

const tasksPath, asUTC = "/api/v1/tasks", "?timeZone=UTC"

func (s *sharedDAV) tasks(who *http.Cookie, list int64) []calendar.Task {
	s.t.Helper()
	all := decode[tasksResponse](s.t, s.call(who, "GET", tasksPath+asUTC, "", 200)).Tasks
	return slices.DeleteFunc(all, func(x calendar.Task) bool { return x.ListID != list })
}

// TestSharedTasks has private tasks, of which others only see that they are there.
func TestSharedTasks(t *testing.T) {
	t.Parallel()
	eachSharedDAV(t, func(s *sharedDAV) {
		t := s.t
		// The calendars of real servers take no tasks, so this needs a list.
		name := fmt.Sprint("Tasks", time.Now().UnixNano())
		s.call(s.alice, "POST", tasksPath+"/lists", fmt.Sprintf(`{"name":%q,"color":"#336699"}`, name), 204)
		if err := s.db.QueryRow(`SELECT id FROM dav_collections WHERE name = ?`, name).Scan(&s.team); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			do(s.h, "DELETE", fmt.Sprint("/api/v1/calendars/", s.team), fmt.Sprintf(`{"name":%q}`, name), s.alice)
		})
		uid := func(n int) string { return fmt.Sprintf("task-%d-%d", n, time.Now().UnixNano()) }
		open, private, below := uid(1), uid(2), uid(3)
		s.put(s.team, open, davtest.Task(open, "Bake a cake"))
		s.put(s.team, private, davtest.Task(private, "Buy a present", "CLASS:PRIVATE", "DESCRIPTION:for bob"))
		s.put(s.team, below, davtest.Task(below, "Wrap the present", "CLASS:PRIVATE", "RELATED-TO:"+open))
		if n := len(s.tasks(s.bob, s.team)); n != 0 {
			t.Errorf("before sharing, bob sees %d", n)
		}
		path := s.share(shares.Calendar, s.team, "read")

		list := s.tasks(s.bob, s.team)
		busy := 0
		var cake calendar.Task
		for _, x := range list {
			if x.Busy {
				if busy++; x.Title != "" || x.HasNotes || x.ETag != "" || x.ParentID != 0 {
					t.Errorf("a private task: %+v", x)
				}
				s.call(s.bob, "GET", fmt.Sprint(tasksPath, "/", x.ID, asUTC), "", 404)
				continue
			}
			cake = x
		}
		if len(list) != 3 || busy != 2 || cake.Title != "Bake a cake" {
			t.Fatalf("bob sees %+v", list)
		}
		one := fmt.Sprint(tasksPath, "/", cake.ID, asUTC)
		change := fmt.Sprintf(`{"etag":%q,"done":true}`, cake.ETag)
		s.call(s.bob, "GET", one, "", 200)
		s.call(s.bob, "PUT", one, change, 403)
		if body := s.call(s.bob, "POST", "/api/v1/search/tasks", `{"query":"present","timeZone":"UTC"}`, 200).Body.String(); strings.Contains(body, "resent") {
			t.Errorf("bob finds %s", body)
		}

		s.call(s.alice, "PUT", path+"/2", `{"permission":"write"}`, 204)
		saved := decode[calendar.SavedTask](t, s.call(s.bob, "PUT", one, change, 200))
		if !saved.Task.Done || saved.Undo == "" {
			t.Errorf("%+v", saved)
		}
		s.call(s.alice, "POST", tasksPath+"/undo"+asUTC, fmt.Sprintf(`{"undo":%q}`, saved.Undo), 409) // it is not hers
		saved = decode[calendar.SavedTask](t, s.call(s.bob, "POST", tasksPath+"/undo"+asUTC, fmt.Sprintf(`{"undo":%q}`, saved.Undo), 200))
		if saved.Task.Done {
			t.Error("still done")
		}
		// An old version, and one that has become private meanwhile.
		if body := s.call(s.bob, "PUT", one, `{"etag":"old","done":true}`, 409).Body.String(); !strings.Contains(body, "taskConflict") || !strings.Contains(body, "Bake") {
			t.Errorf("%s", body)
		}
		if got := s.log(path); !strings.Contains(got, "change") {
			t.Errorf("the log says %s", got)
		}
		s.call(s.bob, "DELETE", one, fmt.Sprintf(`{"etag":%q}`, saved.Task.ETag), 200)
	})
}

func TestTaskLists(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	sim := davtest.NewSim(t)
	sim.Set("alice", "work", "Work")
	sim.Put("alice", "work", "1.ics", davtest.Task("1", "Milk"))
	sim.Put("alice", "work", "2.ics", davtest.Event("2", "20260302T090000Z", "Meeting"))
	s.withCalendar(testBox(t), sim.URL)
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davtest.SimPassword), 200)
	work := s.waitCalendars(s.alice, "idle", "Work").Calendars[0].ID
	s.call(s.alice, "POST", tasksPath+"/lists", `{"name":"","color":"#112233"}`, 400)
	s.call(s.alice, "POST", tasksPath+"/lists", `{"name":"Todo","color":"#112233"}`, 204)
	lists := decode[taskLists](t, s.call(s.alice, "GET", tasksPath+"/lists", "", 200))
	if len(lists.Lists) != 2 || lists.Status == nil || lists.Lists[1].Open != 1 || !lists.Lists[1].WithEvents {
		t.Fatalf("%+v", lists)
	}
	// As a real server lists it.
	todo := lists.Lists[0].ID
	if _, err := s.db.Exec(`UPDATE dav_collections SET events = 0 WHERE id = ?`, todo); err != nil {
		t.Fatal(err)
	}
	for _, c := range s.calendars(s.alice).Calendars {
		if c.ID == todo {
			t.Error("a list of tasks is among the calendars")
		}
	}
	event := fmt.Sprintf(`{"calendarId":%d,%s}`, todo, times)
	if body := s.call(s.alice, "POST", "/api/v1/calendar/events"+inZone, event, 409).Body.String(); !strings.Contains(body, "calendarWrongUse") {
		t.Error(body)
	}
	s.call(s.alice, "POST", tasksPath+asUTC, fmt.Sprintf(`{"listId":%d,"title":"Bins"}`, todo), 201)
	s.call(s.alice, "GET", tasksPath+asUTC+"&done=1", "", 200)
	s.call(s.alice, "GET", tasksPath+"?timeZone=Mars", "", 400)

	// Everything is in the export, also from a list of its own.
	rec := s.call(s.alice, "GET", "/api/v1/export", "", 200)
	archive, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	texts := ""
	for _, f := range archive.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(r)
		texts += f.Name + string(data)
	}
	for _, want := range []string{"Todo", "SUMMARY:Bins", "SUMMARY:Milk", "SUMMARY:Meeting"} {
		if !strings.Contains(texts, want) {
			t.Errorf("%s is not in the export", want)
		}
	}
	// The settings of a list are those of a calendar.
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/calendars/", work), `{"hidden":true}`, 204)
	s.call(s.alice, "DELETE", fmt.Sprint("/api/v1/calendars/", todo), `{"name":"Todo"}`, 204)
	if lists := decode[taskLists](t, s.call(s.alice, "GET", tasksPath+"/lists", "", 200)).Lists; len(lists) != 1 || !lists[0].Hidden {
		t.Errorf("%+v", lists)
	}
}
