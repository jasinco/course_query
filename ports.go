package main

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
)

// ports are where the page can be without -port, best first. Commands look for the planner in the same places. They
// are not all neighbours, because Windows can reserve a hundred ports in a row for itself.
var ports = []int{8765, 8766, 8767, 18765, 28765}

func address(port int) string { return fmt.Sprintf("http://127.0.0.1:%d/", port) }

// noPort says that none of the ports that were tried is free.
type noPort struct {
	tried []int
	err   error // what is wrong with each of them
}

func (e *noPort) Error() string {
	return fmt.Sprintf("the page cannot open, because no port is available for it:\n%v", e.err)
}
func (e *noPort) Unwrap() error { return e.err }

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

// claim finds a port for the page. If none is free it says so and waits for the user, who would otherwise only see the
// window close. answers is nil if nobody can reply.
func claim(candidates []int, answers *bufio.Scanner) (net.Listener, int, error) {
	for try := candidates; ; {
		listener, err := listenOn(try)
		if err == nil {
			port := listener.Addr().(*net.TCPAddr).Port
			if try[0] != 0 && port != try[0] {
				log.Printf("Port %d is not available, so the page is on port %d this time", try[0], port)
			}
			return listener, port, nil
		}
		err = &noPort{try, err}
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
func person(f *os.File) *bufio.Scanner {
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil
	}
	// What the desktop starts can have this as its input. It looks like a terminal, but nobody types there.
	if null, err := os.Stat(os.DevNull); err == nil && os.SameFile(info, null) {
		return nil
	}
	return bufio.NewScanner(f)
}
