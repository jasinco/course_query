package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const help = `Course-query is a course search and timetable planner for NTUST.

  course-query [options]            open the planner in a window; closing it stops the planner
  course-query COMMAND [...]        use the planner that is already running

Options:
  -semester 1151    a particular semester; the latest one if left out
  -port 9000        only this port for the local page; if left out, 8765, or else 8766, 8767, 18765 or 28765
  -browser          use the browser instead of a window
  -open=false       open neither, and run until stopped
  -gpu on|off       on Linux, draw the window on the graphics card or not; by default it does
                    unless the driver is known to fail
  -download         write courses.js to the current folder and stop
  -version          print the version and stop

Commands:
  status                       semester, age of the numbers, version of the timetable
  search [WORDS] [filters]     find courses by name, code, teacher or notes; '/^AB|CD/' is a regular expression
  show CODE...                 everything about a course
  star CODE...                 star courses to find them again with search -starred; unstar removes it
  plan                         the timetable, its credits, clashes and backups
  plan add CODE...             add courses
  plan remove CODE...          remove courses
  plan rank CODE [-at N]       make a course ranked choice N; the last one if left out
  plan unrank CODE...          keep a course, but not as a ranked choice
  plan odds [-growth 0|30|100] the chance of each ranked choice, by subject, and a better order if there is one;
                               -growth is how many percent more may register (30), -apply saves the better order
  plan set < plan.json         replace the timetable, as PUT /api/plan does
  suggest                      the ranking that agents propose, apart from the user's own
  suggest add CODE... [-at N] [-why TEXT]
                               the first change starts from the user's ranking; also remove, and rank CODE -at N
  suggest set CODE...          the whole order; without codes it reads JSON, as PUT /api/proposal does
  suggest why CODE TEXT        why a course is there; suggest note TEXT is about the whole; suggest clear empties it
  suggest odds [-growth 30]    the chances after a pull
  suggest pull [CODE...]       put it, or only these courses, into the timetable, once the user agrees;
                               suggest dismiss turns it down
  class CS 1                   what the school lists for a department and year
  grades [CODE...]             past grades from myNTUST; without a code, the saved ones
  refresh                      download new numbers from the school
  catalog                      every course, as JSON
  help                         this text

Filters for search:
  -dept CS   -level ug|gr   -dim A..F|any   -req 必|選   -credit 3   -tag PBL
  -slots W3,W4   -within    only courses in these periods, or in no others
  -seats   -open   -fit     with places left; open to students; no clash with the timetable
  -starred                  only courses with a star
  -sort left|hot|time|credit   -limit 20   -offset 0

Every command takes -json, which prints the API's answer as API.md describes it, and -port.
For a spreadsheet, plan and search take -csv, which prints CSV with your own comments in it.
With -o FILE it goes to a file, which is replaced if it exists. search then lists every match.
It exits with 0 when done, 1 when refused or failed, and 2 when used wrongly.
`

// usageError is a mistake in the command itself, not in what it asked for.
type usageError string

func (e usageError) Error() string { return string(e) }

// apiError is an answer other than 200.
type apiError struct {
	status  int
	message string
	body    []byte
}

func (e *apiError) Error() string { return e.message }

// command is one use of the program as a client of the planner that is running. It keeps no data and applies no
// limits itself, so that there is only one place that does.
type command struct {
	port        int
	json        bool
	csv         bool   // only for plan and search
	file        string // where the CSV goes; the output if empty
	in          io.Reader
	out, errOut io.Writer
}

// runCommand runs the command in args and returns the exit code.
func runCommand(port int, args []string, in io.Reader, out, errOut io.Writer) int {
	c := &command{port: port, in: in, out: out, errOut: errOut}
	err := c.run(args[0], args[1:])
	var usage usageError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(out, help)
		return 0
	case errors.As(err, &usage):
		c.note("%v; see course-query help", err)
		return 2
	}
	c.note("%v", err)
	return 1
}

