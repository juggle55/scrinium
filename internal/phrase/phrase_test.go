package phrase

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestSay(t *testing.T) {
	text := Join(ShortAccess.Say("Google"), nil, NoSending.Say("{email}", "a@x.test"))
	if want := "Google only gave access for a short time. Remove Scrinium from the connected apps in your Google account, then sign in again. {email} does not let Scrinium send mail as a@x.test."; text.String() != want {
		t.Errorf("got %q", text)
	}
	data, _ := json.Marshal(NoSuchHost.Say(`a"b`))
	if want := `[{"code":"noSuchHost","values":{"host":"a\"b"},"text":"The host \"a\"b\" does not exist."}]`; string(data) != want {
		t.Errorf("got %s", data)
	}
	if codes, english := All(); len(codes) != len(english) {
		t.Error("two phrases have the same code")
	}
}

// TestDetails checks that every phrase is used, and with as many details as it
// has placeholders.
func TestDetails(t *testing.T) {
	names := map[string]int{} // of the variables, with their placeholders
	file, err := parser.ParseFile(token.NewFileSet(), "phrases.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, english := All()
	ast.Inspect(file, func(n ast.Node) bool {
		if v, ok := n.(*ast.ValueSpec); ok {
			code := strings.Trim(v.Values[0].(*ast.CallExpr).Args[0].(*ast.BasicLit).Value, `"`)
			different := map[string]bool{}
			for _, p := range placeholder.FindAllString(english[code], -1) {
				different[p] = true
			}
			names[v.Names[0].Name] = len(different)
		}
		return true
	})

	used := map[string]bool{}
	err = filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if name := phraseName(n); name != "" {
				used[name] = true
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			say, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || say.Sel.Name != "Say" {
				return true
			}
			if name := phraseName(say.X); name != "" && len(call.Args) != names[name] {
				t.Errorf("%s: %s needs %d details", files.Position(call.Pos()), name, names[name])
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range names {
		if !used[name] {
			t.Errorf("%s is not used", name)
		}
	}
}

// phraseName returns X if n is phrase.X.
func phraseName(n ast.Node) string {
	if s, ok := n.(*ast.SelectorExpr); ok {
		if p, ok := s.X.(*ast.Ident); ok && p.Name == "phrase" {
			return s.Sel.Name
		}
	}
	return ""
}
