package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// large are the tables that grow with every message, event and contact of all users. A
// query that begins by reading a whole one gets slower for everyone with each new user.
var large = []string{"messages", "seen_here", "conversation_ids", "addresses", "dav_objects", "events", "event_texts", "tasks",
	"contacts", "contact_emails", "contact_groups", "contact_group_members", "contact_categories"}

// scans are the queries that may, and why.
var scans = map[string]string{
	"UnreadStarred":       "the index has only what is starred, which is little",
	"UnreadTagged":        "the index has only what has a keyword, which is little",
	"KeywordsInUse":       "the same",
	"TaggedWith":          "the same",
	"Exchanged":           "walks through the messages by date until it has enough",
	"ForgetConversations": "once a day, and it is about all of them",
	"AddUser":             "only its plan: a new user has nothing that could be deleted",
	"DeleteUser":          "rare, and seen_here is small",
}

// TestNoQueryReadsALargeTable asks SQLite how it would run each query. That does not depend on what
// is in the tables, because Scrinium never lets SQLite count them (ANALYZE), see docs/database.md.
func TestNoQueryReadsALargeTable(t *testing.T) {
	t.Parallel()
	database, err := Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	count, used := 0, map[string]bool{}
	for _, file := range queryFiles(t) {
		if !strings.HasSuffix(file, ".sql.go") {
			continue
		}
		code, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile("(?s)const \\w+ = `-- name: (\\w+) .*?\n(.*?)`").FindAllStringSubmatch(string(code), -1) {
			name, query := m[1], m[2]
			count++
			// The same table can have several short names in a query.
			tables := map[string]string{}
			for _, table := range large {
				tables[table] = table
				for _, as := range regexp.MustCompile(`\b`+table+` AS (\w+)`).FindAllStringSubmatch(query, -1) {
					tables[as[1]] = table
				}
			}
			for _, step := range plan(t, database, name, query) {
				scanned := regexp.MustCompile(`^SCAN (\w+)`).FindStringSubmatch(step)
				if scanned == nil || tables[scanned[1]] == "" || strings.Contains(step, "VIRTUAL TABLE") {
					continue
				}
				if used[name] = true; scans[name] == "" {
					t.Errorf("%s in %s reads all of %s: %s", name, file, tables[scanned[1]], step)
				}
			}
		}
	}
	if count < 400 {
		t.Errorf("only %d queries found", count)
	}
	for name := range scans {
		if !used[name] {
			t.Errorf("%s does not read a whole table, or is gone: take it out of scans", name)
		}
	}
}

// plan returns the steps of a query. What its parameters are does not matter.
func plan(t *testing.T, database *sql.DB, name, query string) (steps []string) {
	t.Helper()
	parameters, highest := 0, 0
	for _, m := range regexp.MustCompile(`\?(\d*)`).FindAllStringSubmatch(query, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil {
			highest = max(highest, n)
		} else {
			parameters++
		}
	}
	rows, err := database.Query("EXPLAIN QUERY PLAN "+query, make([]any, parameters+highest)...)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, unused int
		var step string
		if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, step)
	}
	return steps
}
