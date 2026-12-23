package server

import (
	"io"
	"net/http"
	"time"
)

// bodyTimeout is how long a request without a session may take to send its
// body, and how long the body of one with a session may pause. A variable for
// the tests.
var bodyTimeout = 30 * time.Second

// limitBodyTime ends requests whose body does not arrive. Otherwise anyone
// could hold connections open without logging in.
func limitBodyTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyTimeout)) //nolint:errcheck // only fails in tests
		}
		next.ServeHTTP(w, r)
	})
}

// patientBody gives a slow upload time as long as something arrives.
type patientBody struct {
	io.ReadCloser
	conn *http.ResponseController
}

func (b patientBody) Read(p []byte) (int, error) {
	b.conn.SetReadDeadline(time.Now().Add(bodyTimeout)) //nolint:errcheck // see limitBodyTime
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		// The answer may take longer. An expired deadline would look as if the
		// browser had gone.
		b.conn.SetReadDeadline(time.Time{}) //nolint:errcheck // see limitBodyTime
	}
	return n, err
}
