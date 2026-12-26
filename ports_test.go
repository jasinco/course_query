package main

import (
	"bytes"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

func portOf(l net.Listener) int { return l.Addr().(*net.TCPAddr).Port }

// taken returns a port that another program uses.
func taken(t *testing.T) (int, net.Listener) {
	t.Helper()
	other := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(other.Close)
	return portOf(other.Listener), other.Listener
}

// free returns a port that nothing uses.
func free(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return portOf(l)
}

func logged(t *testing.T) *bytes.Buffer {
	var b bytes.Buffer
	log.SetOutput(&b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &b
}

func TestPortFallsBack(t *testing.T) {
	said := logged(t)
	busy, _ := taken(t)
	want := free(t)
	l, port, err := claim([]int{busy, want}, "", nil)
	if err != nil || l == nil || port != want {
		t.Fatalf("got port %d, %v; want %d", port, err, want)
	}
	l.Close()
	if !strings.Contains(said.String(), strconv.Itoa(busy)) || !strings.Contains(said.String(), strconv.Itoa(want)) {
		t.Errorf("does not name both ports: %q", said)
	}
}

func TestNoPortAsks(t *testing.T) {
	said := logged(t)
	a, _ := taken(t)
	b, _ := taken(t)
	want := free(t)
	l, port, err := claim([]int{a, b}, "", strings.NewReader("\nabc\n70000\n"+strconv.Itoa(want)+"\n"))
	if err != nil || l == nil || port != want {
		t.Fatalf("got port %d, %v; want %d", port, err, want)
	}
	l.Close()
	if n := strings.Count(said.String(), "not running yet"); n != 2 {
		t.Errorf("explained %d times, want 2:\n%s", n, said)
	}
	for _, text := range []string{strconv.Itoa(a), strconv.Itoa(b), `"abc" is not a port`, `"70000" is not a port`} {
		if !strings.Contains(said.String(), text) {
			t.Errorf("no %q in\n%s", text, said)
		}
	}
}

func TestPortFreedWhileAsking(t *testing.T) {
	logged(t)
	port, other := taken(t)
	// The port becomes free just before Enter.
	in, enter := io.Pipe()
	go func() {
		enter.Write([]byte("x\n"))
		other.Close()
		enter.Write([]byte("\n"))
	}()
	l, got, err := claim([]int{port}, "", in)
	if err != nil || got != port {
		t.Fatalf("got port %d, %v; want %d", got, err, port)
	}
	l.Close()
}

func TestNoPortAndNobodyToAsk(t *testing.T) {
	logged(t)
	busy, _ := taken(t)
	if _, _, err := claim([]int{busy}, "", nil); err == nil || !strings.Contains(err.Error(), strconv.Itoa(busy)) {
		t.Errorf("without input: %v", err)
	}
	if _, _, err := claim([]int{busy}, "", strings.NewReader("")); err == nil {
		t.Error("no error at the end of the input")
	}
}

func TestRunningPlannerIsFound(t *testing.T) {
	logged(t)
	busy, _ := taken(t)
	x := newTerminal(t, testStore(t).handler())
	spare := free(t)
	for _, semester := range []string{"", "1152"} {
		if l, port, err := claim([]int{busy, x.port, spare}, semester, nil); err != nil || l != nil || port != x.port {
			t.Errorf("semester %q: got %v on port %d, %v; want the planner on %d", semester, l, port, err, x.port)
		}
	}
	l, port, err := claim([]int{x.port, spare}, "1151", nil)
	if err != nil || l == nil || port != spare {
		t.Fatalf("another semester: got port %d, %v; want %d", port, err, spare)
	}
	l.Close()
}
