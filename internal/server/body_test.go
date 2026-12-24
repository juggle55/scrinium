package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/events"
)

func TestSlowBodies(t *testing.T) {
	old := bodyTimeout
	bodyTimeout = 300 * time.Millisecond
	s := newAccountServer(t, testBox(t))
	srv := httptest.NewServer(s.h)
	t.Cleanup(func() { srv.Close(); bodyTimeout = old })

	// request announces 40 bytes, sends one, and returns how long the server
	// keeps the connection.
	request := func(path string, who *http.Cookie) time.Duration {
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		cookie := ""
		if who != nil {
			cookie = fmt.Sprintf("Cookie: %s=%s\r\n", who.Name, who.Value)
		}
		start := time.Now()
		fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: x\r\nOrigin: http://x\r\n%sContent-Length: 40\r\n\r\n{", path, cookie)
		conn.SetReadDeadline(time.Now().Add(10 * time.Second)) //nolint:errcheck
		in := bufio.NewReader(conn)
		if res, err := http.ReadResponse(in, nil); err == nil {
			io.Copy(io.Discard, res.Body) //nolint:errcheck
		}
		in.ReadByte() //nolint:errcheck // until the server hangs up
		return time.Since(start)
	}

	for _, path := range []string{"/api/v1/auth/login", "/api/v1/search", "/nothing"} {
		if took := request(path, nil); took > 5*time.Second {
			t.Errorf("%s: a stuck body held the connection for %v", path, took)
		}
	}
	if took := request("/api/v1/search", s.alice); took > 5*time.Second {
		t.Errorf("with a session: a stuck body held the connection for %v", took)
	}
}

func TestSlowUploadsAndStreamsGoOn(t *testing.T) {
	old := bodyTimeout
	bodyTimeout = 300 * time.Millisecond
	s := newAccountServer(t, testBox(t))
	srv := httptest.NewServer(s.h)
	t.Cleanup(func() { srv.Close(); bodyTimeout = old })

	send := func(method, path string, body io.Reader) *http.Response {
		req, err := http.NewRequest(method, srv.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", srv.URL)
		req.AddCookie(s.alice)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}

	// Slower than the limit altogether, but never silent for that long.
	r, w := io.Pipe()
	go func() {
		for _, piece := range strings.SplitAfter(`{"markSeenOnOpen": false }`, " ") {
			io.WriteString(w, piece) //nolint:errcheck
			time.Sleep(200 * time.Millisecond)
		}
		w.Close()
	}()
	if res := send("PATCH", "/api/v1/preferences", r); res.StatusCode != 200 {
		t.Errorf("slow body: status %d", res.StatusCode)
	}

	// The event stream has no body and outlives the limit.
	in := bufio.NewReader(send("GET", "/api/v1/events", nil).Body)
	in.ReadString('\n') //nolint:errcheck
	in.ReadString('\n') //nolint:errcheck
	time.Sleep(2 * bodyTimeout)
	s.opts.Events.Publish(1, events.Event{Type: events.TypeCalendarStatus})
	if line, err := in.ReadString('\n'); err != nil || !strings.HasPrefix(line, "event:") {
		t.Errorf("event stream: %q, %v", line, err)
	}
}