func (c *command) run(name string, args []string) error {
	switch name {
	case "search":
		return c.search(args)
	case "plan":
		return c.plan(args)
	case "suggest":
		return c.suggest(args)
	case "help":
		return flag.ErrHelp
	}
	words, err := c.parse(args, nil)
	if err != nil {
		return err
	}
	most := 0
	switch name {
	case "show", "grades", "star", "unstar":
		most = len(words)
	case "class":
		most = 2
	}
	if len(words) > most {
		return usageError(fmt.Sprintf("%s does not take %q", name, words[most]))
	}
	switch name {
	case "status":
		return c.status("GET", "status")
	case "refresh":
		if !c.json {
			c.note("Asking the school. This takes about 30 seconds...")
		}
		return c.status("POST", "refresh")
	case "catalog":
		c.json = true
		_, err := c.get("GET", "catalog", nil)
		return err
	case "show":
		return c.show(words)
	case "star", "unstar":
		return c.star(name, words)
	case "class":
		return c.class(words)
	case "grades":
		return c.grades(words)
	}
	return usageError(fmt.Sprintf("unknown command %q", name))
}

// parse reads options before, between and after the words, and returns the words.
func (c *command) parse(args []string, define func(*flag.FlagSet)) ([]string, error) {
	f := flag.NewFlagSet("", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.IntVar(&c.port, "port", c.port, "")
	f.BoolVar(&c.json, "json", c.json, "")
	if define != nil {
		define(f)
	}
	words := []string{}
	for {
		if err := f.Parse(args); errors.Is(err, flag.ErrHelp) {
			return nil, err
		} else if err != nil {
			return nil, usageError(err.Error())
		}
		if f.NArg() == 0 {
			return words, nil
		}
		words, args = append(words, f.Arg(0)), f.Args()[1:]
	}
}

// sheetFlags adds the options for CSV.
func (c *command) sheetFlags(f *flag.FlagSet) {
	f.BoolVar(&c.csv, "csv", false, "")
	f.StringVar(&c.file, "o", "", "")
}

func (c *command) checkSheet() error {
	switch {
	case c.csv && c.json:
		return usageError("-csv and -json do not go together")
	case c.file != "" && !c.csv:
		return usageError("-o goes with -csv")
	}
	return nil
}

func (c *command) sheet(path string) error {
	b, err := c.call("GET", path, nil)
	if err != nil {
		return err
	}
	if c.file == "" {
		_, err = c.out.Write(b)
		return err
	}
	if err := os.WriteFile(c.file, b, 0o644); err != nil {
		return err
	}
	c.note("Saved %s. Your own comments are in it", c.file)
	return nil
}

// The planner limits its own requests to other sites, and can wait for those.
var planner = &http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{}}

func (c *command) call(method, path string, body []byte) ([]byte, error) {
	request, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d/api/%s", c.port, path), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	reply, err := planner.Do(request)
	var dial *net.OpError
	if errors.As(err, &dial) && dial.Op == "dial" {
		return nil, fmt.Errorf("the planner is not running on port %d; start it with: course-query -open=false", c.port)
	} else if err != nil {
		return nil, err
	}
	defer reply.Body.Close()
	answer, err := io.ReadAll(reply.Body)
	if err != nil {
		return nil, err
	}
	if !json.Valid(answer) && !strings.HasPrefix(reply.Header.Get("Content-Type"), "text/csv") {
		return nil, fmt.Errorf("port %d answers, but not like the planner", c.port)
	}
	if reply.StatusCode == http.StatusOK {
		return answer, nil
	}
	var why struct{ Error string }
	_ = json.Unmarshal(answer, &why)
	if why.Error == "" {
		why.Error = "the planner answered " + reply.Status
	}
	return nil, &apiError{reply.StatusCode, why.Error, answer}
}

// get sends a request. With -json it prints the answer as it is and reports true; otherwise it reads it into v.
func (c *command) get(method, path string, v any) (bool, error) {
	answer, err := c.call(method, path, nil)
	if err != nil {
		return false, err
	}
	return c.read(answer, v)
}

