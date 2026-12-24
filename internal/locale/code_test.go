package locale_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/juggle55/scrinium/internal/locale"
)

// foreignLetters finds letters outside ASCII in Go code, but not in its comments.
// Those on a line with a comment "letters: why" are allowed.
func foreignLetters(name string, code []byte) (found []string) {
	files := token.NewFileSet()
	file := files.AddFile(name, -1, len(code))
	var s scanner.Scanner
	s.Init(file, code, nil, 0)
	lines := strings.Split(string(code), "\n")
	for {
		pos, tok, text := s.Scan()
		if tok == token.EOF {
			return found
		}
		for i, r := range text {
			if r <= unicode.MaxASCII || !unicode.IsLetter(r) {
				continue
			}
			line := files.Position(pos).Line + strings.Count(text[:i], "\n")
			if !strings.Contains(lines[line-1], "// letters: ") {
				found = append(found, fmt.Sprintf("%s:%d: %s", name, line, strings.TrimSpace(lines[line-1])))
			}
			break
		}
	}
}

// walkCode calls do with every Go file that is part of the program.
func walkCode(t *testing.T, do func(path string, code []byte)) {
	t.Helper()
	files := 0
	for _, root := range []string{"../../internal", "../../cmd", "../../web"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && (d.Name() == "node_modules" || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			code, err := os.ReadFile(path)
			if err == nil {
				files++
				do(path, code)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 80 {
		t.Fatalf("only %d files", files)
	}
}

// TestNoLanguageInCode keeps words of a language out of the code. English and
// words without special letters slip through; those show up in the
// pseudo-language.
func TestNoLanguageInCode(t *testing.T) {
	sample := "package a\n\n// für\nvar a = \"Grüße\"\nvar b = `x\nä`\nvar c = 'ß' // letters: a reason\nvar d = \"…·\"\n"
	if got := foreignLetters("a.go", []byte(sample)); len(got) != 2 || !strings.HasPrefix(got[0], "a.go:4:") || !strings.HasPrefix(got[1], "a.go:6:") {
		t.Errorf("found %q", got)
	}
	walkCode(t, func(path string, code []byte) {
		for _, line := range foreignLetters(path, code) {
			t.Errorf("%s\n\tWords of a language belong in web/locales.", line)
		}
	})
}

// TestTextsExist looks for calls of Text with a key that is not in en.json, or
// with other values than that text needs.
func TestTextsExist(t *testing.T) {
	english, calls := locale.Current().BuiltIn(), 0
	walkCode(t, func(path string, code []byte) {
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, code, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 {
				return true
			}
			fun, ok := call.Fun.(*ast.SelectorExpr)
			key, isText := call.Args[0].(*ast.BasicLit)
			if !ok || fun.Sel.Name != "Text" || !isText {
				return true
			}
			calls++
			name, _ := strconv.Unquote(key.Value)
			m := english.Message(name)
			if m == nil {
				t.Errorf("%s: %s is not in en.json", files.Position(call.Pos()), name)
				return true
			}
			var passed []string
			if args, ok := call.Args[1].(*ast.CompositeLit); ok {
				for _, e := range args.Elts {
					arg, _ := strconv.Unquote(e.(*ast.KeyValueExpr).Key.(*ast.BasicLit).Value)
					passed = append(passed, arg)
				}
			}
			slices.Sort(passed)
			if want := slices.Sorted(slices.Values(m.Order)); !slices.Equal(passed, want) {
				t.Errorf("%s: %s needs %q, not %q", files.Position(call.Pos()), name, want, passed)
			}
			return true
		})
	})
	if calls < 15 {
		t.Errorf("found only %d calls", calls)
	}
}
