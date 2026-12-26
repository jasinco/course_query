package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// heartbeat is how often an open page hears from the planner while nothing changes. The page takes a longer silence
// as a planner that has stopped answering: SILENCE in server.ts must stay well above this.
var heartbeat = 5 * time.Second

// news wakes everyone who waits for a change. Its zero value is ready for use.
type news struct {
	mu   sync.Mutex
	next chan struct{}
}

// wait returns a channel that is closed at the next ring.
func (n *news) wait() <-chan struct{} {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.next == nil {
		n.next = make(chan struct{})
	}
	return n.next
}

func (n *news) ring() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.next != nil {
		close(n.next)
		n.next = nil
	}
}

// getEvents keeps the connection open and sends the status at once, after every change, and with every heartbeat.
// The heartbeat also finds what someone changed in the files.
func (s *store) getEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	out, beat := http.NewResponseController(w), time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		// Before the status is read, so that a change in between is not missed.
		changed := s.plans.changed.wait()
		var body any
		body, err := s.status()
		if err != nil {
			body = map[string]string{"error": err.Error()}
		}
		b, err := json.Marshal(body)
		if err != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil || out.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-beat.C:
		}
	}
}
