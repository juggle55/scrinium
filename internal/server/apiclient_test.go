package server

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestAPIClient keeps the functions with which the frontend calls the API the same
// as the table of routes.
func TestAPIClient(t *testing.T) {
	code, err := apiClient(newServer(Options{}).routes())
	if err != nil {
		t.Fatal(err)
	}
	compareGenerated(t, "apiClient.ts", code)
}

// handlers has the name and the comment of the handler of each route, which only
// the code knows.
type handler struct{ name, doc string }

func handlers() (map[string]handler, error) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		return nil, err
	}
	names, docs := map[string]string{}, map[string]string{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		for _, d := range file.Decls {
			if d, ok := d.(*ast.FuncDecl); ok {
				docs[d.Name.Name] = plain(d.Doc)
			}
		}
		if path != "routes.go" {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			// {"GET /healthz", anyone, raw(s.healthz)}
			entry, ok := n.(*ast.CompositeLit)
			if !ok || len(entry.Elts) != 3 {
				return true
			}
			pattern, ok := entry.Elts[0].(*ast.BasicLit)
			if !ok {
				return true
			}
			route, _ := strconv.Unquote(pattern.Value)
			ast.Inspect(entry.Elts[2], func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					// The innermost call has the handler, those around it are upTo and the like.
					if _, ok := call.Fun.(*ast.Ident); ok && len(call.Args) == 1 {
						switch f := call.Args[0].(type) {
						case *ast.SelectorExpr:
							names[route] = f.Sel.Name
						case *ast.Ident:
							names[route] = f.Name
						}
					}
				}
				return true
			})
			return true
		})
	}
	out := map[string]handler{}
	for route, name := range names {
		out[route] = handler{name, docs[name]}
	}
	return out, nil
}

// apiClient writes a function for each route, named like its handler. Those of raw
// routes return the address.
func apiClient(routes []route) (string, error) {
	handlers, err := handlers()
	if err != nil {
		return "", err
	}
	g := generator{names: map[reflect.Type]string{}, sources: map[string]map[string]source{}}
	for _, a := range apiTypes {
		g.names[reflect.TypeOf(a.value)] = a.name
	}
	var types []string // that are used
	typeName := func(t reflect.Type) string {
		name := g.name(t)
		types = append(types, regexp.MustCompile(`[A-Z]\w*`).FindAllString(name, -1)...)
		return name
	}

	functions := ""
	for _, rt := range routes {
		method, path, ok := strings.Cut(rt.pattern, " ")
		if !ok {
			continue // not a route, but what answers if there is none
		}
		h, ok := handlers[rt.pattern]
		if !ok {
			g.errorf("%s: cannot find its handler in routes.go", rt.pattern)
			continue
		}
		path = strings.TrimSuffix(path, "{$}")
		var params, inQuery []string
		body, queryOptional := "", true
		for _, f := range rt.fields {
			v := rt.in.FieldByIndex(f.index)
			switch f.from {
			case fromPath:
				params = append(params, f.name+": "+typeName(v.Type))
				value := "${" + f.name + "}"
				if v.Type.Kind() == reflect.String {
					value = "${encodeURIComponent(" + f.name + ")}"
				}
				path = strings.Replace(path, "{"+f.name+"}", value, 1)
			case fromQuery:
				kind := v.Type
				if kind.Kind() == reflect.Pointer {
					kind = kind.Elem()
				}
				optional := ""
				if f.optional {
					optional = "?"
				} else {
					queryOptional = false
				}
				inQuery = append(inQuery, f.name+optional+": "+g.name(kind))
			case fromBody:
				if v.Type.Kind() == reflect.Struct && strings.HasPrefix(v.Type.Name(), "partial[") {
					given, _ := v.Type.FieldByName("Given")
					body = "Partial<" + typeName(given.Type) + ">"
				} else {
					body = typeName(v.Type)
				}
			}
		}
		address := strconv.Quote(path)
		if strings.Contains(path, "${") {
			address = "`" + path + "`"
		}
		if body != "" && !rt.isRaw {
			params = append(params, "body: "+body)
		}
		if len(inQuery) > 0 {
			query := "query: { " + strings.Join(inQuery, "; ") + " }"
			if queryOptional {
				query += " = {}"
			}
			params = append(params, query)
			address = "withQuery(" + address + ", query)"
		}
		if rt.isRaw {
			functions += "\n" + jsDoc("", h.doc) + fmt.Sprintf("export const %sUrl = (%s) => %s;\n", h.name, strings.Join(params, ", "), address)
			continue
		}
		args := []string{strconv.Quote(method), address}
		switch {
		case body != "":
			args = append(args, "body")
		case rt.mayStop:
			args = append(args, "undefined")
		}
		if rt.mayStop {
			params, args = append(params, "signal?: AbortSignal"), append(args, "signal")
		}
		answer := "void"
		if rt.out != nil {
			answer = typeName(rt.out)
		}
		functions += "\n" + jsDoc("", h.doc) + fmt.Sprintf("export const %s = (%s) =>\n  request<%s>(%s);\n", h.name, strings.Join(params, ", "), answer, strings.Join(args, ", "))
	}
	if len(g.errors) > 0 {
		return "", fmt.Errorf("%s", strings.Join(g.errors, "\n"))
	}
	slices.Sort(types)
	return generatedNote + `
// One function for each route, named like its handler in internal/server. Where the
// answer is not JSON, it returns the address.

import { request, withQuery } from "./api.ts";
import type {
  ` + strings.Join(slices.Compact(types), ",\n  ") + `,
} from "./apiTypes.ts";
` + functions, nil
}

// TestNoPathsByHand makes sure that the frontend calls the API only through
// apiClient.ts. The tests there may have paths.
func TestNoPathsByHand(t *testing.T) {
	t.Parallel()
	root := os.DirFS("../../web/src")
	files := 0
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == "apiClient.ts" || path == "api.ts" || strings.HasSuffix(path, ".test.ts") ||
			path == "dev/fakeApi.ts" { // it plays the server
			return err
		}
		if filepath.Ext(path) != ".ts" && filepath.Ext(path) != ".tsx" {
			return nil
		}
		text, err := fs.ReadFile(root, path)
		files++
		for i, line := range strings.Split(string(text), "\n") {
			if strings.Contains(line, "/api/v1") {
				t.Errorf("web/src/%s:%d has a path of the API. Use the function in apiClient.ts", path, i+1)
			}
		}
		return err
	})
	if err != nil || files < 50 {
		t.Errorf("read %d files: %v", files, err)
	}
}
