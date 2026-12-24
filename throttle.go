package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	minGap = 10 * time.Minute // between any two downloads
	maxGap = 6 * time.Hour    // the longest wait after repeated failures

	maxSmall = 20 // small requests in one day
)

// throttle limits how often the school's site is contacted. It lives in a file, so restarting the program or
// switching semester does not get around it.
type throttle struct {
	path     string
	Until    time.Time `json:"until"`
	Failures int       `json:"failures"`
	Day      string    `json:"day,omitempty"`   // that Small is for
	Small    int       `json:"small,omitempty"` // small requests sent on that day
}

func loadThrottle(dir string) *throttle {
	t := &throttle{path: filepath.Join(dir, "throttle.json")}
	if b, err := os.ReadFile(t.path); err == nil {
		// An unreadable file counts as no history.
		_ = json.Unmarshal(b, t)
	}
	return t
}

// tooSoon says when the next download is allowed.
type tooSoon struct{ until time.Time }

func (e *tooSoon) Error() string {
	return "waiting until " + e.until.Local().Format("15:04") + " before contacting the school's site again"
}

// run calls download if enough time has passed, and records the outcome.
func (t *throttle) run(download func() (*Catalog, error)) (*Catalog, error) {
	now := time.Now()
	// A wait longer than the maximum can only come from a clock that was wrong.
	if now.Before(t.Until) && t.Until.Sub(now) <= maxGap {
		return nil, &tooSoon{t.Until}
	}
	// Reserve the time first, so that a crash halfway through still counts.
	t.Until = now.Add(minGap)
	if err := t.save(); err != nil {
		return nil, fmt.Errorf("cannot keep track of downloads: %w", err)
	}
	c, err := download()
	if err != nil {
		t.Failures++
		t.Until = time.Now().Add(backoff(t.Failures, err))
	} else {
		t.Failures = 0
		t.Until = time.Now().Add(minGap)
	}
	return c, errors.Join(err, t.save())
}

// small runs one small request. It need not wait for the next download, but it does wait after a failure, and only
// so many are sent in a day.
func (t *throttle) small(request func() error) error {
	now := time.Now()
	if t.Failures > 0 && now.Before(t.Until) && t.Until.Sub(now) <= maxGap {
		return &tooSoon{t.Until}
	}
	if day := now.Format(time.DateOnly); day != t.Day {
		t.Day, t.Small = day, 0
	}
	if t.Small >= maxSmall {
		y, m, d := now.Date()
		return &tooSoon{time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())}
	}
	t.Small++
	if err := t.save(); err != nil {
		return fmt.Errorf("cannot keep track of requests: %w", err)
	}
	err := request()
	if err != nil {
		t.Failures++
		t.Until = time.Now().Add(backoff(t.Failures, err))
	} else {
		t.Failures = 0
	}
	return errors.Join(err, t.save())
}

// backoff doubles the wait with each failure in a row. A longer wait asked for by the site wins, up to maxGap.
func backoff(failures int, err error) time.Duration {
	wait := minGap
	for range failures - 1 {
		wait = min(wait*2, maxGap)
	}
	var r *refusal
	if errors.As(err, &r) {
		wait = max(wait, r.wait)
	}
	return min(wait, maxGap)
}

func (t *throttle) save() error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return replaceFile(t.path, b)
}

// replaceFile writes a file in one step, so that a failed run never leaves half of one.
func replaceFile(path string, data []byte) error {
	draft, err := os.CreateTemp(filepath.Dir(path), ".draft-*")
	if err != nil {
		return err
	}
	defer os.Remove(draft.Name()) // fails harmlessly once renamed
	_, err = draft.Write(data)
	if err = errors.Join(err, draft.Chmod(0o644), draft.Close()); err != nil {
		return err
	}
	return os.Rename(draft.Name(), path)
}
