package main

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

/*
The school draws the ranked choices (志願) of the first round in this way, as its computer centre explained in 2019:

  - It draws every course for those who ranked it first, then for those who ranked it second, and so on. A course that
    has room for everyone at a rank takes them all, and one that is full is not drawn again.
  - Whoever won with one rank comes after the others at the next rank, and only there.
  - A choice is not drawn if it meets at the time of a course already won, once the credits are used up, or if it is a
    second PE class or a fourth course of general education.

What nobody can know is how the other students rank a course. The odds are therefore an average over scenes, from one
where nearly everyone puts it first to one where it is spread over long lists.
*/
const (
	maxWishes   = 20
	maxCredits  = 25
	maxGeneral  = 3
	winners     = 0.5  // of the others at a rank, how many won with the one before
	weakBelow   = 0.85 // a subject below this gets suggestions
	worthAdding = 0.05 // what a suggested course must add to the chance of its subject
	maxAdded    = 3    // suggested courses for each subject
)

// growths are how many more may still register, in percent, each with the factors that its scenes take.
var growths = map[int][]float64{0: {1}, 30: {1, 1.3, 1.7}, 100: {1.5, 2, 2.5}}

const usualGrowth = 30

// scene is one guess about the other students.
type scene struct {
	growth        float64
	share, before [maxWishes]float64 // of those who registered for a course: at this rank, and at an earlier one
}

func scenes(growth int) []scene {
	var all []scene
	for _, g := range growths[growth] {
		for _, long := range []float64{1, 1.5, 2, 3, 4, 6} {
			s, sum := scene{growth: g}, 0.0
			for r := range s.share {
				s.share[r] = math.Exp(-float64(r) / long)
				sum += s.share[r]
			}
			sofar := 0.0
			for r := range s.share {
				s.share[r] /= sum
				s.before[r] = sofar
				sofar += s.share[r]
			}
			all = append(all, s)
		}
	}
	return all
}

// chance is that of winning a place in c with rank r, counted from 0, if it is drawn. after says that the choice
// before it was won.
func (s *scene) chance(c *Course, r int, after bool) float64 {
	if c.Cap0 == nil {
		return 1
	}
	// How many of the others are at a rank varies, which matters when a course is only just full.
	others, all := c.Enrolled*s.growth, 0.0
	spread := func(mean, share float64) float64 { return math.Sqrt(mean * (1 - share)) }
	before, here := others*s.before[r], others*s.share[r]
	for _, x := range bell {
		left := *c.Cap0 - max(0, before+x.at*spread(before, s.before[r]))
		if left <= 0 {
			continue
		}
		for _, y := range bell {
			first, late := max(0, here+y.at*spread(here, s.share[r])), 0.0
			if r > 0 {
				late = first * winners
				first -= late
			}
			p := left / (first + 1)
			if after {
				p = (left - first) / (late + 1)
			}
			all += x.weight * y.weight * max(0, min(1, p))
		}
	}
	return all
}

// bell stands for a normal distribution by five of its points.
var bell = []struct{ at, weight float64 }{{-2.85697, 0.011257}, {-1.35563, 0.222076}, {0, 0.533334}, {1.35563, 0.222076}, {2.85697, 0.011257}}

// subject is what a course counts towards, so that another course can stand in for it.
func (c *Course) subject() (key, name string) {
	switch {
	case strings.HasPrefix(c.Code, "PE"):
		return "體育", "體育"
	case slices.Contains(c.Note, "國文領域"):
		return "國文", "國文"
	case slices.Contains(c.Note, "多元英文必修課程"), strings.HasPrefix(c.Code, "CC10") && c.module() != "":
		return "英文", "英文"
	case c.Dim != "":
		return "通識" + c.Dim, "通識 " + c.Dim + " 向度"
	}
	return c.Code[:7], c.Name
}

// module is the level of an English course.
func (c *Course) module() string {
	for _, n := range c.Note {
		if strings.HasSuffix(n, "模組課程") {
			return n
		}
	}
	return ""
}

