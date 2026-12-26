package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOnlyOneHoldsTheLock(t *testing.T) {
	dir := t.TempDir()
	first, err := lockFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(notePort(first, 18765), notePort(first, 8766)); err != nil {
		t.Fatal(err)
	}
	if second, err := lockFiles(dir); !errors.Is(err, errLocked) || second != nil {
		t.Errorf("a second lock: %v", err)
	}
	// The one that was refused must not have changed or released it.
	if b, err := os.ReadFile(lockPath(dir)); err != nil || string(b) != "8766\n" {
		t.Errorf("the lock has %q, %v", b, err)
	}
	if _, err := lockFiles(dir); !errors.Is(err, errLocked) {
		t.Errorf("a third lock: %v", err)
	}
	first.Close()
	again, err := lockFiles(dir)
	if err != nil {
		t.Fatalf("not free after it was closed: %v", err)
	}
	again.Close()
}

func TestAloneWhileAnotherIsSilent(t *testing.T) {
	said := logged(t)
	defer func(usual time.Duration) { patience = usual }(patience)
	patience = 100 * time.Millisecond
	dir := t.TempDir()
	first, err := lockFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	// It has a port, but does not answer yet, as during the first download. Another free port is no way out.
	busy, _ := taken(t)
	if err := notePort(first, busy); err != nil {
		t.Fatal(err)
	}
	if lock, _, now, err := alone(dir, []int{free(t)}, nil); err == nil || lock != nil || now != nil {
		t.Errorf("nobody to ask: %v, %v, %v", lock, now, err)
	}
	if lock, _, now, err := alone(dir, []int{free(t)}, typing("\n\n")); !errors.Is(err, errLocked) || lock != nil || now != nil {
		t.Errorf("at the end of the input: %v, %v, %v", lock, now, err)
	}
	if n := strings.Count(said.String(), "already running"); n != 3 {
		t.Errorf("explained %d times, want 3:\n%s", n, said)
	}
}

// Two starts at almost the same time: the second must not complain that the first is silent.
func TestAloneWaitsForOneThatIsStarting(t *testing.T) {
	s := testStore(t)
	first, err := lockFiles(s.plans.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	go func() {
		time.Sleep(200 * time.Millisecond)
		if err := notePort(first, serving(t, s.handler())); err != nil {
			t.Error(err)
		}
	}()
	if lock, port, now, err := alone(s.plans.dir, []int{free(t)}, nil); err != nil || lock != nil || now == nil {
		t.Errorf("%v, port %d, %v, %v", lock, port, now, err)
	}
}

func TestAloneFindsThePlanner(t *testing.T) {
	s := testStore(t)
	x := newTerminal(t, s.handler())
	first, err := lockFiles(s.plans.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := notePort(first, x.port); err != nil {
		t.Fatal(err)
	}
	check := func(name string, candidates ...int) {
		t.Helper()
		if lock, port, now, err := alone(s.plans.dir, candidates, nil); err != nil || lock != nil || now == nil || port != x.port {
			t.Errorf("%s: %v, port %d, %v, %v", name, lock, port, now, err)
		}
	}
	check("by the port in the lock", free(t))
	first.Close()
	os.Remove(lockPath(s.plans.dir))
	check("without a lock, as an older version", x.port)

	// Someone else's planner is not this user's.
	lock, _, now, err := alone(t.TempDir(), []int{x.port}, nil)
	if err != nil || lock == nil || now != nil {
		t.Fatalf("other files: %v, %v, %v", lock, now, err)
	}
	lock.Close()
}
