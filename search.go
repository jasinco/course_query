package main

import (
	"cmp"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func (c *Catalog) find(code string) *Course {
	if i := slices.IndexFunc(c.Courses, func(o *Course) bool { return o.Code == code }); i >= 0 {
		return c.Courses[i]
	}
	return nil
}

// fold gives both sides of a text match the same width, case and 臺/台 spelling. frontend/src/catalog.ts does the same.
func fold(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.Map(narrow, s))), " ")
}

func narrow(r rune) rune {
	switch {
	case r >= '！' && r <= '～':
		return r - '！' + '!'
	case r == '臺':
		return '台'
	}
	return r
}

// word is one part of a search: text that is already folded, or a regular expression.
type word struct {
	text    string
	pattern *regexp.Regexp
}

func (w word) in(key string) bool {
	if w.pattern != nil {
		return w.pattern.MatchString(key)
	}
	return strings.Contains(key, w.text)
}

// nextWord takes a regular expression between slashes, which may have spaces in it, or else everything up to a space.
var nextWord = regexp.MustCompile(`^(?:/(.+?)/|[^\s\p{Z}]+)(?:[\s\p{Z}]+|$)`)

// readWords splits what was searched for. frontend/src/search.ts does the same.
func readWords(s string) ([]word, error) {
	var words []word
	for s = strings.TrimSpace(s); s != ""; {
		m := nextWord.FindStringSubmatch(s)
		if m == nil {
			return nil, fmt.Errorf("cannot be read")
		}
		s = s[len(m[0]):]
		if m[1] == "" {
			for _, text := range strings.Fields(fold(m[0])) {
				words = append(words, word{text: text})
			}
			continue
		}
		pattern, err := readPattern(m[1])
		if err != nil {
			return nil, fmt.Errorf("/%s/ is not a regular expression that works here: %w", m[1], err)
		}
		words = append(words, word{pattern: pattern})
	}
	return words, nil
}

// readPattern compiles a regular expression for folded text. Lowering its case would turn \D into \d, so it ignores
// case instead. A full-width sign such as （ stands for itself, not for the operator that it is folded to.
func readPattern(s string) (*regexp.Regexp, error) {
	var b strings.Builder
	for _, r := range s {
		if n := narrow(r); n != r {
			b.WriteString(regexp.QuoteMeta(string(n)))
		} else {
			b.WriteRune(r)
		}
	}
	if _, err := regexp.Compile(b.String()); err != nil {
		return nil, fmt.Errorf("%s", strings.TrimPrefix(err.Error(), "error parsing regexp: "))
	}
	return regexp.Compile("(?i)" + b.String())
}

// level follows NTUST course numbers: a third digit of 5 to 9 is graduate, except in EP, where it is a serial.
func (c *Course) level() string {
	if c.Code[2] >= '5' && c.Code[2] <= '9' && c.Code[:2] != "EP" {
		return "gr"
	}
	return "ug"
}

// left is the number of free seats, below zero if the course is over its limit and nil if it has none.
func (c *Course) left() *float64 {
	if c.Cap == nil {
		return nil
	}
	n := *c.Cap - c.Enrolled
	return &n
}

const days = "MTWRFSU"

var periods = []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "A", "B", "C", "D"}

// first orders courses by the start of the week. Those without a time come last.
func (c *Course) first() int {
	at := 999
	for _, s := range c.Slots {
		at = min(at, strings.Index(days, s[:1])*20+slices.Index(periods, s[1:]))
	}
	return at
}

// match reports how well a course fits the search words, 0 being best: by name, code, teacher, or department and
// notes. A word can also be a period, such as w3.
func (c *Course) match(words []word, dept string) (int, bool) {
	keys := []string{fold(c.Name), fold(c.Code), fold(c.Teacher), fold(dept + " " + strings.Join(c.Note, " "))}
	worst := 0
	for _, w := range words {
		i := slices.IndexFunc(keys, w.in)
		if i < 0 {
			if w.pattern != nil || !slices.Contains(c.Slots, strings.ToUpper(w.text)) {
				return 0, false
			}
			i = 0
		}
		worst = max(worst, i)
	}
	return worst, true
}

// query is a course search. Its zero value matches everything.
type query struct {
	words                    []word
	level, dept, dim, req    string
	credit                   *float64
	tags, slots              []string
	within, seats, open, fit bool
	starred                  bool
	sort                     string
	limit, offset            int
}