// standsIn reports whether a student who wants c could take o instead.
func standsIn(o, c *Course) bool {
	a, _ := o.subject()
	b, _ := c.subject()
	switch {
	case a != b || o.level() != c.level():
		return false
	case a == "國文":
		return o.Name == c.Name // the others are for another year or half
	case a == "英文":
		return o.Code[:2] == c.Code[:2] && o.module() == c.module() && (o.Name == c.Name || !strings.HasPrefix(c.Code, "CC"))
	}
	return true
}

// department is the student's own: the one with the most required courses, or settled ones if none are known to be
// required. It is empty if there are only courses for everyone.
func department(p *Plan) string {
	codes, count, most := p.Required, map[string]int{}, ""
	if len(codes) == 0 {
		codes = slices.DeleteFunc(slices.Clone(p.Courses), func(code string) bool { return slices.Contains(p.Wishes, code) })
	}
	for _, code := range codes {
		if dept := code[:2]; !slices.Contains(common, dept) {
			count[dept]++
		}
	}
	for _, code := range codes {
		if dept := code[:2]; count[dept] > count[most] {
			most = dept
		}
	}
	return most
}

// meantFor reports whether a course is offered by this department, or by a unit that teaches everyone and not with
// another college in mind. General education can also be offered by a department, and then it is only for its own.
func (c *Course) meantFor(dept string) bool {
	if from := c.Code[:2]; !slices.Contains(common, from) {
		return from == dept
	}
	for _, n := range c.Note {
		if strings.HasPrefix(n, "建議") && strings.HasSuffix(n, "學院學生修習") {
			for name, college := range advised {
				if strings.Contains(n, name) && college == colleges[dept] {
					return true
				}
			}
			return false
		}
	}
	return true
}

// excludes reports whether winning one of the two keeps the other from being drawn.
func excludes(a, b *Course) bool {
	return rivals(a, b) || strings.HasPrefix(a.Code, "PE") && strings.HasPrefix(b.Code, "PE")
}

// bet is a ranked choice. Its weight says how much winning it matters: half as much with every subject further down,
// and a little less with every other course of the subject that is wanted more.
type bet struct {
	*Course
	group, index int
	home         float64 // the place in the user's own order
	weight       float64
	dead         bool // it meets a settled course, so it is never drawn
}

type lottery struct {
	scenes  []scene
	settled []*Course
	credits float64
	odds    map[*Course][][maxWishes][2]float64 // by scene, rank, and whether the choice before was won
	pairs   map[[2]*Course]bool
}

func newLottery(growth int, settled []*Course) *lottery {
	l := &lottery{scenes: scenes(growth), settled: settled, odds: map[*Course][][maxWishes][2]float64{}, pairs: map[[2]*Course]bool{}}
	for _, c := range settled {
		l.credits += c.Credit
	}
	return l
}

func (l *lottery) chances(c *Course) [][maxWishes][2]float64 {
	table, ok := l.odds[c]
	if !ok {
		table = make([][maxWishes][2]float64, len(l.scenes))
		for i := range l.scenes {
			for r := range maxWishes {
				table[i][r] = [2]float64{l.scenes[i].chance(c, r, false), l.scenes[i].chance(c, r, true)}
			}
		}
		l.odds[c] = table
	}
	return table
}

func (l *lottery) excludes(a, b *Course) bool {
	k := [2]*Course{a, b}
	x, ok := l.pairs[k]
	if !ok {
		x = excludes(a, b)
		l.pairs[k] = x
	}
	return x
}

// blocked is a settled course at the time of c, or nil.
func (l *lottery) blocked(c *Course) *Course {
	if i := slices.IndexFunc(l.settled, func(o *Course) bool { return rivals(o, c) }); i >= 0 {
		return l.settled[i]
	}
	return nil
}

// state is what decides the rest of a draw. Only what still matters is set, so that most draws end up in the same few.
type state struct {
	out     uint32 // choices further down that will not be drawn
	won     uint32 // subjects that have a course and are still to come
	credits float64
	general int
	last    bool
}

type result struct {
	win   []float64       // the chance of ending up with each choice
	any   map[int]float64 // the chance of at least one course, by subject
	value float64
}

