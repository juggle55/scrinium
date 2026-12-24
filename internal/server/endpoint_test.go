package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// TestRoutesFit reads the whole table, as the start does.
func TestRoutesFit(t *testing.T) {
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
