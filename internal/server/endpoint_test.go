package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// TestRoutesFit reads the whole table, as the start does.
func TestRoutesFit(t *testing.T) {
	t.Parallel()
	for _, rt := range newServer(Options{}).routes() {
		if err := rt.check(); err != nil {
			t.Error(err)
		}
	}
}

type (
	unnamedField struct{ ID int64 }
	hiddenField  struct {
		id int64 `path:"id"` //nolint:unused // that is what is wrong
	}
	twoPlaces struct {
		ID int64 `path:"id" query:"id"`
	}
	sameName struct {
		ID, Other int64 `path:"id"`
	}
	idAsBool struct {
		ID bool `path:"id"`
	}
	idAndPage struct {
		byID
		Page string `query:"page"`
	}
	numberOrNone struct {
		Limit int64 `query:"limit,omitempty"` // 0 would be both
	}
)

func takes[In any]() endpoint { return does(func(context.Context, In) error { return nil }) }

// TestWrongParameters is about mistakes that would only show as an empty string.
func TestWrongParameters(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		pattern string
		endpoint
		want string // part of the error, or empty if it is right
	}{
		{"GET /x", takes[none](), ""},
		{"GET /x/{id}", takes[byID](), ""},
		{"GET /x/{id}", takes[idAndPage](), ""},
		{"GET /x/{$}", takes[none](), ""},
		{"PUT /x/{id}", takes[byIDWith[passkeyName]](), ""},
		{"PATCH /x", takes[with[partial[passkeyName]]](), ""},

		{"GET /x/{id}", takes[none](), "no field for {id}"},
		{"GET /x/{Id}", takes[byID](), "no field for {Id}"},
		{"GET /x/{id}/{part}", takes[byID](), "no field for {part}"},
		{"GET /x/{rest...}", takes[none](), "no field for {rest}"},
		{"GET /x", takes[byID](), "no {id} for the field"},
		{"GET /x/{id}", raw(func(http.ResponseWriter, *http.Request, none) {}), "no field for {id}"},
		{"GET /x/{id}", takes[unnamedField](), "ID can come neither"},
		{"GET /x/{id}", takes[hiddenField](), "id can come neither"},
		{"GET /x/{id}", takes[twoPlaces](), "ID can come neither"},
		{"GET /x/{id}", takes[idAsBool](), "ID can come neither"},
		{"GET /x/{id}", takes[sameName](), `"id" twice`},
		{"GET /x", takes[numberOrNone](), "Limit can come neither"},
		{"GET /x", takes[string](), "no struct"},
		{"GET /x", takes[with[passkeyName]](), "has no body"},
	} {
		err := route{tt.pattern, anyone, tt.endpoint}.check()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), tt.pattern)) {
			t.Errorf("%s with %s: %v, want %q", tt.pattern, tt.in, err, tt.want)
		}
	}
}

// TestInput reads everything that a handler can take.
func TestInput(t *testing.T) {
	t.Parallel()
	type input struct {
		ID      int64  `path:"id"`
		Part    string `path:"part"`
		Mailbox int64  `query:"mailbox"`
		Before  string `query:"before,omitempty"`
		Grouped bool   `query:"grouped,omitempty"`
		Limit   *int   `query:"limit,omitempty"`
		Body    passkeyName
	}
	var got *input
	rt := route{"POST /x/{id}/{part}", anyone, does(func(_ context.Context, in input) error {
		got = &in
		return nil
	}).upTo(50)}
	if err := rt.check(); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(rt.pattern, rt)
	five := 5
	for _, tt := range []struct {
		target, body string
		want         *input // nil if the request is wrong
	}{
		{"/x/7/a%2Fb?mailbox=3&before=a+b&grouped=1&limit=5", `{"name":"n"}`,
			&input{ID: 7, Part: "a/b", Mailbox: 3, Before: "a b", Grouped: true, Limit: &five, Body: passkeyName{"n"}}},
		// What is no id belongs to nothing, and is not found later.
		{"/x/seven/b?mailbox=3&grouped=true", `{}`, &input{Part: "b", Mailbox: 3}},
		{"/x/7/b", `{}`, nil},
		{"/x/7/b?mailbox=x", `{}`, nil},
		{"/x/7/b?mailbox=3&limit=x", `{}`, nil},
		{"/x/7/b?mailbox=3", `{`, nil},
		{"/x/7/b?mailbox=3", `{"name":"` + strings.Repeat("n", 50) + `"}`, nil},
	} {
		got = nil
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", tt.target, strings.NewReader(tt.body)))
		if !reflect.DeepEqual(got, tt.want) || rec.Code != map[bool]int{true: 204, false: 400}[tt.want != nil] {
			t.Errorf("%s %s: %d %s, got %+v, want %+v", tt.target, tt.body, rec.Code, rec.Body, got, tt.want)
		}
	}
}

