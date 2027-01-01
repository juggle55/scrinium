package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// endpoint is a handler as the table of routes has it, with the types that it
// takes and gives. Make one with answers, creates, accepts, does or raw.
//
// What a handler takes is a struct. Its fields say where they come from:
//
//	ID       int64  `path:"id"`               // {id}; what is no number becomes 0, which belongs to nothing
//	TimeZone string `query:"timeZone"`        // ?timeZone=
//	Limit    *int   `query:"limit,omitempty"` // the browser may leave it out
//	Body     searchRequest                    // the body as JSON
type endpoint struct {
	in      reflect.Type
	out     reflect.Type // nil if there is nothing to answer, or if it is raw
	isRaw   bool
	mayStop bool
	maxBody int64
	fields  []field
	wrong   error // what is wrong with in, see route.check
	news    []events.Type
	publish func(ctx context.Context, news []events.Type) // set by mux
	run     func(e endpoint, w http.ResponseWriter, r *http.Request)
}

// defaultMaxBody is enough for requests without long texts, see upTo.
const defaultMaxBody = 16 << 10

// answers is for a handler that returns something.
func answers[In, Out any](handle func(context.Context, In) (Out, error)) endpoint {
	return typed(http.StatusOK, handle)
}

// creates is answers with status 201.
func creates[In, Out any](handle func(context.Context, In) (Out, error)) endpoint {
	return typed(http.StatusCreated, handle)
}

// accepts is answers with status 202, for what happens later.
func accepts[In, Out any](handle func(context.Context, In) (Out, error)) endpoint {
	return typed(http.StatusAccepted, handle)
}

// does is for a handler that has nothing to say if all went well.
func does[In any](handle func(context.Context, In) error) endpoint {
	e := typed(http.StatusNoContent, func(ctx context.Context, in In) (none, error) { return none{}, handle(ctx, in) })
	e.out = nil
	return e
}

func typed[In, Out any](status int, handle func(context.Context, In) (Out, error)) endpoint {
	return newEndpoint[In](endpoint{out: reflect.TypeFor[Out](), run: func(e endpoint, w http.ResponseWriter, r *http.Request) {
		var in In
		if err := e.read(w, r, reflect.ValueOf(&in).Elem()); err != nil {
			fail(w, err)
			return
		}
		out, err := handle(r.Context(), in)
		if e.mayStop && gone(r.Context()) {
			return
		}
		if err == nil && len(e.news) > 0 {
			e.publish(r.Context(), e.news)
		}
		respond(w, status, out, err)
	}})
}

// raw is for a handler that writes its answer itself, because it is not JSON, or
// that reads a form with files.
func raw[In any](handle func(http.ResponseWriter, *http.Request, In)) endpoint {
	return newEndpoint[In](endpoint{isRaw: true, run: func(e endpoint, w http.ResponseWriter, r *http.Request) {
		var in In
		if err := e.read(w, r, reflect.ValueOf(&in).Elem()); err != nil {
			fail(w, err)
			return
		}
		handle(w, r, in)
	}})
}

func newEndpoint[In any](e endpoint) endpoint {
	e.in, e.maxBody = reflect.TypeFor[In](), defaultMaxBody
	e.fields, e.wrong = fieldsOf(e.in)
	return e
}

// upTo allows a larger body.
func (e endpoint) upTo(maxBody int64) endpoint {
	e.maxBody = maxBody
	return e
}

// stoppable is for requests that the browser may end, and then nobody waits for an
// answer: searches when the user types on, and drafts that take too long to store.
func (e endpoint) stoppable() endpoint {
	e.mayStop = true
	return e
}

// announces tells the browsers of the user what has changed, if all went well. It is for handlers that do not do so
// themselves, such as through a sync. Browsers keep what they have until they hear of a change, so each route that
// changes something needs one of both, see TestChangesAreAnnounced.
func (e endpoint) announces(news ...events.Type) endpoint {
	e.news = news
	return e
}

// --- what handlers take ----------------------------------------------------------

type none struct{}

type byID struct {
	ID int64 `path:"id"`
}

type with[T any] struct {
	Body T
}

type byIDWith[T any] struct {
	ID   int64 `path:"id"`
	Body T
}

// partial is a body that may leave out fields. In the browser, it is a Partial<T>.
type partial[T any] struct {
	// Given has nothing in the fields that were left out.
	Given T
	text  json.RawMessage
}

func (p *partial[T]) UnmarshalJSON(text []byte) error {
	p.text = slices.Clone(text)
	return json.Unmarshal(text, &p.Given)
}

// over changes the fields that were given, and keeps the others.
func (p partial[T]) over(v *T) error {
	if json.Unmarshal(p.text, v) != nil {
		return errBadRequest
	}
	return nil
}

// found is for results that are a pointer only because there is none with an error.
// Otherwise, the browser would have to expect null.
func found[T any](v *T, err error) (out T, _ error) {
	if err != nil {
		return out, err
	}
	return *v, nil
}

// --- reading it --------------------------------------------------------------------

type field struct {
	index    []int
	from     origin
	name     string // in the path or the query
	optional bool
}

type origin string

const (
	fromPath  origin = "path"
	fromQuery origin = "query"
	fromBody  origin = "body"
)