// draw works out every way that the draw of these choices can go.
func (l *lottery) draw(order []bet) result {
	res := result{win: make([]float64, len(order)), any: map[int]float64{}}
	order = order[:min(len(order), maxWishes)]
	var later [maxWishes]struct{ out, groups uint32 }
	credits, general := l.credits, 0
	for i, b := range order {
		credits += b.Credit
		if b.Dim != "" {
			general++
		}
		for j := i + 1; j < len(order); j++ {
			if l.excludes(b.Course, order[j].Course) {
				later[i].out |= 1 << j
			}
			later[i].groups |= 1 << order[j].group
		}
	}
	tight, many := credits > maxCredits, general > maxGeneral
	now, next := map[state]float64{}, map[state]float64{}
	each := 1 / float64(len(l.scenes))
	for s := range l.scenes {
		clear(now)
		now[state{credits: l.credits}] = each
		for i, b := range order {
			clear(next)
			chance, ahead := l.chances(b.Course)[s][i], ^uint32(0)<<(i+1)
			if l.blocked(b.Course) != nil {
				chance = [2]float64{}
			}
			for st, p := range now {
				odds := chance[0]
				if st.last {
					odds = chance[1]
				}
				if st.out&(1<<i) != 0 || tight && st.credits+b.Credit > maxCredits || many && b.Dim != "" && st.general == maxGeneral {
					odds = 0
				}
				if odds > 0 {
					had := st.won&(1<<b.group) != 0
					res.win[i] += p * odds
					if had {
						res.value += p * odds * b.weight / 4 // a second course of a subject is welcome, but less so
					} else {
						res.any[b.group] += p * odds
						res.value += p * odds * b.weight
					}
					w := state{out: (st.out | later[i].out) & ahead, won: (st.won | 1<<b.group) & later[i].groups, last: true}
					if tight {
						w.credits = st.credits + b.Credit
					}
					if many {
						w.general = st.general
						if b.Dim != "" {
							w.general++
						}
					}
					next[w] += p * odds
				}
				if odds < 1 {
					st.out, st.won, st.last = st.out&ahead, st.won&later[i].groups, false
					if !tight {
						st.credits = 0
					}
					next[st] += p * (1 - odds)
				}
			}
			now, next = next, now
		}
	}
	return res
}

// score is the value of an order, less a little for every choice that has overtaken another one: without a gain, the
// user's own order stays.
func (l *lottery) score(order []bet) float64 {
	cost := 0.0
	for i, a := range order {
		for _, b := range order[i+1:] {
			if a.home > b.home {
				cost += a.weight
			}
		}
	}
	return l.draw(order).value - 0.002*cost
}

func moved(order []bet, from, to int) []bet {
	next := slices.Delete(slices.Clone(order), from, from+1)
	return slices.Insert(next, to, order[from])
}

// keeps reports whether every subject still has its courses in the order that they are wanted, and what is never drawn
// comes last.
func keeps(order []bet) bool {
	for i, a := range order {
		for _, b := range order[i+1:] {
			if a.dead && !b.dead || a.group == b.group && a.index > b.index && a.dead == b.dead {
				return false
			}
		}
	}
	return true
}

// improve moves one choice after another to where it helps most, until nothing helps.
func (l *lottery) improve(order []bet) []bet {
	best := l.score(order)
	for range 2 * maxWishes {
		var better []bet
		for i := range order {
			for j := range order {
				if next := moved(order, i, j); i != j && keeps(next) {
					if s := l.score(next); s > best+1e-9 {
						best, better = s, next
					}
				}
			}
		}
		if better == nil {
			break
		}
		order = better
	}
	return order
}

// wager turns the ranked choices into bets, with the subjects in the order of their first choice.
func wager(wishes []*Course) (bets []bet, names []string) {
	groups, sizes := map[string]int{}, map[int]int{}
	for i, c := range wishes {
		key, name := c.subject()
		g, ok := groups[key]
		if !ok {
			g = len(groups)
			groups[key] = g
			names = append(names, name)
		}
		bets = append(bets, bet{Course: c, group: g, index: sizes[g], home: float64(i), weight: weight(g, sizes[g])})
		sizes[g]++
	}
	return bets, names
}