func (c *command) read(answer []byte, v any) (bool, error) {
	if c.json {
		_, err := fmt.Fprintf(c.out, "%s\n", answer)
		return true, err
	}
	return false, json.Unmarshal(answer, v)
}

func (c *command) status(method, path string) error {
	var s status
	if done, err := c.get(method, path, &s); done || err != nil {
		return err
	}
	c.say("Semester %s: %s, numbers as of %s", s.Semester, count(s.Courses, "course"), shortTime(s.AsOf))
	c.say("Timetable: version %d, in %s", s.PlanRev, s.Files["plan"])
	switch {
	case s.Refreshing:
		c.say("Downloading new numbers now")
	case s.NextRefresh != nil:
		c.say("New numbers can be downloaded after %s", s.NextRefresh.Local().Format("15:04"))
	}
	return nil
}

func (c *command) search(args []string) error {
	values := url.Values{}
	// The planner checks the values, so that a mistake gets the same answer here as from the API.
	words, err := c.parse(args, func(f *flag.FlagSet) {
		for _, name := range []string{"level", "dept", "dim", "req", "credit", "tag", "slots", "sort", "limit", "offset"} {
			f.Func(name, "", func(v string) error { values.Add(name, v); return nil })
		}
		for _, name := range []string{"within", "seats", "open", "fit", "starred"} {
			f.BoolFunc(name, "", func(v string) error { values.Add(name, v); return nil })
		}
		c.sheetFlags(f)
	})
	if err == nil {
		err = c.checkSheet()
	}
	if err != nil {
		return err
	}
	if len(words) > 0 {
		values.Set("q", strings.Join(words, " "))
	}
	if c.csv {
		return c.sheet("courses.csv?" + values.Encode())
	}
	var found struct {
		AsOf          string
		Total, Offset int
		Courses       []courseView
	}
	if done, err := c.get("GET", "courses?"+values.Encode(), &found); done || err != nil {
		return err
	}
	rows := [][]string{}
	for _, o := range found.Courses {
		rows = append(rows, courseRow(o.Course, o.marks()))
	}
	c.table(rows)
	shown := ""
	if len(rows) < found.Total {
		shown = fmt.Sprintf(", showing %d from number %d", len(rows), found.Offset+1)
	}
	c.say("%d found%s. Numbers as of %s", found.Total, shown, shortTime(found.AsOf))
	return nil
}

func (c *command) show(codes []string) error {
	if len(codes) == 0 {
		return usageError("show needs a course code")
	}
	for i, code := range codes {
		var o courseView
		if done, err := c.get("GET", coursePath("courses/", code), &o); err != nil {
			return err
		} else if done {
			continue
		}
		if i > 0 {
			c.say("")
		}
		c.say("%s  %s", o.Code, o.Name)
		limit := func(n *float64) string {
			if n == nil {
				return "none"
			}
			return number(*n)
		}
		for _, line := range [][2]string{
			{"teacher", o.Teacher}, {"time", when(o.Slots)}, {"room", strings.Join(o.Room, ", ")},
			{"credits", strings.Join(strings.Fields(number(o.Credit)+" "+terms[o.Req]+" "+terms[o.Term]), ", ")}, {"dimension", o.Dim},
			{"seats", fmt.Sprintf("%s; %s registered, limit %s (first round %s)", seats(o.Course), number(o.Enrolled), limit(o.Cap), limit(o.Cap0))},
			{"labels", strings.Join(o.Tags, ", ")}, {"notes", strings.Join(o.Note, " / ")}, {"status", o.marks()},
			{"comment", strings.ReplaceAll(o.Comment, "\n", " / ")},
		} {
			if line[1] != "" {
				c.say("  %-10s%s", line[0], line[1])
			}
		}
	}
	return nil
}

