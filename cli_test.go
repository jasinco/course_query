package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// terminal runs commands against a planner and returns what a user would see.
type terminal struct {
	t    *testing.T
	port int
}

func newTerminal(t *testing.T, planner http.Handler) *terminal {
	server := httptest.NewServer(planner)
	t.Cleanup(server.Close)
	return &terminal{t, server.Listener.Addr().(*net.TCPAddr).Port}
}

func (x *terminal) run(line string, input ...string) (code int, out, errOut string) {
	x.t.Helper()
	var o, e strings.Builder
	code = runCommand(x.port, strings.Fields(line), strings.NewReader(strings.Join(input, "")), &o, &e)
	return code, o.String(), e.String()
}

// ok runs a command that must succeed and show every text in wants.
func (x *terminal) ok(line string, wants ...string) string {
	x.t.Helper()
	code, out, errOut := x.run(line)
	for _, want := range wants {
		if !strings.Contains(out+errOut, want) {
			x.t.Errorf("%s: no %q in\n%s%s", line, want, out, errOut)
		}
	}
	if code != 0 {
		x.t.Errorf("%s: exit code %d: %s", line, code, errOut)
	}
	return out
}

// no runs a command that must fail with this exit code and message, and print no result.
func (x *terminal) no(line string, want int, message string) {
	x.t.Helper()
	if code, out, errOut := x.run(line); code != want || out != "" || !strings.Contains(errOut, message) {
		x.t.Errorf("%s: exit code %d, output %q, error %q", line, code, out, errOut)
	}
}

func planned(t *testing.T, s *store) (courses, wishes, required string) {
	t.Helper()
	p, err := s.plans.load("1152")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(p.Courses, " "), strings.Join(p.Wishes, " "), strings.Join(p.Required, " ")
}

func TestCommandSearch(t *testing.T) {
	x := newTerminal(t, testStore(t).handler())
	x.ok("status", "Semester 1152: 4 courses", "version 0")
	x.ok("search 台灣a", "CS1000301", "CS1000302", "2 found")
	x.ok("search -seats 台灣a", "CS1000302", "1 found")
	x.ok("search 台灣a -seats", "CS1000302", "1 found")
	x.ok("search 台灣a -limit 1 -offset 1", "CS1000302", "2 found, showing 1 from number 2")
	x.ok("search -tag PBL -tag PBL -dim any", "TCG500301", "1 found")
	x.ok("search -slots m3,m4,w1 -within -dept CS -level gr", "CS5000301", "M4 W1", "1 found")
	x.ok("search nothing", "0 found")
	x.ok("show cs1000301 CS5000301", "臺灣Ａ", "M3-4", "full; 10 registered, limit 10 (first round none)", "10 left")
	x.no("search -dept XX", 1, "has no courses")
	x.no("search -limit x", 1, "limit: must be a whole number")
	x.no("show CS9999999", 1, "CS9999999")

	if code := runCommand(1, []string{"status", "-port", "0"}, nil, io.Discard, io.Discard); code != 1 {
		t.Errorf("-port after the command is not used: exit code %d", code)
	}
}

func TestCommandMistakes(t *testing.T) {
	x := newTerminal(t, testStore(t).handler())
	for _, line := range []string{"serch a", "search -colour red", "status now", "refresh now", "show", "class CS", "class CS 1 2", "plan ad CS1000301",
		"plan add", "plan rank CS1000301 CS1000302", "plan add CS1000301 -at 1", "plan set CS1000301", "plan rank CS1000301 -at x"} {
		x.no(line, 2, "see course-query help")
	}
	for _, line := range []string{"help", "search -h", "plan -help"} {
		x.ok(line, "Commands:")
	}

	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	x.port = free.Addr().(*net.TCPAddr).Port
	free.Close()
	x.no("plan", 1, "the planner is not running on port")
	newTerminal(t, http.NotFoundHandler()).no("plan", 1, "not like the planner")
}