func weight(group, index int) float64 {
	return math.Pow(0.5, float64(group)) * max(0.5, 1-0.1*float64(index))
}

// strengthen adds courses to the subjects that are likely to be missed.
func (l *lottery) strengthen(order []bet, all []*Course) []bet {
	seen := map[int]bool{}
	var groups []int
	for _, b := range order {
		if !seen[b.group] {
			seen[b.group] = true
			groups = append(groups, b.group)
		}
	}
	slices.Sort(groups)
	for _, g := range groups {
		for range maxAdded {
			was := l.draw(order).any[g]
			if was >= weakBelow || len(order) >= maxWishes {
				break
			}
			var first bet
			last, size, home := -1, 0, 0.0
			for i, b := range order {
				if b.group == g {
					if b.index == 0 {
						first = b
					}
					size, home = size+1, max(home, b.home)
					if !b.dead {
						last = i
					}
				}
			}
			best, better := l.score(order), []bet(nil)
			for _, c := range l.candidates(first.Course, order, all, last+1) {
				b := bet{Course: c, group: g, index: size, home: home + 0.01, weight: weight(g, size)}
				end := last + 3
				if last < 0 {
					end = len(order) // nothing of the subject can be won yet, so it may belong anywhere
				}
				for at := last + 1; at <= min(end, len(order)); at++ {
					next := slices.Insert(slices.Clone(order), at, b)
					if s := l.score(next); s > best && keeps(next) && l.draw(next).any[g] >= was+worthAdding {
						best, better = s, next
					}
				}
			}
			if better == nil {
				break
			}
			order = better
		}
	}
	return order
}

