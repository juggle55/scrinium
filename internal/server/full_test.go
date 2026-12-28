package server

import (
	"net/http"
	"strings"
	"testing"
)

// Whoever writes while the disk is full learns why nothing is stored, and can go on once there is
// room again.
func TestFullDisk(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	exec := func(query string) {
		t.Helper()
		if _, err := s.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	template := `{"name":"Long","subject":"","text":"` + strings.Repeat("x", 10_000) + `"}`
	exec(`VACUUM`)                    // no empty pages are left
	exec(`PRAGMA max_page_count = 1`) // no more than there are
	answer := s.call(s.alice, "POST", "/api/v1/templates", template, http.StatusInsufficientStorage)
	if !strings.Contains(answer.Body.String(), `"code":"diskFull"`) {
		t.Errorf("answer: %s", answer.Body)
	}
	s.call(s.alice, "GET", "/api/v1/templates", "", http.StatusOK)
	exec(`PRAGMA max_page_count = 1000000`)
	s.call(s.alice, "POST", "/api/v1/templates", template, http.StatusCreated)
}