// readQuery reads the parameters of GET /api/courses. It refuses what it does not know, so that a misspelt filter
// is not taken for a wide search.
func readQuery(values url.Values, c *Catalog) (*query, error) {
	q := &query{limit: 20}
	for name, list := range values {
		if len(list) > 1 && name != "tag" {
			return nil, fmt.Errorf("%s is given more than once", name)
		}
		v, err := list[0], error(nil)
		oneOf := func(field *string, allowed ...string) {
			if *field = v; !slices.Contains(allowed, v) {
				err = fmt.Errorf("must be one of %s", strings.Join(allowed, ", "))
			}
		}
		number := func(field *int, least, most int) {
			if *field, err = strconv.Atoi(v); err != nil || *field < least || *field > most {
				err = fmt.Errorf("must be a whole number from %d to %d", least, most)
			}
		}
		flag := func(field *bool) {
			var word string
			oneOf(&word, "true", "false")
			*field = word == "true"
		}
		switch name {
		case "q":
			q.words, err = readWords(v)
		case "level":
			oneOf(&q.level, "ug", "gr")
		case "dept":
			if q.dept = v; !hasKey(c.Depts, v) {
				err = fmt.Errorf("%q has no courses; see depts in /api/catalog", v)
			}
		case "dim":
			oneOf(&q.dim, "A", "B", "C", "D", "E", "F", "any")
		case "req":
			oneOf(&q.req, "必", "選")
		case "credit":
			var n float64
			if n, err = strconv.ParseFloat(v, 64); err != nil {
				err = fmt.Errorf("must be a number")
			}
			q.credit = &n
		case "tag":
			for _, t := range list {
				if !slices.Contains(c.Tags, t) {
					err = fmt.Errorf("must be one of %s", strings.Join(c.Tags, ", "))
				}
			}
			q.tags = list
		case "slots":
			for s := range strings.SplitSeq(strings.ToUpper(v), ",") {
				if !slotForm.MatchString(s) {
					err = fmt.Errorf("%q is not a period such as W3 or FA", s)
				}
				q.slots = append(q.slots, s)
			}
		case "within":
			flag(&q.within)
		case "seats":
			flag(&q.seats)
		case "open":
			flag(&q.open)
		case "fit":
			flag(&q.fit)
		case "starred":
			flag(&q.starred)
		case "sort":
			oneOf(&q.sort, "left", "hot", "time", "credit")
		case "limit":
			number(&q.limit, 0, 200)
		case "offset":
			number(&q.offset, 0, math.MaxInt32)
		default:
			return nil, fmt.Errorf("unknown parameter %q; see /api", name)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return q, nil
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// search returns every match, best first, in the page's order.
func (c *Catalog) search(q *query, t *table) []*Course {
	type hit struct {
		rank int
		*Course
	}
	var hits []hit
	for _, o := range c.Courses {
		left := o.left()
		switch {
		case q.level != "" && o.level() != q.level,
			q.dept != "" && o.Code[:2] != q.dept,
			q.dim == "any" && o.Dim == "",
			q.dim != "" && q.dim != "any" && o.Dim != q.dim,
			q.req != "" && o.Req != q.req,
			q.credit != nil && o.Credit != *q.credit,
			q.seats && left != nil && *left <= 0,
			q.open && o.Closed,
			q.starred && !slices.Contains(t.personal.stars.Stars, o.Code),
			slices.ContainsFunc(q.tags, func(tag string) bool { return !slices.Contains(o.Tags, tag) }),
			q.fit && !t.has(o.Code) && t.taken(o) && !t.canBackUp(o),
			len(q.slots) > 0 && !o.meets(q.slots, q.within):
			continue
		}
		if rank, ok := o.match(q.words, c.Depts[o.Code[:2]]); ok {
			hits = append(hits, hit{rank, o})
		}
	}
	seats := func(o *Course) float64 {
		if left := o.left(); left != nil {
			return *left
		}
		return math.Inf(1)
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		by := a.rank - b.rank
		switch q.sort {
		case "left":
			by = cmp.Compare(seats(b.Course), seats(a.Course))
		case "hot":
			by = cmp.Compare(b.Enrolled, a.Enrolled)
		case "time":
			by = a.first() - b.first()
		case "credit":
			by = cmp.Compare(b.Credit, a.Credit)
		}
		return cmp.Or(by, strings.Compare(a.Code, b.Code))
	})
	courses := make([]*Course, len(hits))
	for i, h := range hits {
		courses[i] = h.Course
	}
	return courses
}

// taken reports whether any planned course meets at the same time as c.
func (t *table) taken(c *Course) bool {
	return slices.ContainsFunc(t.courses, func(o *Course) bool { return len(shared(o, c)) > 0 })
}

// meets reports whether a course has a period among slots, or with all set, has all of its periods there.
func (c *Course) meets(slots []string, all bool) bool {
	in := func(s string) bool { return slices.Contains(slots, s) }
	if all {
		return len(c.Slots) > 0 && !slices.ContainsFunc(c.Slots, func(s string) bool { return !in(s) })
	}
	return slices.ContainsFunc(c.Slots, in)
}
