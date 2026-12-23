package mailsync

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

func TestListUIDs(t *testing.T) {
	for _, test := range []struct {
		set  imap.NumSet
		want string
	}{
		{nil, "[] <nil>"},
		{imap.UIDSet{}, "[] <nil>"},
		{imap.UIDSet{{Start: 2, Stop: 4}, {Start: 9, Stop: 9}}, "[2 3 4 9] <nil>"},
		{imap.UIDSet{{Start: 1<<32 - 1, Stop: 1<<32 - 1}}, "[4294967295] <nil>"},
		{imap.UIDSet{{Start: 1, Stop: 1<<32 - 1}}, "[] " + errInvalidUIDs.Error()},
		{imap.UIDSet{{Start: 0, Stop: 0}}, "[] " + errInvalidUIDs.Error()},
		{imap.UIDSet{{Start: 5, Stop: 0}}, "[] " + errInvalidUIDs.Error()},
		{imap.SeqSet{{Start: 1, Stop: 1}}, "[] " + errInvalidUIDs.Error()},
	} {
		uids, err := listUIDs(test.set)
		if got := fmt.Sprint(uids, " ", err); got != test.want {
			t.Errorf("%v: %s, want %s", test.set, got, test.want)
		}
	}
	huge := imap.UIDSet{{Start: 1, Stop: 1<<32 - 1}}
	if got := destUIDs(huge, huge, imap.UIDSetNum(1)); got != nil {
		t.Errorf("destUIDs = %v", got)
	}
}

// One bad answer must neither end the program nor change what is cached.
func TestBadSearchAnswer(t *testing.T) {
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.deliver("INBOX", "two", "")
	e.start(password)
	e.eventuallyList("INBOX", "two* one*")
	e.eventuallyState(Idle)

	bad := "* SEARCH 0"
	e.badSearch.Store(&bad)
	other := e.client("INBOX")
	e.must(other.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	e.must(other.Expunge().Close())
	e.eventuallyState(Retrying)
	if s := e.manager.Status(e.account.ID); !strings.Contains(s.LastError.String(), "cannot handle") {
		t.Errorf("status = %+v", s)
	}
	if got := e.list("INBOX"); got != "two* one*" {
		t.Errorf("cached: %s", got)
	}
	for _, r := range e.act(Request{Action: Seen, IDs: e.ids("two")}) {
		if r.Err == nil {
			t.Error("the action succeeded")
		}
	}

	e.badSearch.Store(nil)
	e.eventuallyList("INBOX", "two*")
	e.eventuallyState(Idle)
}

func TestPanicStopsOnlyTheSession(t *testing.T) {
	e := newEnv(t)
	statuses := make(chan Status, 10)
	w := &worker{ // without a cache
		server:  connect.Server{Host: "127.0.0.1", Port: e.addr.Port, Security: connect.None, Username: username, Password: password},
		opts:    Options{MinBackoff: time.Hour},
		log:     slog.Default(),
		publish: func(int64, events.Event) {},
		report:  func(_ int64, s Status) { statuses <- s },
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); w.run(ctx) }()
	<-statuses
	select {
	case s := <-statuses:
		if s.State != Retrying || s.LastError == nil {
			t.Errorf("status = %+v", s)
		}
	case <-time.After(10 * time.Second):
		t.Error("the worker does not go on")
	}
	cancel()
	<-done
}
