package db

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const root = "../.."

// queryFiles returns the files with queries and with the code for them. It looks at
// each one, and at the settings, because "go test" otherwise does not notice that
// something has changed that only sqlc reads, and repeats its last result.
func queryFiles(t *testing.T) (files []string) {
	t.Helper()
	for _, pattern := range []string{"sqlc.yaml", "internal/*/queries/*", "internal/*/*/queries/*"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(found) == 0 && pattern == "sqlc.yaml" {
			t.Fatal("no files", err)
		}
		for _, file := range found {
			if _, err := os.Stat(file); err != nil {
				t.Fatal(err)
			}
		}
		files = append(files, found...)
	}
	return files
}

// TestSQLC fails if the code for the queries is not what sqlc makes of the .sql
// files and the schema. sqlc also prepares every query. Without the network, the
// test needs an earlier "make sqlc", or it is skipped.
func TestSQLC(t *testing.T) {
	queryFiles(t)
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	tool := regexp.MustCompile(`github\.com/sqlc-dev/sqlc/cmd/sqlc@v\S+`).FindString(string(makefile))
	if tool == "" {
		t.Fatal("the Makefile does not name a version of sqlc")
	}
	needed := os.Getenv("SCRINIUM_TEST_SQLC") != ""
	modules, err := exec.CommandContext(t.Context(), "go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), "go", append([]string{"run", tool}, args...)...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if !needed {
			// Only what is on this computer already.
			cmd.Env = append(cmd.Env, "GOPROXY=file://"+strings.TrimSpace(string(modules))+"/cache/download", "GOSUMDB=off")
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("version"); err != nil {
		if needed {
			t.Fatalf("%v\n%s", err, out)
		}
		t.Skip(`sqlc is not there, "make sqlc" downloads it`)
	}
	if out, err := run("diff"); err != nil {
		t.Errorf("run \"make sqlc\": %v\n%s", err, out)
	}
	if out, err := run("vet"); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}

// TestQueries looks for what sqlc gets wrong without saying so.
func TestQueries(t *testing.T) {
	count := 0
	for _, file := range queryFiles(t) {
		if !strings.HasSuffix(file, ".sql.go") {
			continue
		}
		count++
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(strings.TrimSuffix(file, ".go")); err != nil {
			t.Errorf("%s is left over from queries that are gone", file)
		}
		for _, problem := range problems(string(b)) {
			t.Errorf("%s: %s", file, problem)
		}
	}
	if count == 0 {
		t.Error("no queries found")
	}
}

func problems(code string) (found []string) {
	for _, m := range regexp.MustCompile("(?s)const \\w+ = `-- name: (\\w+) .*?`").FindAllStringSubmatch(code, -1) {
		// The list takes as many numbers as it has values, so the ones behind it would
		// mean its values.
		if _, after, ok := strings.Cut(m[0], "/*SLICE:"); ok && regexp.MustCompile(`\?\d`).MatchString(after) {
			found = append(found, m[1]+` has a parameter with a number behind sqlc.slice: put the list last, or use only "?"`)
		}
	}
	// SQLite takes a name that is left over for a parameter, too.
	for _, m := range regexp.MustCompile("(?s)const \\w+ = `-- name: (\\w+) .*?`").FindAllStringSubmatch(code, -1) {
		if name := regexp.MustCompile(`@\w+`).FindString(m[0]); name != "" {
			found = append(found, m[1]+" still has "+name+": sqlc has not seen it, for example because of a backslash in quotes before it")
		}
	}
	// sqlc does not know the type of some expressions, and of all parameters if a
	// query has both "?" and names that it uses twice.
	for _, m := range regexp.MustCompile(`(?m)^\t(\w+) +any$|^func \(q \*Queries\) (\w+)\(.*\bany\b.*$`).FindAllStringSubmatch(code, -1) {
		found = append(found, m[1]+m[2]+" has no type: give it one with CAST, or name all parameters")
	}
	return found
}

func TestProblems(t *testing.T) {
	for code, want := range map[string]int{
		"const a = `-- name: A :many\nSELECT id FROM t WHERE a = ?1 AND b IN (/*SLICE:b*/?) AND c = ?3\n`": 1,
		"const a = `-- name: A :many\nSELECT id FROM t WHERE a = ?1 AND b IN (/*SLICE:b*/?)\n`\n" +
			"const b = `-- name: B :many\nSELECT id FROM t WHERE a = ?1\n`": 0,
		"const a = `-- name: A :many\nSELECT id FROM t WHERE b IN (/*SLICE:b*/?) AND c = ?\n`":    0,
		"const a = `-- name: A :many\nSELECT id FROM t WHERE a LIKE ?1 ESCAPE '\\' OR b = @b\n`":  1,
		"type AParams struct {\n\tHandle   any\n\tHandle_2 any\n}":                                2,
		"type AParams struct {\n\tHandle string\n}":                                               0,
		"func (q *Queries) A(ctx context.Context, words any) error {":                             1,
		"func (q *Queries) A(ctx context.Context) ([]any, error) {":                               1,
		"func (q *Queries) A(ctx context.Context, words string) error {\n\tvar queryParams []any": 0,
	} {
		if got := problems(code); len(got) != want {
			t.Errorf("got %q for\n%s", got, code)
		}
	}
}
