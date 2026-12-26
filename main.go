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
	port := flag.Int("port", usualPort, "port of the local page")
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
	if flag.NArg() > 0 {
		// The running planner already has its semester, so only the port matters here.
		flag.Visit(func(f *flag.Flag) {
			if f.Name != "port" {
				log.Printf("-%s does not go with a command; see course-query help", f.Name)
				os.Exit(2)
			}
		})
		os.Exit(runCommand(*port, flag.Args(), os.Stdin, os.Stdout, os.Stderr))
	}
	if !slices.Contains([]string{"auto", "on", "off"}, *gpu) {
		log.Printf("%q does not go with -gpu; use on, off or auto", *gpu)
		os.Exit(2)
	}
	// Reading the courses and finding WebKitGTK each take a while, so they go side by side.
	var s *store
	var err error
	read := make(chan struct{})
	go func() {
		defer close(read)
		s, err = newStore(*semester)
	}()
	where := nowhere
	if *open && !*download {
		where = placeFor(*browser, *gpu)
	}
	<-read
	if err == nil && *download {
		err = s.export("courses.js")
	} else if err == nil {
		err = serve(s, *port, where)
	} else {
		where.tell(err)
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
	// Timetables are the user's own work, so they do not belong in a cache that may be cleared.
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	s := &store{semester: semester, path: filepath.Join(dir, name+".json"), throttle: loadThrottle(dir),
		plans: planFiles{dir: filepath.Join(config, "course-query")}}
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

const usualPort = 8765

// portTaken says that another program has the port.
type portTaken struct {
	port int
	err  error
}

func (e *portTaken) Error() string {
	return fmt.Sprintf("%v\nIs it already running? Otherwise pick another port with -port", e.err)
}

// otherSemester says that the planner on the port has other courses than the user asked for.
type otherSemester struct {
	semester, wanted string
	port             int
}

func (e *otherSemester) Error() string {
	return fmt.Sprintf("a planner for semester %s is already running on port %d; pick another port with -port", e.semester, e.port)
}

// noCourses says that the first download failed, without which there is nothing to show.
type noCourses struct{ err error }

func (e *noCourses) Error() string { return e.err.Error() }
func (e *noCourses) Unwrap() error { return e.err }

// take takes the port, which also keeps a second planner from starting: only one program can have it, and the system
// frees it however that program ends. The listener is nil if a planner that has the right courses is there already.
// Asking who has the port comes after trying, because Windows needs two seconds to say that nobody does.
func take(port int, wanted string, where place) (net.Listener, error) {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		return listener, nil
	}
	semester := ""
	if where != nowhere {
		semester = running(port)
	}
	if semester == "" {
		return nil, &portTaken{port, err}
	}
	if wanted != "" && wanted != semester {
		return nil, &otherSemester{semester, wanted, port}
	}
	return nil, nil
}

func serve(s *store, port int, where place) error {
	listener, err := take(port, s.semester, where)
	if err != nil {
		where.tell(err)
		return err
	}
	w := &window{port: port, borrowed: listener == nil}
	if where == inWindow && !w.claim() {
		if listener != nil {
			listener.Close()
		}
		log.Print("The window is already open")
		return nil
	}
	if w.borrowed {
		log.Printf("A planner is already running. Showing %s", w.url())
		if where == inBrowser {
			openBrowser(w.url())
			return nil
		}
		leaveConsole()
		return w.show()
	}

	// Every open page keeps a connection, which has to end for the server to stop.
	life, end := context.WithCancel(context.Background())
	defer end()
	server := &http.Server{Handler: s.handler(), BaseContext: func(net.Listener) context.Context { return life }}
	start := func() error {
		if s.current.Load() == nil {
			log.Print("Downloading the courses for the first time. This takes about 20 seconds...")
			if _, err := s.refresh(); err != nil {
				return &noCourses{err}
			}
		}
		return nil
	}
	if where != inWindow {
		if err := start(); err != nil {
			where.tell(err)
			return err
		}
		log.Printf("Open %s  (Ctrl+C to stop)", w.url())
		if where == inBrowser {
			openBrowser(w.url())
		}
		return server.Serve(listener)
	}

	log.Printf("Serving %s until the window is closed", w.url())
	w.slow = s.current.Load() == nil
	w.start = func() error {
		if err := start(); err != nil {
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
	err = w.show()
	// What the page sent last, such as a comment, is still saved.
	end()
	last, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return errors.Join(err, server.Shutdown(last))
}

// running returns the semester of the planner that answers on this port, or "" if there is none.
func running(port int) string {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	reply, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", port))
	if err != nil {
		return ""
	}
	defer reply.Body.Close()
	var now status
	if json.NewDecoder(reply.Body).Decode(&now) != nil || !semesterForm(now.Semester) {
		return ""
	}
	return now.Semester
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