func (c *command) star(name string, codes []string) error {
	if len(codes) == 0 {
		return usageError(name + " needs a course code")
	}
	names := make([]string, len(codes))
	if name == "star" {
		// The planner takes any code, so a misspelt one has to be found here, before anything is changed.
		for i, code := range codes {
			answer, err := c.call("GET", coursePath("courses/", code), nil)
			var o Course
			if err == nil {
				err = json.Unmarshal(answer, &o)
			}
			if err != nil {
				return err
			}
			names[i] = "  " + o.Name
		}
	}
	var answer []byte
	for i, code := range codes {
		var err error
		if answer, err = c.call("PUT", coursePath("stars/", code), fmt.Appendf(nil, `{"starred":%t}`, name == "star")); err != nil {
			return err
		}
		if !c.json {
			c.say("%s %s%s", map[string]string{"star": "Starred", "unstar": "No star on"}[name], strings.ToUpper(code), names[i])
		}
	}
	if c.json {
		_, err := c.read(answer, nil)
		return err
	}
	return nil
}

func (c *command) class(words []string) error {
	if len(words) != 2 {
		return usageError("class needs a department and a year, such as CS 1")
	}
	if !c.json {
		c.note("Asking the school, unless today's list is saved. This can take 10 seconds...")
	}
	var list Class
	if done, err := c.get("POST", coursePath("classes/", words[0])+"/"+url.PathEscape(words[1]), &list); done || err != nil {
		return err
	}
	var all Catalog
	if _, err := c.get("GET", "catalog", &all); err != nil {
		return err
	}
	rows := [][]string{}
	for _, code := range list.Courses {
		if o := all.find(code); o != nil {
			rows = append(rows, courseRow(o, ""))
		} else {
			rows = append(rows, []string{code, "", "", "", "not in this semester's data"})
		}
	}
	c.table(rows)
	if len(list.Others) > 0 {
		c.say("Listed by name only: %s", strings.Join(list.Others, "、"))
	}
	c.say("%s for %s, year %s. List from %s", count(len(rows), "course"), list.Dept, list.Year, shortTime(list.AsOf))
	return nil
}

func (c *command) grades(codes []string) error {
	if len(codes) == 0 {
		var saved struct {
			Token  bool
			Grades map[string]*Grades
		}
		if done, err := c.get("GET", "grades", &saved); done || err != nil {
			return err
		}
		codes = slices.Sorted(maps.Keys(saved.Grades))
		for _, code := range codes {
			c.showGrades(code, saved.Grades[code])
		}
		if len(codes) == 0 {
			c.say("No grades are saved yet")
		}
		if !saved.Token {
			c.say("There is no myNTUST token. Add one in the page, in the details of a course")
		}
		return nil
	}
	for _, code := range codes {
		var answer struct {
			Code   string
			Grades *Grades
		}
		if done, err := c.get("POST", coursePath("grades/", code), &answer); err != nil {
			return err
		} else if !done {
			c.showGrades(answer.Code, answer.Grades)
		}
	}
	return nil
}

func (c *command) showGrades(code string, g *Grades) {
	if g == nil {
		c.say("%s  myNTUST has no grades for it", code)
		return
	}
	who := g.Teacher
	if !g.SameTeacher {
		who += " (not this semester's teacher)"
	}
	spread := []string{}
	for _, score := range []string{"A+", "A", "A-", "B+", "B", "B-", "C+", "C", "C-", "D", "E", "X"} {
		if n := g.Distribution[score]; n > 0 {
			spread = append(spread, fmt.Sprintf("%s %d", score, n))
		}
	}
	c.say("%s  GPA %.2f, %s, semester %s, %s", code, g.GPA, count(g.Students, "student"), g.Semester, who)
	c.say("  %s", strings.Join(spread, ", "))
}