// fieldsOf finds out where the fields of an input come from.
func fieldsOf(in reflect.Type) ([]field, error) {
	if in.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%s is no struct", in)
	}
	var fields []field
	for _, f := range reflect.VisibleFields(in) {
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			continue // its fields are in the list, too
		}
		path, inPath := f.Tag.Lookup(string(fromPath))
		query, inQuery := f.Tag.Lookup(string(fromQuery))
		out := field{index: f.Index}
		readable := false
		switch {
		case !f.IsExported() || f.Anonymous || inPath && inQuery:
		case inPath:
			out.from, out.name = fromPath, path
			readable = f.Type == reflect.TypeFor[int64]() || f.Type.Kind() == reflect.String
		case inQuery:
			name, options, _ := strings.Cut(query, ",")
			out.from, out.name, out.optional = fromQuery, name, options == "omitempty"
			switch f.Type {
			case reflect.TypeFor[string](), reflect.TypeFor[bool]():
				readable = true
			case reflect.TypeFor[int64]():
				readable = !out.optional
			case reflect.TypeFor[*int]():
				readable = out.optional
			}
		case f.Name == "Body":
			out.from, readable = fromBody, true
		}
		if !readable {
			return nil, fmt.Errorf("%s.%s can come neither from the path nor from the query nor from the body", in, f.Name)
		}
		if slices.ContainsFunc(fields, func(o field) bool { return o.from == out.from && o.name == out.name }) {
			return nil, fmt.Errorf("%s has %q twice", in, out.name)
		}
		fields = append(fields, out)
	}
	return fields, nil
}

// read fills in what a handler takes.
func (e endpoint) read(w http.ResponseWriter, r *http.Request, in reflect.Value) error {
	query := r.URL.Query()
	for _, f := range e.fields {
		v := in.FieldByIndex(f.index)
		var err error
		switch f.from {
		case fromPath:
			readPath(v, r.PathValue(f.name))
		case fromQuery:
			err = f.readQuery(v, query.Get(f.name))
		case fromBody:
			err = readJSON(w, r, v.Addr().Interface(), e.maxBody)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func readPath(v reflect.Value, text string) {
	if v.Kind() == reflect.String {
		v.SetString(text)
		return
	}
	if id, err := strconv.ParseInt(text, 10, 64); err == nil {
		v.SetInt(id)
	}
}

func (f field) readQuery(v reflect.Value, text string) error {
	switch v.Kind() {
	case reflect.String:
		v.SetString(text)
	case reflect.Bool:
		v.SetBool(text == "1")
	case reflect.Int64:
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return invalid.New(phrase.Untranslated(f.name + " must be a number"))
		}
		v.SetInt(n)
	default: // *int
		if text == "" {
			return nil
		}
		n, err := strconv.Atoi(text)
		if err != nil {
			return errBadRequest
		}
		v.Set(reflect.ValueOf(&n))
	}
	return nil
}

// --- the request itself ------------------------------------------------------------

type exchangeKey struct{}

type exchange struct {
	w http.ResponseWriter
	r *http.Request
}

// withExchange keeps the request for the few handlers that need more of it than
// their input: cookies, the host, the address of the browser. See setCookie, too.
func withExchange(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), exchangeKey{}, exchange{w, r})))
	})
}

// requestOf returns the request that is being answered, but for its body.
func requestOf(ctx context.Context) *http.Request { return ctx.Value(exchangeKey{}).(exchange).r }

// --- routes ------------------------------------------------------------------------

// caller says who may call a route.
type caller int

const (
	users          caller = iota // needs a session
	administrators               // needs one of an administrator, see route.caller
	anyone                       // needs none
)

// adminPath is where the routes for administrators are.
const adminPath = "/api/v1/admin/"

// route is an entry in the table, see routes.
type route struct {
	pattern string // as for http.ServeMux
	who     caller
	endpoint
}

// caller says who may call the route. Under adminPath it is administrators, whatever
// the table says, so that a mistake there opens nothing.
func (rt route) caller() caller {
	if _, path, _ := strings.Cut(rt.pattern, "/"); strings.HasPrefix("/"+path, adminPath) {
		return administrators
	}
	return rt.who
}

var pathParameter = regexp.MustCompile(`\{(\w+)(?:\.\.\.)?\}`)

// check finds mistakes that would otherwise look like an empty parameter.
func (rt route) check() error {
	if rt.wrong != nil {
		return fmt.Errorf("%s: %w", rt.pattern, rt.wrong)
	}
	var inPath []string
	for _, m := range pathParameter.FindAllStringSubmatch(rt.pattern, -1) {
		inPath = append(inPath, m[1])
		if !slices.ContainsFunc(rt.fields, func(f field) bool { return f.from == fromPath && f.name == m[1] }) {
			return fmt.Errorf("%s: %s has no field for {%s}", rt.pattern, rt.in, m[1])
		}
	}
	for _, f := range rt.fields {
		switch {
		case f.from == fromPath && !slices.Contains(inPath, f.name):
			return fmt.Errorf("%s: there is no {%s} for the field of %s", rt.pattern, f.name, rt.in)
		case f.from == fromBody && strings.HasPrefix(rt.pattern, "GET "):
			return fmt.Errorf("%s: a GET request has no body for %s", rt.pattern, rt.in)
		}
	}
	return nil
}

func (rt route) ServeHTTP(w http.ResponseWriter, r *http.Request) { rt.run(rt.endpoint, w, r) }
