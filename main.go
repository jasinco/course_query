// Course-query serves a course search and timetable planner for NTUST.
//
//	course-query                    open the page; it downloads once a day, or when asked to
//	course-query -semester 1151     a particular semester
//	course-query -download          write courses.js here, for opening index.html without a server
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed index.html
var page []byte

func main() {
	semester := flag.String("semester", "", "such as 1152; the latest one if left out")
	port := flag.Int("port", 8765, "port of the local page")
	open := flag.Bool("open", true, "open the page in the browser")
	download := flag.Bool("download", false, "write courses.js to the current folder and stop")
	flag.Parse()
	log.SetFlags(0)
	if flag.NArg() > 0 {
		log.Fatalf("unexpected argument %q; see -help", flag.Arg(0))
	}
	s, err := newStore(*semester)
	if err == nil && *download {
		err = s.export("courses.js")
	} else if err == nil {
		err = serve(s, *port, *open)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// store holds one semester's catalog, in memory and in the user's cache folder.
type store struct {
	semester string // "" for the latest
	path     string
	busy     sync.Mutex // held during a download
	throttle *throttle
	current  atomic.Pointer[Catalog]
}

func newStore(semester string) (*store, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "course-query")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := semester
	if name == "" {
		name = "latest"
	} else if !semesterForm(name) {
		return nil, fmt.Errorf("%q is not a semester; use a form such as 1151, 1152 or 114H", name)
	}
	s := &store{semester: semester, path: filepath.Join(dir, name+".json"), throttle: loadThrottle(dir)}
	if b, err := os.ReadFile(s.path); err == nil {
		c := new(Catalog)
		if json.Unmarshal(b, c) == nil && len(c.Courses) > 0 {
			s.current.Store(c)
		}
	}
	return s, nil
}

func semesterForm(s string) bool {
	return len(s) == 4 && s[0] == '1' && s[1] >= '0' && s[1] <= '9' && s[2] >= '0' && s[2] <= '9' &&
		(s[3] == '1' || s[3] == '2' || s[3] == 'H')
}

func (s *store) refresh() (*Catalog, error) {
	s.busy.Lock()
	defer s.busy.Unlock()
	c, err := s.throttle.run(func() (*Catalog, error) { return fetch(s.semester) })
	if err != nil {
		return nil, err
	}
	s.current.Store(c)
	log.Printf("Semester %s: %d courses, as of %s", c.Semester, len(c.Courses), c.AsOf)
	for code, name := range c.Depts {
		if name == "" {
			log.Printf("No department name for %s", code)
		}
	}
	b, err := json.Marshal(c)
	if err = errors.Join(err, replaceFile(s.path, b)); err != nil {
		log.Printf("Could not save the courses for next time: %v", err)
	}
	return c, nil
}

func (s *store) export(path string) error {
	c, err := s.refresh()
	var early *tooSoon
	if errors.As(err, &early) && s.current.Load() != nil {
		c, err = s.current.Load(), nil
		log.Printf("Using the courses from %s: %v", c.AsOf, early)
	}
	if err != nil {
		return err
	}
	b, err := c.script(false)
	if err != nil {
		return err
	}
	return replaceFile(path, b)
}

func serve(s *store, port int, open bool) error {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return fmt.Errorf("%w\nIs it already running? Otherwise pick another port with -port", err)
	}
	if s.current.Load() == nil {
		log.Print("Downloading the courses for the first time. This takes about 20 seconds...")
		if _, err := s.refresh(); err != nil {
			return err
		}
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	log.Printf("Open %s  (Ctrl+C to stop)", url)
	if open {
		openBrowser(url)
	}
	return http.Serve(listener, s.handler())
}

func (s *store) handler() http.Handler {
	send := func(w http.ResponseWriter, status int, kind string, body []byte) {
		w.Header().Set("Content-Type", kind+"; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		w.Write(body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		send(w, http.StatusOK, "text/html", page)
	})
	mux.HandleFunc("GET /courses.js", func(w http.ResponseWriter, _ *http.Request) {
		b, err := s.current.Load().script(true)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		send(w, http.StatusOK, "text/javascript", b)
	})
	mux.HandleFunc("POST /refresh", func(w http.ResponseWriter, _ *http.Request) {
		c, err := s.refresh()
		status, answer := http.StatusOK, any(c)
		if err != nil {
			var early *tooSoon
			status = http.StatusBadGateway
			if errors.As(err, &early) {
				status = http.StatusTooManyRequests
			}
			log.Printf("No refresh: %v", err)
			s.busy.Lock()
			until := s.throttle.Until
			s.busy.Unlock()
			// until lets the page say when to try again, and keeps it quiet until then.
			answer = map[string]string{"error": err.Error(), "until": until.Format(time.RFC3339)}
		}
		b, err := json.Marshal(answer)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		send(w, status, "application/json", b)
	})
	return mux
}

func openBrowser(url string) {
	command := exec.Command("xdg-open", url)
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", url)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	}
	if err := command.Start(); err != nil {
		log.Printf("Could not open the browser: %v", err)
		return
	}
	go command.Wait()
}