func TestPartial(t *testing.T) {
	t.Parallel()
	stored := loginRequest{Name: "alice", Password: "old"}
	var p partial[loginRequest]
	if err := json.Unmarshal([]byte(`{"password":"new"}`), &p); err != nil || p.Given != (loginRequest{Password: "new"}) {
		t.Errorf("given: %+v, %v", p.Given, err)
	}
	if err := p.over(&stored); err != nil || stored != (loginRequest{"alice", "new"}) {
		t.Errorf("over: %+v, %v", stored, err)
	}
	if err := json.Unmarshal([]byte(`{"password":1}`), &p); err == nil {
		t.Error("a wrong type is taken")
	}
}

// TestWrongRouteStopsTheStart is the same as TestWrongParameters for the whole server.
func TestWrongRouteStopsTheStart(t *testing.T) {
	t.Parallel()
	defer func() {
		if message := fmt.Sprint(recover()); !strings.Contains(message, "GET /x/{Id}: server.byID has no field for {Id}") {
			t.Errorf("it starts, or says %q", message)
		}
	}()
	s := newServer(Options{})
	s.mux(append(s.routes(), route{"GET /x/{Id}", users, takes[byID]()}))
}

// TestOnlyTheTableRegisters makes sure that no route goes past the table, and that
// each entry gets its requests.
func TestOnlyTheTableRegisters(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		code, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range regexp.MustCompile(`\.Handle(Func)?\(.*`).FindAllString(string(code), -1) {
			found = append(found, path+": "+call)
		}
	}
	if len(found) != 1 {
		t.Errorf("routes are registered in several places:\n%s", strings.Join(found, "\n"))
	}
	s := newServer(Options{})
	mux := s.mux(s.routes())
	for _, rt := range s.routes() {
		method, path, ok := strings.Cut(rt.pattern, " ")
		if !ok {
			method, path = "GET", rt.pattern+"nothing"
		}
		path = pathParameter.ReplaceAllString(strings.TrimSuffix(path, "{$}"), "1")
		if _, got := mux.Handler(httptest.NewRequest(method, path, nil)); got != rt.pattern {
			t.Errorf("%s %s goes to %q, not to %q", method, path, got, rt.pattern)
		}
	}
}

// TestCallers asks each route without a session, and from the page of someone else.
func TestCallers(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, Options{})
	cookie := loginCookie(t, h)
	open := map[string]bool{}
	for _, rt := range newServer(Options{}).routes() {
		method, path, ok := strings.Cut(rt.pattern, " ")
		if !ok {
			continue
		}
		path = pathParameter.ReplaceAllString(strings.TrimSuffix(path, "{$}"), "1")
		if rt.who != rt.caller() {
			t.Errorf("%s: the table does not say that it is for administrators", rt.pattern)
		}
		if rt.caller() == anyone {
			open[rt.pattern] = true
		} else if rec := do(h, method, path, "", nil); rec.Code != 401 {
			t.Errorf("%s without a session: %d", rt.pattern, rec.Code)
		}
		if method != "GET" {
			r := httptest.NewRequest(method, path, nil)
			r.Header.Set("Origin", "https://evil.example")
			r.AddCookie(cookie)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != 403 || !strings.Contains(rec.Body.String(), `"wrongOrigin"`) {
				t.Errorf("%s from another page: %d %s", rt.pattern, rec.Code, rec.Body)
			}
		}
	}
	// Anything new here has to be meant.
	for _, pattern := range []string{
		"GET /healthz", "GET /locales/{$}", "GET /locales/{file}", "GET /api/v1/oauth/callback",
		"POST /api/v1/auth/login", "POST /api/v1/auth/login/code", "POST /api/v1/auth/passkey", "POST /api/v1/auth/passkey/options",
		"POST /api/v1/invite", "POST /api/v1/invite/name", "POST /api/v1/setup",
	} {
		if !open[pattern] {
			t.Errorf("%s needs a session", pattern)
		}
		delete(open, pattern)
	}
	for pattern := range open {
		t.Errorf("%s needs no session", pattern)
	}
}