func TestCommandPlan(t *testing.T) {
	s := testStore(t)
	x := newTerminal(t, s.handler())
	x.ok("plan", "0 courses, credits: 0")
	x.no("plan add CS1000301 CS9999999", 1, "CS9999999")
	if courses, _, _ := planned(t, s); courses != "" {
		t.Errorf("a refused command still added %s", courses)
	}
	x.ok("plan add cs1000301 TCG500301", "2 courses, credits: 3")
	x.ok("plan add CS1000301", "CS1000301 was already in the timetable", "2 courses")
	x.ok("plan add CS5000301", "3 courses", "Clash: CS1000301 and CS5000301, M4")
	x.no("plan rank CS1000302", 1, "add it first")
	x.no("plan rank CS1000301 -at 2", 1, "from 1 to 1")
	x.ok("plan rank CS1000301")
	x.ok("plan rank CS5000301 -at 1", "志願 1", "backup for CS5000301")
	if _, wishes, _ := planned(t, s); wishes != "CS5000301 CS1000301" {
		t.Errorf("wishes: %s", wishes)
	}
	x.ok("plan add CS1000302", "CS1000302 is now 志願 3, as a backup")
	x.ok("search 台灣a", "志願 2", "志願 3")
	x.ok("plan unrank CS1000302", "Clash: ")
	x.no("plan unrank CS1000302", 1, "not a ranked choice")
	x.ok("plan remove CS1000302 CS1000301", "2 courses")
	x.no("plan remove CS1000301", 1, "not in the timetable")
	if courses, wishes, _ := planned(t, s); courses != "TCG500301 CS5000301" || wishes != "CS5000301" {
		t.Errorf("courses %s, wishes %s", courses, wishes)
	}

	now, _ := s.plans.load("1152")
	now.Required = []string{"TCG500301"}
	body, _ := json.Marshal(now)
	if code, out, errOut := x.run("plan set", string(body)); code != 0 || !strings.Contains(out, "必修課") {
		t.Errorf("plan set: exit code %d: %s%s", code, out, errOut)
	}
	if code, _, errOut := x.run("plan set", string(body)); code != 1 || !strings.Contains(errOut, "has changed") {
		t.Errorf("plan set with an old rev: exit code %d: %s", code, errOut)
	}
	x.no("plan rank TCG500301", 1, "required class")
	x.ok("plan add CS1000302")
	if _, _, required := planned(t, s); required != "TCG500301" {
		t.Errorf("adding a course changed the required classes to %q", required)
	}
}

// Someone else changes the timetable between a command's reading and its writing.
func TestCommandPlanConflict(t *testing.T) {
	s := testStore(t)
	others := []string{"CS5000301"}
	x := newTerminal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" && len(others) > 0 {
			p, _ := s.plans.load("1152")
			if others[0] == "again" {
				p.Courses, p.Wishes = []string{"CS5000301"}, map[bool][]string{true: {"CS5000301"}, false: {}}[len(p.Wishes) == 0]
			} else {
				p.Courses = append(p.Courses, others[0])
				others = others[1:]
			}
			if _, err := s.plans.save(p); err != nil {
				t.Error(err)
			}
		}
		s.handler().ServeHTTP(w, r)
	}))
	x.ok("plan add TCG500301", "2 courses")
	if courses, _, _ := planned(t, s); courses != "CS5000301 TCG500301" {
		t.Errorf("after a conflict: %s", courses)
	}
	others = []string{"again"}
	x.no("plan add CS1000302", 1, "keeps changing")
}

func TestCommandJSON(t *testing.T) {
	s := testStore(t)
	x := newTerminal(t, s.handler())
	x.ok("plan add CS1000301")
	for line, path := range map[string]string{
		"status -json": "status", "search 台灣a -json -fit": "courses?q=%E5%8F%B0%E7%81%A3a&fit=true", "show -json cs1000301": "courses/CS1000301",
		"plan -json": "plan", "catalog": "catalog", "grades -json": "grades",
	} {
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/api/"+path, nil))
		if out := x.ok(line); out != w.Body.String()+"\n" {
			t.Errorf("%s differs from the API:\n%s%s", line, out, w.Body)
		}
	}
	if lines := strings.Count(x.ok("show CS1000301 CS1000302 -json"), "\n"); lines != 2 {
		t.Errorf("two courses on %d lines", lines)
	}
	var p planView
	if err := json.Unmarshal([]byte(x.ok("plan add TCG500301 -json")), &p); err != nil || len(p.Courses) != 2 {
		t.Errorf("plan add -json: %v, %v", p.Plan, err)
	}
	x.no("show CS9999999 -json", 1, "CS9999999")
}

