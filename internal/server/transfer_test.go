package server

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/transfer"
)

func (s *accountServer) uploadImport(who *http.Cookie, want int, files ...string) *httptest.ResponseRecorder {
	s.t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	for i, f := range files {
		w, err := form.CreateFormFile("file", fmt.Sprintf("file%d.ics", i))
		if err != nil {
			s.t.Fatal(err)
		}
		w.Write([]byte(f)) //nolint:errcheck
	}
	form.Close()
	r := httptest.NewRequest("POST", "/api/v1/import", &b)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Origin", "http://"+r.Host)
	if who != nil {
		r.AddCookie(who)
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, r)
	if rec.Code != want {
		s.t.Fatalf("upload: %d %s, want %d", rec.Code, rec.Body, want)
	}
	return rec
}

func TestImportAndExport(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work: all/of it")
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.call(s.alice, "GET", "/api/v1/export", "", 409) // no login yet
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davPassword), 200)
	id := s.waitCalendars(s.alice, davstore.Idle, "Work: all/of it").Calendars[0].ID

	if body := s.call(s.alice, "GET", "/api/v1/import", "", 200).Body.String(); body != "{\"import\":null}\n" {
		t.Error(body)
	}
	file := davtest.Event("one", "20260105T090000Z", "One")
	s.uploadImport(nil, 401, file)
	s.uploadImport(s.alice, 400)
	if body := s.uploadImport(s.alice, 400, "hello").Body.String(); !strings.Contains(body, "importNoFile") {
		t.Error(body)
	}
	s.uploadImport(s.alice, 400, strings.Repeat(" ", transfer.MaxUpload+1))
	got := decode[transfer.Import](t, s.uploadImport(s.alice, 201, file))
	base, body := "/api/v1/import/"+got.ID, fmt.Sprintf(`{"targets":[{"collectionId":%d}]}`, id)
	if p := decode[[]transfer.Preview](t, s.call(s.alice, "POST", base+"/preview", body, 200)); len(p) != 1 || p[0].New != 1 {
		t.Errorf("%+v", p)
	}
	s.call(s.alice, "POST", base+"/start", `{"targets":[{}]}`, 400)
	s.call(s.alice, "POST", base+"/start", `{"targets":[{"collectionId":999}]}`, 404)
	s.call(s.bob, "POST", base+"/start", body, 400)
	s.call(s.alice, "POST", base+"/start", body, 200)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		now := decode[currentImport](t, s.call(s.alice, "GET", "/api/v1/import", "", 200)).Import
		if now.State == transfer.Done && now.Added == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%+v", now)
		}
	}

	path := fmt.Sprintf("/api/v1/calendars/%d/export", id)
	rec := s.call(s.alice, "GET", path, "", 200)
	if d := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(d, `attachment; filename="Work_ all_of it 20`) || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%v", rec.Header())
	}
	if !strings.Contains(rec.Body.String(), "SUMMARY:One") || !strings.HasSuffix(rec.Body.String(), "END:VCALENDAR\r\n") {
		t.Error(rec.Body)
	}
	if body := s.call(s.alice, "GET", "/api/v1/export", "", 200).Body.String(); !strings.HasPrefix(body, "PK") {
		t.Errorf("%.20q", body)
	}
	s.call(s.bob, "GET", path, "", 404)
	s.call(nil, "GET", path, "", 401)
	s.call(nil, "GET", "/api/v1/export", "", 401)

	s.call(s.alice, "DELETE", base, "", 204)
	if body := s.call(s.alice, "GET", "/api/v1/import", "", 200).Body.String(); body != "{\"import\":null}\n" {
		t.Error(body)
	}
}
