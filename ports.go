package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ports are where the page can be without -port, best first. Commands look for the planner in the same places. They
// are not all neighbours, because Windows can reserve a hundred ports in a row for itself.
var ports = []int{8765, 8766, 8767, 18765, 28765}

func address(port int) string { return fmt.Sprintf("http://127.0.0.1:%d/", port) }

// The transport uses no proxy. A program that takes connections and says nothing must not hold up the start.
var prober = &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}

// planners returns the candidates where a planner answers, and the semester that each one has.
func planners(candidates []int) (found []int, semesters map[int]string) {
	semesters = map[int]string{}
	for _, port := range candidates {
		reply, err := prober.Get(address(port) + "api/status")
		if err != nil {
			continue
		}
		var s status
		err = json.NewDecoder(io.LimitReader(reply.Body, 1<<20)).Decode(&s)
		reply.Body.Close()
		if err == nil && semesterForm(s.Semester) && s.Files["plan"] != "" {
			found = append(found, port)
			semesters[port] = s.Semester
		}
	}
	return found, semesters
}

// listenOn takes the first candidate that is free. The error says what is wrong with each of them.
func listenOn(candidates []int) (net.Listener, error) {
	var all []error
	for _, port := range candidates {
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return listener, nil
		}
		// Without the address, which would only repeat the port.
		var op *net.OpError
		if errors.As(err, &op) {
			err = op.Err
		}
		all = append(all, fmt.Errorf("  port %d: %w", port, err))
	}
	return nil, errors.Join(all...)
}

// claim finds a port for the page. If a planner with this semester ("" for any) is already running, it returns the
// port of that one and no listener. If no port is free it says so and waits for the user, who would otherwise only see
// the window close. in is nil if nobody can answer.
func claim(candidates []int, semester string, in io.Reader) (net.Listener, int, error) {
	var answers *bufio.Scanner
	if in != nil {
		answers = bufio.NewScanner(in)
	}
	for try := candidates; ; {
		found, semesters := planners(try)
		for _, port := range found {
			if semester == "" || semesters[port] == semester {
				return nil, port, nil
			}
		}
		listener, err := listenOn(try)
		if err == nil {
			port := listener.Addr().(*net.TCPAddr).Port
			if try[0] != 0 && port != try[0] {
				log.Printf("Port %d is not available, so the page is on port %d this time", try[0], port)
			}
			return listener, port, nil
		}
		err = fmt.Errorf("the page cannot open, because no port is available for it:\n%w", err)
		if answers == nil {
			return nil, 0, fmt.Errorf("%w\nClose the program that uses one of them, or pick another port with -port", err)
		}
		log.Printf("\nCourse-query is not running yet: %v\nClose the program that uses one of them and press Enter to try again.\n"+
			"Or type another port, such as 9000, and press Enter. Ctrl+C stops.", err)
		typed, ok := askPort(answers)
		if !ok {
			return nil, 0, errors.New("stopped without a port")
		}
		try = candidates
		if typed != 0 {
			try = append([]int{typed}, slices.DeleteFunc(slices.Clone(candidates), func(port int) bool { return port == typed })...)
		}
	}
}

// askPort reads a port, or 0 for an empty line. It reports false when there is nothing more to read.
func askPort(answers *bufio.Scanner) (int, bool) {
	for answers.Scan() {
		text := strings.TrimSpace(answers.Text())
		if text == "" {
			return 0, true
		}
		if port, err := strconv.Atoi(text); err == nil && port >= 1 && port <= 65535 {
			return port, true
		}
		log.Printf("%q is not a port. Type a number from 1 to 65535, or only press Enter to try again.", text)
	}
	return 0, false
}

// person returns the input if someone can type there, and nil for a script, a pipe or a service.
func person(f *os.File) io.Reader {
	if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil
	}
	return f
}