func TestCommandOtherSites(t *testing.T) {
	school := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"CourseNo":"CS1000301","CourseName":"A"},{"CourseNo":"CS7777777","CourseName":"B"},{"CourseNo":"","CourseName":"體育"}]`))
	}))
	defer school.Close()
	oldAPI, oldGap := api, classGap
	api, classGap = school.URL, 0
	defer func() { api, classGap = oldAPI, oldGap }()
	s := testStore(t)
	s.path = filepath.Join(t.TempDir(), "latest.json")
	x := newTerminal(t, s.handler())
	x.ok("class cs 1", "臺灣Ａ", "CS7777777", "not in this semester's data", "體育", "2 courses for CS, year 1")
	x.no("class CS 9", 1, "")
	s.throttle.Small = maxSmall
	x.no("class CS 2", 1, "waiting until")

	x.ok("grades", "No grades are saved yet", "There is no myNTUST token")
	x.no("grades CS1000301", 1, "token")
	answers := map[string]string{
		"GET /api/grades":            `{"token":true,"grades":{"CS2":null,"CS1":{"semester":"1131","teacher":"甲","gpa":3.5,"students":9,"distribution":{"A+":1,"B":8}}}}`,
		"POST /api/grades/CS1000301": `{"code":"CS1000301","grades":{"semester":"1131","teacher":"甲","sameTeacher":true,"gpa":4,"students":2,"distribution":{"A":2}}}`,
		"POST /api/refresh":          `{"semester":"1152","courses":2,"asof":"2026-12-24T15:23:01+08:00"}`,
	}
	y := newTerminal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, answers[r.Method+" "+r.URL.Path]) }))
	y.ok("grades", "CS1  GPA 3.50, 9 students, semester 1131, 甲 (not this semester's teacher)\n  A+ 1, B 8\nCS2  myNTUST has no grades")
	if out := y.ok("grades cs1000301", "GPA 4.00, 2 students"); strings.Contains(out, "not this") {
		t.Errorf("the same teacher is called another: %s", out)
	}
	y.ok("refresh", "Asking the school", "1152: 2 courses")
}

func TestCommandHelp(t *testing.T) {
	// Every filter of the API is a flag and is explained.
	source, err := os.ReadFile("search.go")
	if err != nil {
		t.Fatal(err)
	}
	x := newTerminal(t, testStore(t).handler())
	filters := regexp.MustCompile(`(?m)^\t\tcase "(\w+)":$`).FindAllStringSubmatch(strings.ReplaceAll(string(source), "\r", ""), -1) // Git on Windows adds them
	names := []string{}
	for _, m := range filters {
		names = append(names, m[1])
	}
	if !slices.Contains(names, "within") || !slices.Contains(names, "offset") {
		t.Fatalf("found only the filters %v", names)
	}
	for _, name := range names {
		if name == "q" || name == "left" || name == "hot" || name == "time" {
			continue
		}
		if !strings.Contains(help, "-"+name) {
			t.Errorf("help does not mention -%s", name)
		}
		if code, _, errOut := x.run("search -" + name + "=true"); code == 2 {
			t.Errorf("search does not know -%s: %s", name, errOut)
		}
	}
}

func TestTerminalText(t *testing.T) {
	for text, want := range map[string]int{"abc": 3, "臺灣Ａ": 6, "志願 1": 6, "": 0} {
		if n := columns(text); n != want {
			t.Errorf("%q is %d columns wide, not %d", text, n, want)
		}
	}
	for want, slots := range map[string][]string{"M3-4 W1": {"M3", "M4", "W1"}, "F9-A": {"F9", "F10", "FA"}, "M4 W5": {"M4", "W5"}, "": nil} {
		if got := when(slots); got != want {
			t.Errorf("%v: %s, not %s", slots, got, want)
		}
	}
	s := testStore(t)
	s.current.Load().Courses[0].Req, s.current.Load().Courses[0].Term = "必", "半"
	s.current.Load().Courses[0].Name = "a\x1b]0;b\x07\n\u202ec"
	x := newTerminal(t, s.handler())
	for _, line := range []string{"search a", "show CS1000301", "plan add CS1000301"} {
		if out := x.ok(line, "a]0;bc"); strings.ContainsAny(out, "\x1b\x07\u202e") {
			t.Errorf("%s: control characters in %q", line, out)
		}
	}
	x.ok("show CS1000301", "3, 必修, 半學年")
	x.ok("plan", "1 course, credits: 3")
	if shortTime("2026-12-24T07:23:01Z") != time.Date(2026, 12, 24, 7, 23, 1, 0, time.UTC).Local().Format("2006-01-02 15:04") || shortTime("x") != "x" {
		t.Error("times are not shown as local time")
	}
}