// candidates are the most promising courses that can stand in for c, those of the same name first.
func (l *lottery) candidates(c *Course, order []bet, all []*Course, at int) []*Course {
	var some []*Course
	hope := map[*Course]float64{}
	for _, o := range all {
		if o.Closed || len(o.Slots) == 0 || o.Cap0 == nil && o.Cap != nil && o.Enrolled >= *o.Cap || !standsIn(o, c) || l.blocked(o) != nil ||
			slices.ContainsFunc(order, func(b bet) bool { return b.Code == o.Code }) || slices.ContainsFunc(l.settled, func(s *Course) bool { return s.Code == o.Code }) {
			continue
		}
		for s := range l.scenes {
			hope[o] += l.chances(o)[s][min(at, maxWishes-1)][0] / float64(len(l.scenes))
		}
		if o.Name == c.Name {
			hope[o] += 0.05
		}
		if slices.ContainsFunc(order, func(b bet) bool { return b.Dim != c.Dim && b.Name != c.Name && excludes(b.Course, o) }) {
			hope[o] -= 0.2 // it would cost another subject
		}
		some = append(some, o)
	}
	slices.SortStableFunc(some, func(a, b *Course) int {
		if hope[a] != hope[b] {
			if hope[a] > hope[b] {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Code, b.Code)
	})
	return some[:min(len(some), 8)]
}

// wishOdds is a ranked choice with the chance of ending up with it.
type wishOdds struct {
	Code   string  `json:"code"`
	Rank   int     `json:"rank"`
	Chance float64 `json:"chance"`
	Why    string  `json:"why,omitempty"` // it cannot be won: "clash", "limit" or "unknown"; or it is certain: "open"
	With   string  `json:"with,omitempty"`
}

// subjectOdds is a subject with the chance of getting at least one of its courses.
type subjectOdds struct {
	Subject string     `json:"subject"`
	Chance  float64    `json:"chance"`
	Weak    bool       `json:"weak"`
	Wishes  []wishOdds `json:"wishes"`
}

type advice struct {
	Wishes   []string      `json:"wishes"`
	Added    []*Course     `json:"added"`
	Subjects []subjectOdds `json:"subjects"`
}

type oddsView struct {
	Semester   string        `json:"semester"`
	AsOf       string        `json:"asof"`
	Growth     int           `json:"growth"`
	Dept       string        `json:"dept"` // whose courses may be suggested, besides those for everyone
	Subjects   []subjectOdds `json:"subjects"`
	Suggestion *advice       `json:"suggestion"` // null if there is nothing better
}

func round(p float64) float64 { return math.Round(p*1000) / 1000 }

func (l *lottery) report(order []bet, names []string) []subjectOdds {
	res, all := l.draw(order), make([]subjectOdds, len(names))
	for g, name := range names {
		all[g] = subjectOdds{Subject: name, Chance: round(res.any[g]), Weak: res.any[g] < weakBelow, Wishes: []wishOdds{}}
	}
	for i, b := range order {
		w := wishOdds{Code: b.Code, Rank: i + 1, Chance: round(res.win[i])}
		if o := l.blocked(b.Course); o != nil {
			w.Why, w.With = "clash", o.Code
		} else if i >= maxWishes {
			w.Why = "limit"
		} else if b.Cap0 == nil {
			w.Why = "open"
		}
		all[b.group].Wishes = append(all[b.group].Wishes, w)
	}
	return all
}

// odds works out the chances of the ranked choices of a plan, and a better order if there is one.
func (c *Catalog) odds(p *Plan, growth int) oddsView {
	v := oddsView{Semester: c.Semester, AsOf: c.AsOf, Growth: growth, Dept: department(p), Subjects: []subjectOdds{}}
	var wishes, settled []*Course
	var unknown []string
	for _, code := range p.Wishes {
		if o := c.find(code); o != nil {
			wishes = append(wishes, o)
		} else {
			unknown = append(unknown, code)
		}
	}
	for _, code := range p.Courses {
		if o := c.find(code); o != nil && !slices.Contains(p.Wishes, code) {
			settled = append(settled, o)
		}
	}
	if len(wishes) == 0 {
		return v
	}
	l := newLottery(growth, settled)
	bets, names := wager(wishes)
	for i := range bets {
		bets[i].dead = l.blocked(bets[i].Course) != nil
	}
	v.Subjects = l.report(bets, names)
	if len(bets) > maxWishes {
		return v
	}
	// What is never drawn only takes up a place, so it goes last.
	better := slices.Clone(bets)
	slices.SortStableFunc(better, func(a, b bet) int {
		switch {
		case a.dead == b.dead:
			return 0
		case a.dead:
			return 1
		}
		return -1
	})
	var offered []*Course
	for _, o := range c.Courses {
		if o.meantFor(v.Dept) {
			offered = append(offered, o)
		}
	}
	better = l.improve(l.strengthen(l.improve(better), offered))
	if l.score(better) < l.score(bets)+0.005 {
		return v
	}
	a := &advice{Wishes: []string{}, Added: []*Course{}, Subjects: l.report(better, names)}
	for _, b := range better {
		a.Wishes = append(a.Wishes, b.Code)
		if !slices.Contains(p.Wishes, b.Code) {
			a.Added = append(a.Added, b.Course)
		}
	}
	a.Wishes = append(a.Wishes, unknown...)
	v.Suggestion = a
	return v
}

// readGrowth reads the growth parameter, which may be left out.
func readGrowth(values url.Values) (int, error) {
	if !values.Has("growth") {
		return usualGrowth, nil
	}
	n, err := strconv.Atoi(values.Get("growth"))
	if _, ok := growths[n]; err != nil || !ok {
		return 0, fmt.Errorf("growth must be 0, 30 or 100")
	}
	return n, nil
}

// getOdds answers for the saved timetable, or for the courses and wishes of the request, which are not saved.
func (s *store) getOdds(w http.ResponseWriter, r *http.Request) {
	c, p, _, ok := s.lookup(w)
	if !ok {
		return
	}
	values := r.URL.Query()
	growth, err := readGrowth(values)
	if err == nil && (values.Has("courses") || values.Has("wishes")) {
		codes := func(name string) []string {
			return strings.FieldsFunc(values.Get(name), func(r rune) bool { return r == ',' })
		}
		p = &Plan{Semester: c.Semester, Courses: codes("courses"), Wishes: codes("wishes"), Required: codes("required")}
		err = p.check()
	}
	if err != nil {
		refuse(w, http.StatusBadRequest, err)
		return
	}
	reply(w, http.StatusOK, c.odds(p, growth))
}
