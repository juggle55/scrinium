package events

import "testing"

func TestHub(t *testing.T) {
	h := NewHub()
	alice, cancel := h.Subscribe(1)
	bob, _ := h.Subscribe(2)

	h.Publish(1, Event{Type: "x"})
	if e := <-alice; e.Type != "x" {
		t.Errorf("got %+v", e)
	}
	if len(bob) != 0 {
		t.Error("bob got alice's event")
	}

	cancel()
	cancel() // twice is fine
	if _, open := <-alice; open {
		t.Error("channel still open after cancel")
	}
	h.Publish(1, Event{Type: "x"}) // nobody listens

	for range bufferSize + 1 { // bob never reads
		h.Publish(2, Event{Type: "y"})
	}
	n := 0
	for range bob {
		n++
	}
	if n != bufferSize {
		t.Errorf("slow reader got %d events before being cut off, want %d", n, bufferSize)
	}

	carol, _ := h.Subscribe(3)
	h.Close()
	if _, open := <-carol; open {
		t.Error("channel still open after Close")
	}
	if late, _ := h.Subscribe(3); late != nil {
		if _, open := <-late; open {
			t.Error("subscription after Close is open")
		}
	}
}

func TestState(t *testing.T) {
	t.Parallel()
	h := NewHub()
	before, others := h.State(1), h.State(2)
	ch, cancel := h.Subscribe(1)
	defer cancel()
	h.Publish(1, Event{Type: "x"})
	after := h.State(1)
	if e := <-ch; after == before || e.State != after {
		t.Errorf("state %q, then %q, and %q with the event", before, after, e.State)
	}
	if got := h.State(2); got != others {
		t.Errorf("the state of someone else went from %q to %q", others, got)
	}
	h.Forget(1)
	if got := h.State(1); got != before {
		t.Errorf("state after Forget = %q, want %q", got, before)
	}
}