func (c *command) plan(args []string) error {
	at, growth, apply := 0, 0, false
	words, err := c.parse(args, func(f *flag.FlagSet) {
		f.IntVar(&at, "at", 0, "")
		f.IntVar(&growth, "growth", usualGrowth, "")
		f.BoolVar(&apply, "apply", false, "")
		c.sheetFlags(f)
	})
	if err == nil {
		err = c.checkSheet()
	}
	if err != nil {
		return err
	}
	action, codes := "", []string{}
	if len(words) > 0 {
		action = words[0]
		for _, code := range words[1:] {
			codes = append(codes, strings.ToUpper(code))
		}
	}
	switch {
	case !slices.Contains([]string{"", "add", "remove", "rank", "unrank", "set", "odds"}, action):
		return usageError(fmt.Sprintf("unknown command \"plan %s\"", action))
	case c.csv && action != "":
		return usageError("-csv goes with plan alone")
	case (apply || growth != usualGrowth) && action != "odds":
		return usageError("-growth or -apply goes with plan odds")
	case action == "odds" && len(codes) > 0:
		return usageError("plan odds takes no course codes")
	case at != 0 && action != "rank":
		return usageError("-at goes with plan rank")
	case action == "rank" && len(codes) != 1:
		return usageError("plan rank needs one course code")
	case action == "set" && len(codes) > 0:
		return usageError("plan set reads the timetable from its input")
	case action != "" && action != "set" && action != "odds" && len(codes) == 0:
		return usageError("plan " + action + " needs a course code")
	}
	switch action {
	case "odds":
		return c.odds(growth, apply)
	case "add":
		return c.add(codes)
	case "remove":
		return c.change(func(p *Plan, _ *table) error {
			for _, code := range codes {
				if !slices.Contains(p.Courses, code) {
					return fmt.Errorf("%s is not in the timetable", code)
				}
				p.Courses, p.Wishes = without(p.Courses, code), without(p.Wishes, code)
			}
			return nil
		})
	case "rank":
		return c.change(func(p *Plan, _ *table) error { return rank(p, codes[0], at) })
	case "unrank":
		return c.change(func(p *Plan, _ *table) error {
			for _, code := range codes {
				if !slices.Contains(p.Wishes, code) {
					return fmt.Errorf("%s is not a ranked choice", code)
				}
				p.Wishes = without(p.Wishes, code)
			}
			return nil
		})
	case "set":
		body, err := io.ReadAll(c.in)
		if err != nil {
			return err
		}
		answer, err := c.call("PUT", "plan", body)
		if err != nil {
			return err
		}
		return c.showPlan(answer)
	}
	if c.csv {
		return c.sheet("plan.csv")
	}
	answer, err := c.call("GET", "plan", nil)
	if err != nil {
		return err
	}
	return c.showPlan(answer)
}

// odds shows the chances of the ranked choices and a better order, and with apply it saves that order.
func (c *command) odds(growth int, apply bool) error {
	path := "plan/odds?growth=" + strconv.Itoa(growth)
	if !apply {
		answer, err := c.call("GET", path, nil)
		if err != nil {
			return err
		}
		return c.showOdds(answer)
	}
	var v oddsView
	answer, err := c.call("GET", path, nil)
	if err == nil {
		err = json.Unmarshal(answer, &v)
	}
	if err != nil {
		return err
	}
	if v.Suggestion == nil {
		c.note("There is nothing to change: no better order was found")
		return nil
	}
	return c.change(func(p *Plan, _ *table) error {
		for _, code := range p.Wishes {
			if !slices.Contains(v.Suggestion.Wishes, code) {
				return errors.New("the ranked choices have just changed; ask again")
			}
		}
		for _, code := range v.Suggestion.Wishes {
			if !slices.Contains(p.Courses, code) {
				p.Courses = append(p.Courses, code)
			}
		}
		p.Wishes = v.Suggestion.Wishes
		return nil
	})
}

// likely says a chance only as exactly as it can be known.
func likely(p float64) string {
	switch {
	case p >= 0.975:
		return "over 95%"
	case p < 0.025:
		return "under 5%"
	}
	return fmt.Sprintf("about %d%%", int(p*20+0.5)*5)
}

