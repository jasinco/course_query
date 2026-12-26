package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Only one planner may run at a time, whatever its port and semester: it reads its JSON files, changes them in memory
// and writes them back, and some are for all semesters. The lock also has the port in it, for the commands and for a
// second start. It is never deleted, because then two planners could each hold a lock of the same name.

var errLocked = errors.New("another planner is running")

// errSilent means that the other planner does not answer either, so that there is no page of it to show.
var errSilent = errors.New("course-query is already running, but its page does not answer.\n" +
	"It may still be downloading the courses, or waiting for a port: see its window")

func lockPath(dir string) string { return filepath.Join(dir, "running.lock") }

// lockFiles takes the lock for the files in dir. It is free again when the program ends, however that happens.
func lockFiles(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return lockFile(lockPath(dir))
}

// notePort writes into the lock where the page is.
func notePort(lock *os.File, port int) error {
	if err := lock.Truncate(0); err != nil {
		return err
	}
	_, err := lock.WriteAt([]byte(strconv.Itoa(port)+"\n"), 0)
	return err
}

// The transport uses no proxy. A program that takes connections and says nothing must not hold up the start.
var prober = &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}

// patience is how long a planner may hold the lock and not answer, because it is just starting or ending.
var patience = 2 * time.Second

// findPlanner looks for the planner that uses the files in dir, first on the port in the lock and then on the others.
// The status is nil if none answers. Another user of this computer can have a planner too, with other files.
func findPlanner(dir string, others []int) (int, *status) {
	candidates := others
	if b, err := os.ReadFile(lockPath(dir)); err == nil {
		if port, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			candidates = append([]int{port}, slices.DeleteFunc(slices.Clone(others), func(p int) bool { return p == port })...)
		}
	}
	for _, port := range candidates {
		reply, err := prober.Get(address(port) + "api/status")
		if err != nil {
			continue
		}
		var s status
		err = json.NewDecoder(io.LimitReader(reply.Body, 1<<20)).Decode(&s)
		reply.Body.Close()
		if err == nil && semesterForm(s.Semester) && s.Files["plan"] != "" && filepath.Dir(s.Files["plan"]) == dir {
			return port, &s
		}
	}
	return 0, nil
}

// alone returns the lock, or else the port and status of the planner that is running. It has to come before anything
// is read from the files. If the other one does not answer for a while, the user is asked to look at it; answers is nil
// if nobody can reply.
func alone(dir string, candidates []int, answers *bufio.Scanner) (*os.File, int, *status, error) {
	for asked := time.Now(); ; {
		lock, err := lockFiles(dir)
		if err != nil && !errors.Is(err, errLocked) {
			return nil, 0, nil, err
		}
		// Versions up to 0.4.0 take no lock, so this looks even with the lock in hand.
		if port, now := findPlanner(dir, candidates); now != nil {
			if lock != nil {
				lock.Close()
			}
			return nil, port, now, nil
		}
		if lock != nil {
			return lock, 0, nil, nil
		}
		if time.Since(asked) < patience {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if answers == nil {
			return nil, 0, nil, errSilent
		}
		log.Printf("\n%v.\nPress Enter to try again. Ctrl+C stops.", errSilent)
		if !answers.Scan() {
			return nil, 0, nil, fmt.Errorf("stopped: %w", errLocked)
		}
		asked = time.Now()
	}
}
