package server

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestLicenses compares the list of the page "About Scrinium" with what is in the program. The licences
// want to go along with it. For the packages from npm, see web/scripts/licenses.test.mjs.
func TestLicenses(t *testing.T) {
	t.Parallel()
	var list struct {
		Own   string
		Parts []struct{ Name, Version string }
	}
	content, err := os.ReadFile("../../web/src/licenses.json")
	if err == nil {
		err = json.Unmarshal(content, &list)
	}
	if err != nil {
		t.Fatal(err)
	}
	if own, err := os.ReadFile("../../LICENSE"); err != nil || strings.TrimSpace(string(own)) != list.Own {
		t.Errorf("the licence of Scrinium is not that of the file: %v", err)
	}
	has := map[string]string{}
	for _, p := range list.Parts {
		has[p.Name] = p.Version
	}
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}", "./cmd/scrinium")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux")
	modules, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for line := range strings.Lines(string(modules)) {
		name, version, _ := strings.Cut(strings.TrimSpace(line), " ")
		if name != "" && !used[name] && has[name] != version {
			t.Errorf("%s %s is not in the list of licences, run: make licenses", name, version)
		}
		used[name] = true
	}
	for _, p := range list.Parts {
		if strings.Contains(p.Name, ".") && !used[p.Name] {
			t.Errorf("%s is in the list of licences, but not in Scrinium any more, run: make licenses", p.Name)
		}
	}
}