func (c *command) showOdds(answer []byte) error {
	var v oddsView
	if done, err := c.read(answer, &v); done || err != nil {
		return err
	}
	if len(v.Subjects) == 0 {
		c.say("There are no ranked choices, so there is nothing to draw")
		return nil
	}
	names, err := c.named(slices.Concat(v.Subjects, v.suggested()))
	if err != nil {
		return err
	}
	c.say("Estimated chances if %d%% more register. Numbers as of %s.", v.Growth, shortTime(v.AsOf))
	c.showSubjects(v.Subjects, names, nil)
	if v.Suggestion == nil {
		c.say("No better order was found.")
	} else {
		c.say("")
		c.say("Suggested order; \"plan odds -apply\" saves it:")
		c.showSubjects(v.Suggestion.Subjects, names, v.Suggestion.Added)
	}
	c.say("How other students rank a course is not known, so take these as a rough guide.")
	return nil
}

// named looks up the courses of these subjects.
func (c *command) named(all []subjectOdds) (map[string]*Course, error) {
	names := map[string]*Course{}
	for _, s := range all {
		for _, w := range s.Wishes {
			if names[w.Code] != nil {
				continue
			}
			answer, err := c.call("GET", coursePath("courses/", w.Code), nil)
			if err != nil {
				return nil, err
			}
			var o courseView
			if err := json.Unmarshal(answer, &o); err != nil {
				return nil, err
			}
			names[w.Code] = o.Course
		}
	}
	return names, nil
}

func (v *oddsView) suggested() []subjectOdds {
	if v.Suggestion == nil {
		return nil
	}
	return v.Suggestion.Subjects
}

func (c *command) showSubjects(all []subjectOdds, names map[string]*Course, added []*Course) {
	rows := [][]string{}
	for _, s := range all {
		weak := ""
		if s.Weak {
			weak = "weak"
		}
		rows = append(rows, []string{s.Subject, likely(s.Chance), weak})
		for _, w := range s.Wishes {
			o, note := names[w.Code], ""
			limit := "no limit"
			if o.Cap0 != nil {
				limit = "limit " + number(*o.Cap0)
			}
			switch {
			case w.Why == "clash":
				note = "cannot be won: clashes with " + w.With
			case w.Why == "limit":
				note = fmt.Sprintf("not drawn: only %d choices count", maxWishes)
			case slices.ContainsFunc(added, func(o *Course) bool { return o.Code == w.Code }):
				note = "new"
			}
			rows = append(rows, []string{fmt.Sprintf("  志願 %d", w.Rank), likely(w.Chance), w.Code, when(o.Slots), o.Name, o.Teacher, number(o.Enrolled) + " registered, " + limit, note})
		}
	}
	c.table(rows)
}

func without(codes []string, code string) []string {
	return slices.DeleteFunc(slices.Clone(codes), func(o string) bool { return o == code })
}

func rank(p *Plan, code string, at int) error {
	switch {
	case !slices.Contains(p.Courses, code):
		return fmt.Errorf("%s is not in the timetable; add it first", code)
	case slices.Contains(p.Required, code):
		return fmt.Errorf("%s is a required class that the school has already given, so it cannot be ranked", code)
	}
	p.Wishes = without(p.Wishes, code)
	last := len(p.Wishes) + 1
	if at == 0 {
		at = last
	}
	if at < 1 || at > last {
		return fmt.Errorf("-at must be from 1 to %d", last)
	}
	p.Wishes = slices.Insert(p.Wishes, at-1, code)
	return nil
}

