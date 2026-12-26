package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Plan is the timetable for one semester. Wishes are the courses that are ranked choices, first choice first;
// every other course is settled. Required are the settled ones that the school has already given the student.
type Plan struct {
	Semester string   `json:"semester"`
	Rev      int      `json:"rev"` // goes up with every change; 0 means nothing has been saved
	Courses  []string `json:"courses"`
	Wishes   []string `json:"wishes"`
	Required []string `json:"required"` // nil in a change means as before
}

const maxCourses = 200

func (p *Plan) check() error {
	if len(p.Courses) > maxCourses {
		return fmt.Errorf("more than %d courses", maxCourses)
	}
	for i, code := range p.Courses {
		if !codeForm.MatchString(code) {
			return fmt.Errorf("%q is not a course code", code)
		}
		if slices.Contains(p.Courses[:i], code) {
			return fmt.Errorf("%s is listed twice in courses", code)
		}
	}
	for i, code := range p.Wishes {
		if !slices.Contains(p.Courses, code) {
			return fmt.Errorf("%s is in wishes but not in courses", code)
		}
		if slices.Contains(p.Wishes[:i], code) {
			return fmt.Errorf("%s is listed twice in wishes", code)
		}
	}
	for i, code := range p.Required {
		if !slices.Contains(p.Courses, code) {
			return fmt.Errorf("%s is in required but not in courses", code)
		}
		if slices.Contains(p.Wishes, code) {
			return fmt.Errorf("%s is in both required and wishes", code)
		}
		if slices.Contains(p.Required[:i], code) {
			return fmt.Errorf("%s is listed twice in required", code)
		}
	}
	return nil
}

// planFiles keeps each semester's plan in its own JSON file, and the user's comments in another.
type planFiles struct {
	dir string
	mu  sync.Mutex
}

func (f *planFiles) path(semester string) string {
	return filepath.Join(f.dir, "plan-"+semester+".json")
}

func (f *planFiles) load(semester string) (*Plan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read(semester)
}

func (f *planFiles) read(semester string) (*Plan, error) {
	p := &Plan{Semester: semester, Courses: []string{}, Wishes: []string{}, Required: []string{}}
	b, err := os.ReadFile(f.path(semester))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err == nil {
		err = json.Unmarshal(b, p)
	}
	if err == nil {
		err = p.check()
	}
	if err != nil {
		// Never treat a damaged file as an empty plan, or the next change would replace it.
		return nil, fmt.Errorf("cannot read %s: %w", f.path(semester), err)
	}
	p.Semester = semester
	return p, nil
}

// errStale means that the plan has changed since the version a change was based on.
var errStale = errors.New("the timetable has changed since that rev")

// save stores next if it is based on the current version. It returns the version now in the file.
func (f *planFiles) save(next *Plan) (*Plan, error) {
	if err := next.check(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now, err := f.read(next.Semester)
	if err != nil {
		return nil, err
	}
	if next.Rev != now.Rev {
		return now, errStale
	}
	required := next.Required
	if required == nil {
		required = slices.DeleteFunc(slices.Clone(now.Required), func(code string) bool {
			return !slices.Contains(next.Courses, code) || slices.Contains(next.Wishes, code)
		})
	}
	if now.Rev > 0 && slices.Equal(next.Courses, now.Courses) && slices.Equal(next.Wishes, now.Wishes) && slices.Equal(required, now.Required) {
		return now, nil
	}
	saved := &Plan{
		Semester: next.Semester,
		Rev:      now.Rev + 1,
		Courses:  append([]string{}, next.Courses...),
		Wishes:   append([]string{}, next.Wishes...),
		Required: append([]string{}, required...),
	}
	b, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return nil, err
	}
	return saved, replaceFile(f.path(next.Semester), append(b, '\n'))
}

// table is a plan looked up in a catalog. Its rules are the same as the page's.
type table struct {
	courses []*Course // the planned courses that are in the catalog
	rank    map[string]int
	unknown []string

	comments map[string]string // by course code
}

func (c *Catalog) lay(p *Plan) *table {
	t := &table{rank: map[string]int{}, unknown: []string{}}
	for i, code := range p.Wishes {
		t.rank[code] = i + 1
	}
	for _, code := range p.Courses {
		if course := c.find(code); course != nil {
			t.courses = append(t.courses, course)
		} else {
			t.unknown = append(t.unknown, code)
		}
	}
	return t
}

func (t *table) has(code string) bool {
	return slices.ContainsFunc(t.courses, func(c *Course) bool { return c.Code == code })
}

func shared(a, b *Course) []string {
	both := []string{}
	for _, s := range a.Slots {
		if slices.Contains(b.Slots, s) {
			both = append(both, s)
		}
	}
	return both
}

// rivals are two courses of which only one can be taken: they meet at the same time, or are sections of one
// course, which share the first seven characters of the code.
func rivals(a, b *Course) bool { return len(shared(a, b)) > 0 || a.Code[:7] == b.Code[:7] }

// clashes lists the planned courses that meet at the same time as c. Two ranked choices are alternatives, not a clash.
func (t *table) clashes(c *Course) []string {
	codes := []string{}
	for _, o := range t.courses {
		if o.Code != c.Code && len(shared(o, c)) > 0 && (t.rank[o.Code] == 0 || t.rank[c.Code] == 0) {
			codes = append(codes, o.Code)
		}
	}
	return codes
}

// canBackUp reports whether an unplanned course could join the ranking as an alternative to one of the wishes.
func (t *table) canBackUp(c *Course) bool {
	return !t.has(c.Code) &&
		slices.ContainsFunc(t.courses, func(o *Course) bool { return t.rank[o.Code] > 0 && rivals(o, c) }) &&
		!slices.ContainsFunc(t.clashes(c), func(code string) bool { return t.rank[code] == 0 })
}

type backup struct {
	Code string `json:"code"`
	For  string `json:"for"`
}

type clash struct {
	Codes [2]string `json:"codes"`
	Slots []string  `json:"slots"`
}

// summary is the plan's outcome if every first choice comes through: a wish that rivals a settled course or an
// earlier wish waits as its backup and earns no credits.
type summary struct {
	Credits float64  `json:"credits"`
	Taken   []string `json:"taken"`
	Backups []backup `json:"backups"`
	Clashes []clash  `json:"clashes"`
	Unknown []string `json:"unknown"`
}

func (t *table) summary() summary {
	s := summary{Taken: []string{}, Backups: []backup{}, Clashes: []clash{}, Unknown: t.unknown}
	inOrder := slices.Clone(t.courses)
	slices.SortStableFunc(inOrder, func(a, b *Course) int { return t.rank[a.Code] - t.rank[b.Code] })
	var taken []*Course
	for _, c := range inOrder {
		i := -1
		if t.rank[c.Code] > 0 {
			i = slices.IndexFunc(taken, func(o *Course) bool { return rivals(o, c) })
		}
		if i >= 0 {
			s.Backups = append(s.Backups, backup{c.Code, taken[i].Code})
			continue
		}
		taken = append(taken, c)
		s.Taken = append(s.Taken, c.Code)
		s.Credits += c.Credit
	}
	for i, a := range t.courses {
		for _, b := range t.courses[i+1:] {
			if slots := shared(a, b); len(slots) > 0 && (t.rank[a.Code] == 0 || t.rank[b.Code] == 0) {
				s.Clashes = append(s.Clashes, clash{[2]string{a.Code, b.Code}, slots})
			}
		}
	}
	return s
}
