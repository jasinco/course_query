package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// listen opens the events of a planner and returns a function that waits for the next one.
func listen(t *testing.T, s *store, beat time.Duration) func() map[string]any {
	t.Helper()
	old := heartbeat
	heartbeat = beat
	server := httptest.NewServer(s.handler())
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(func() { stop(); server.Close(); heartbeat = old })
	r, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/events", nil)
	answer, err := server.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { answer.Body.Close() })
	if kind := answer.Header.Get("Content-Type"); kind != "text/event-stream" {
		t.Fatalf("Content-Type %q", kind)
	}
	lines := bufio.NewScanner(answer.Body)
	return func() map[string]any {
		t.Helper()
		for lines.Scan() {
			if text, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				var event map[string]any
				if err := json.Unmarshal([]byte(text), &event); err != nil {
					t.Fatal(err)
				}
				return event
			}
		}
		t.Fatalf("no event: %v", lines.Err())
		return nil
	}
}

func TestEventsTellOfEveryChange(t *testing.T) {
	s := testStore(t)
	next := listen(t, s, time.Hour) // so that nothing here comes from a heartbeat
	_, status := request(s, "GET", "/api/status", "")
	if first := next(); first["semester"] != "1152" || len(first) != len(status) {
		t.Errorf("first event %v, status %v", first, status)
	}
	for _, step := range []struct{ path, body, field string }{
		{"/api/plan", `{"semester":"1152","rev":0,"courses":["CS1000301"],"wishes":[]}`, "planRev"},
		{"/api/comments/CS1000301", `{"text":"x"}`, "commentsRev"},
		{"/api/stars/CS1000301", `{"starred":true}`, "starsRev"},
	} {
		if code, answer := request(s, "PUT", step.path, step.body); code != 200 {
			t.Fatal(code, answer)
		}
		if now := next(); now[step.field] != 1.0 {
			t.Errorf("%s: event %v", step.path, now)
		}
	}
}

func TestEventsKeepComing(t *testing.T) {
	s := testStore(t)
	next := listen(t, s, 10*time.Millisecond)
	next()
	next()
	// Written by hand, so nothing rings.
	if err := os.WriteFile(s.plans.starsPath("1152"), []byte(`{"rev":9,"stars":["CS1000301"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for next()["starsRev"] != 9.0 {
	}
	if err := os.WriteFile(s.plans.starsPath("1152"), []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	for next()["error"] == nil {
	}
}

func TestNewsWithoutListeners(t *testing.T) {
	var n news
	n.ring()
	first, second := n.wait(), n.wait()
	n.ring()
	<-first
	<-second
	select {
	case <-n.wait():
		t.Error("an old ring counts for a new wait")
	default:
	}
}