// add follows the page: a course that could only be a backup joins the ranking.
func (c *command) add(codes []string) error {
	courses := []*Course{}
	for _, code := range codes {
		// The API would save an unknown code, which here is most likely a typing mistake.
		answer, err := c.call("GET", coursePath("courses/", code), nil)
		if err != nil {
			return err
		}
		var o courseView
		if err := json.Unmarshal(answer, &o); err != nil {
			return err
		}
		courses = append(courses, o.Course)
	}
	ranked, had := map[string]int{}, map[string]bool{}
	err := c.change(func(p *Plan, t *table) error {
		clear(ranked)
		clear(had)
		for _, o := range courses {
			if slices.Contains(p.Courses, o.Code) {
				had[o.Code] = true
				continue
			}
			if t.canBackUp(o) {
				p.Wishes = append(p.Wishes, o.Code)
				t.rank[o.Code] = len(p.Wishes)
				ranked[o.Code] = len(p.Wishes)
			}
			p.Courses = append(p.Courses, o.Code)
			t.courses = append(t.courses, o)
		}
		return nil
	})
	if err == nil {
		for _, o := range courses {
			if n := ranked[o.Code]; n > 0 {
				c.note("%s is now 志願 %d, as a backup for another choice", o.Code, n)
			} else if had[o.Code] {
				c.note("%s was already in the timetable", o.Code)
			}
		}
	}
	return err
}

// change applies edit to the current timetable. If someone else changes it at the same moment, edit is applied again
// to their version.
func (c *command) change(edit func(*Plan, *table) error) error {
	answer, err := c.call("GET", "plan", nil)
	if err != nil {
		return err
	}
	for range 4 {
		var now planView
		if err := json.Unmarshal(answer, &now); err != nil {
			return err
		}
		if now.Plan == nil {
			return errors.New("the planner sent no timetable")
		}
		t := &table{rank: map[string]int{}}
		for i, code := range now.Wishes {
			t.rank[code] = i + 1
		}
		for _, o := range now.Details {
			t.courses = append(t.courses, o.Course)
		}
		if err := edit(now.Plan, t); err != nil {
			return err
		}
		// Without required, the planner keeps it as it is.
		body, err := json.Marshal(map[string]any{"semester": now.Semester, "rev": now.Rev, "courses": now.Courses, "wishes": now.Wishes})
		if err != nil {
			return err
		}
		saved, err := c.call("PUT", "plan", body)
		var refused *apiError
		if errors.As(err, &refused) && refused.status == http.StatusConflict {
			var newer struct{ Plan json.RawMessage }
			if err := json.Unmarshal(refused.body, &newer); err != nil {
				return err
			}
			answer = newer.Plan
			continue
		}
		if err != nil {
			return err
		}
		return c.showPlan(saved)
	}
	return errors.New("the timetable keeps changing; try again")
}

func (c *command) showPlan(answer []byte) error {
	var p planView
	if done, err := c.read(answer, &p); done || err != nil {
		return err
	}
	if p.Plan == nil {
		return errors.New("the planner sent no timetable")
	}
	c.say("Semester %s: %s, credits: %s", p.Semester, count(len(p.Courses), "course"), number(p.Summary.Credits))
	slices.SortStableFunc(p.Details, func(a, b courseView) int { return p.place(a.Code) - p.place(b.Code) })
	rows := [][]string{}
	for _, o := range p.Details {
		kind, note := "", ""
		if o.Wish > 0 {
			kind = fmt.Sprintf("志願 %d", o.Wish)
		} else if slices.Contains(p.Required, o.Code) {
			kind = "必修課"
		}
		if i := slices.IndexFunc(p.Summary.Backups, func(b backup) bool { return b.Code == o.Code }); i >= 0 {
			note = "backup for " + p.Summary.Backups[i].For
		}
		rows = append(rows, append([]string{kind}, courseRow(o.Course, note)...))
	}
	c.table(rows)
	for _, x := range p.Summary.Clashes {
		c.say("Clash: %s and %s, %s", x.Codes[0], x.Codes[1], when(x.Slots))
	}
	if len(p.Summary.Unknown) > 0 {
		c.say("Not in this semester's data: %s", strings.Join(p.Summary.Unknown, ", "))
	}
	return nil
}

