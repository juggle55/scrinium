package events

// page is a window of a user, with a name it has given itself.
type page struct {
	userID int64
	name   string
}

type pageState struct {
	streams int // more than one for a moment, when it connects again
	visible bool
}

// OpenPage remembers a window as long as its stream is open.
func (h *Hub) OpenPage(userID int64, name string) (closed func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := page{userID, name}
	if h.pages[p] == nil {
		h.pages[p] = &pageState{}
	}
	h.pages[p].streams++
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.pages[p].streams--; h.pages[p].streams == 0 {
			delete(h.pages, p)
		}
	}
}

// SetVisible records whether the user can see a window. Without an open stream
// it does nothing.
func (h *Hub) SetVisible(userID int64, name string, visible bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p := h.pages[page{userID, name}]; p != nil {
		p.visible = visible
	}
}

// Visible tells whether a user has Scrinium in front of them somewhere.
func (h *Hub) Visible(userID int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for p, state := range h.pages {
		if p.userID == userID && state.visible {
			return true
		}
	}
	return false
}
