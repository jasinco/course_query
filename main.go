// Course-query serves a course search and timetable planner for NTUST.
//
//	course-query                    open the planner's window; it downloads once a day, or when asked to
//	course-query -browser           use the browser instead of a window
//	course-query -semester 1151     a particular semester
//	course-query -download          write courses.js here, for opening the page beside it without a server
//	course-query search 線性代數     commands that use the planner while it runs; see course-query help
//
// Other programs can do the same over HTTP; see API.md.
package main

import (
	"context"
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
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed frontend/dist/index.html
var page []byte

// version is the release tag. The release workflow sets it.
var version = "development"

func main() {
	semester := flag.String("semester", "", "such as 1152; the latest one if left out")
	port := flag.Int("port", ports[0], "port of the local page")
	open := flag.Bool("open", true, "show the planner")
	browser := flag.Bool("browser", false, "use the browser instead of a window")
	gpu := flag.String("gpu", "auto", "on, off or auto: whether the window draws on the graphics card on Linux")
	download := flag.Bool("download", false, "write courses.js to the current folder and stop")
	about := flag.Bool("version", false, "print the version and stop")
	flag.Usage = func() { fmt.Fprint(flag.CommandLine.Output(), help) }
	flag.Parse()
	log.SetFlags(0)
	if *about {
		fmt.Println("course-query", version)
		return
	}
	// A port that the user picked is the only one; otherwise there are others to fall back on.
	candidates := ports
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			candidates = []int{*port}
		}
	})
	if flag.NArg() > 0 {
		// The running planner already has its semester, so only the port matters here.
		flag.Visit(func(f *flag.Flag) {
			if f.Name != "port" {
				log.Printf("-%s does not go with a command; see course-query help", f.Name)
				os.Exit(2)
			}
		})
		if dir, err := ownDir(); err == nil && len(candidates) > 1 {
			if found, now := findPlanner(dir, candidates); now != nil {
				*port = found
			}
		}
		os.Exit(runCommand(*port, flag.Args(), os.Stdin, os.Stdout, os.Stderr))
	}
	if !slices.Contains([]string{"auto", "on", "off"}, *gpu) {
		log.Printf("%q does not go with -gpu; use on, off or auto", *gpu)
		os.Exit(2)
	}
	var err error
	if *download {
		var s *store
		if s, err = newStore(*semester); err == nil {
			err = s.export("courses.js")
		}
	} else {
		where := nowhere
		if *open {
			where = placeFor(*browser, *gpu)
		}
		err = start(*semester, candidates, where)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// placeFor picks where the page opens: in a window if this computer can show one.
func placeFor(browser bool, gpu string) place {
	if browser {
		return inBrowser
	}
	if why := noWindow(); why != "" {
		log.Printf("%s, so the page opens in the browser", why)
		return inBrowser
	}
	if runtime.GOOS == "linux" && (gpu == "on" || gpu == "auto" && cardWorks("/", os.Getenv)) {
		useCard()
	}
	return inWindow
}

// store holds one semester's catalog, in memory and in the user's cache folder, and the timetables made from it.
type store struct {
	semester string // "" for the latest
	path     string
	busy     sync.Mutex // held during a download
	throttle *throttle
	plans    planFiles
	current  atomic.Pointer[Catalog]
	script   script

	classes   sync.Mutex // held while a class list is looked up
	lastClass time.Time  // when the school was last asked for one

	book gradeBook // past grades from myNTUST
}

// ownDir is where the user's own work is kept. It does not belong in a cache that may be cleared.
func ownDir() (string, error) {
	config, err := os.UserConfigDir()
	return filepath.Join(config, "course-query"), err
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
	own, err := ownDir()
	if err != nil {
		return nil, err
	}
	s := &store{semester: semester, path: filepath.Join(dir, name+".json"), throttle: loadThrottle(dir),
		plans: planFiles{dir: own}}
	s.book.load(s.gradesPath())
	if b, err := os.ReadFile(s.path); err == nil {
		c := new(Catalog)
		if json.Unmarshal(b, c) == nil && len(c.Courses) > 0 {
			c.label()
			s.current.Store(c)
			go s.script.of(c) // the page asks for it soon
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
	s.plans.changed.ring()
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

// place is where the user sees the page.
type place int

const (
	nowhere place = iota // only served
	inBrowser
	inWindow
)

// otherSemester says that the planner that is running has other courses than the user asked for.
type otherSemester struct {
	semester, wanted string
	port             int
}

func (e *otherSemester) Error() string {
	return fmt.Sprintf("course-query is already running at %s with semester %s\nStop that one first to open %s", address(e.port), e.semester, e.wanted)
}

// noCourses says that the first download failed, without which there is nothing to show.
type noCourses struct{ err error }

func (e *noCourses) Error() string { return e.err.Error() }
func (e *noCourses) Unwrap() error { return e.err }

// start runs the planner, or shows the page of the one that is already running.
func start(semester string, candidates []int, where place) error {
	dir, err := ownDir()
	if err != nil {
		return where.tell(err)
	}
	w := &window{dir: dir}
	answers := person(os.Stdin)
	if where == inWindow {
		answers = nil // a dialog says what is wrong, even if there is a terminal as well
		if semester != "" {
			if port, now := findPlanner(dir, candidates); now != nil && now.Semester != semester {
				return where.tell(&otherSemester{now.Semester, semester, port})
			}
		}
		// This comes before the lock on the files. The other way round, of two starts at once each could get one of them.
		if !w.claim() {
			log.Print("The window is already open")
			return nil
		}
	}
	lock, port, now, err := alone(dir, candidates, answers)
	if err != nil {
		return where.tell(err)
	}
	if now != nil && semester != "" && semester != now.Semester {
		return where.tell(&otherSemester{now.Semester, semester, port})
	}
	if now != nil {
		log.Printf("Course-query is already running at %s with semester %s", address(port), now.Semester)
		switch where {
		case inBrowser:
			openBrowser(address(port))
		case inWindow:
			w.port, w.borrowed = port, true
			leaveConsole()
			return w.show()
		}
		return nil
	}
	defer lock.Close()

	// Nothing may be read before the lock is taken. The window opens meanwhile.
	read := sync.OnceValues(func() (*store, error) { return newStore(semester) })
	go read()
	listener, port, err := claim(candidates, answers)
	if err != nil {
		return where.tell(err)
	}
	if err := notePort(lock, port); err != nil {
		return where.tell(fmt.Errorf("cannot note the port: %w", err))
	}
	w.port = port
	return serve(read, listener, w, where)
}

func serve(read func() (*store, error), listener net.Listener, w *window, where place) error {
	// Every open page keeps a connection, which has to end for the server to stop.
	life, end := context.WithCancel(context.Background())
	defer end()
	server := &http.Server{BaseContext: func(net.Listener) context.Context { return life }}
	// waiting is called if there are no courses yet, before they are downloaded.
	prepare := func(waiting func()) error {
		s, err := read()
		if err != nil {
			return err
		}
		if s.current.Load() == nil {
			waiting()
			log.Print("Downloading the courses for the first time. This takes about 20 seconds...")
			if _, err := s.refresh(); err != nil {
				return &noCourses{err}
			}
		}
		server.Handler = s.handler()
		return nil
	}
	url := address(w.port)
	if where != inWindow {
		if err := prepare(func() {}); err != nil {
			return where.tell(err)
		}
		log.Printf("Open %s  (Ctrl+C to stop)", url)
		if where == inBrowser {
			openBrowser(url)
		}
		return server.Serve(listener)
	}

	log.Printf("Serving %s until the window is closed", url)
	w.start = func(waiting func()) error {
		if err := prepare(waiting); err != nil {
			return err
		}
		go func() {
			if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
				log.Fatal(err)
			}
		}()
		return nil
	}
	leaveConsole()
	err := w.show()
	// What the page sent last, such as a comment, is still saved.
	end()
	last, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return errors.Join(err, server.Shutdown(last))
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