// place orders the timetable as the page does: ranked choices, then other courses, then required classes.
func (p *planView) place(code string) int {
	if i := slices.Index(p.Wishes, code); i >= 0 {
		return i
	}
	if slices.Contains(p.Required, code) {
		return maxCourses + 1
	}
	return maxCourses
}

func coursePath(path, code string) string { return path + url.PathEscape(strings.ToUpper(code)) }

// marks says how a course relates to the timetable.
func (o *courseView) marks() string {
	marks := []string{}
	if o.Wish > 0 {
		marks = append(marks, fmt.Sprintf("志願 %d", o.Wish))
	} else if o.Planned {
		marks = append(marks, "in the timetable")
	}
	if o.Starred {
		marks = append(marks, "starred")
	}
	if len(o.Clashes) > 0 {
		marks = append(marks, "clashes with "+strings.Join(o.Clashes, ", "))
	}
	if o.CanBackUp {
		marks = append(marks, "could be a backup")
	}
	if o.Closed {
		marks = append(marks, "students cannot register themselves")
	}
	return strings.Join(marks, "; ")
}

func courseRow(o *Course, note string) []string {
	row := []string{o.Code, seats(o), number(o.Credit) + " cr", when(o.Slots), o.Name, o.Teacher}
	if note != "" {
		row = append(row, "["+note+"]")
	}
	return row
}

func seats(o *Course) string {
	switch left := o.left(); {
	case left == nil:
		return "no limit"
	case *left <= 0:
		return "full"
	default:
		return number(*left) + " left"
	}
}

func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprint(n, " ", what)
}

// terms spells out the school's one-character marks as the page does.
var terms = map[string]string{"必": "必修", "選": "選修", "半": "半學年", "全": "全學年"}

func number(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func shortTime(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return s
}

// runs joins consecutive periods on a day, as the first and the last of each run.
func runs(slots []string) [][2]string {
	out := [][2]string{}
	for i := 0; i < len(slots); {
		j := i
		for j+1 < len(slots) && slots[j+1][0] == slots[i][0] && slices.Index(periods, slots[j+1][1:]) == slices.Index(periods, slots[j][1:])+1 {
			j++
		}
		out, i = append(out, [2]string{slots[i], slots[j]}), j+1
	}
	return out
}

// when writes periods in the form of the slots filter, with ranges: W3-4 FA.
func when(slots []string) string {
	said := []string{}
	for _, r := range runs(slots) {
		if r[0] != r[1] {
			r[0] += "-" + r[1][1:]
		}
		said = append(said, r[0])
	}
	return strings.Join(said, " ")
}

func (c *command) say(format string, args ...any) {
	fmt.Fprintln(c.out, strings.TrimRight(clean(fmt.Sprintf(format, args...)), " "))
}

func (c *command) note(format string, args ...any) {
	fmt.Fprintln(c.errOut, clean(fmt.Sprintf(format, args...)))
}

// clean drops control characters. Course text comes from others, and in a terminal they can do more than show text.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf) {
			return -1
		}
		return r
	}, s)
}

// table prints rows in columns that line up.
func (c *command) table(rows [][]string) {
	widest := []int{}
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widest) {
				widest = append(widest, 0)
			}
			widest[i] = max(widest[i], columns(clean(cell)))
		}
	}
	for _, row := range rows {
		var line strings.Builder
		for i, cell := range row {
			if widest[i] > 0 {
				line.WriteString(cell + strings.Repeat(" ", widest[i]-columns(clean(cell))+2))
			}
		}
		c.say("%s", line.String())
	}
}

// columns is the width of text in a terminal, where Chinese characters take two.
func columns(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r >= 0x1100 && r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf || r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff ||
			r >= 0xfe30 && r <= 0xfe6f || r >= 0xff00 && r <= 0xff60 || r >= 0xffe0 && r <= 0xffe6 || r >= 0x1f300 && r <= 0x3fffd {
			n++
		}
	}
	return n
}
