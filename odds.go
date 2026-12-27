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

// maxScenes is the most that scenes returns.
const maxScenes = 18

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
	beforeBy, hereBy := spread(before, s.before[r]), spread(here, s.share[r])
	for _, x := range bell {
		left := *c.Cap0 - max(0, before+x.at*beforeBy)
		if left <= 0 {
			continue
		}
		for _, y := range bell {
			first, late := max(0, here+y.at*hereBy), 0.0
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
	id           int     // the number in a deck
	home         float64 // the place in the user's own order
	weight       float64
	dead         bool // it meets a settled course, so it is never drawn
}

type lottery struct {
	scenes  []scene
	settled []*Course
	credits float64
	odds    map[*Course]*chances
	pairs   map[[2]*Course]bool
}

func newLottery(growth int, settled []*Course) *lottery {
	l := &lottery{scenes: scenes(growth), settled: settled, odds: map[*Course]*chances{}, pairs: map[[2]*Course]bool{}}
	for _, c := range settled {
		l.credits += c.Credit
	}
	return l
}

// byScene has a number for each scene.
type byScene [maxScenes]float64

// chances are those of one course at every rank, by whether the choice before was won.
type chances struct {
	at      [maxWishes]*[2]byScene // nil until it is needed
	blocked *Course                // a settled course at the same time, or nil
}

func (l *lottery) chances(c *Course) *chances {
	t, ok := l.odds[c]
	if !ok {
		t = &chances{}
		if i := slices.IndexFunc(l.settled, func(o *Course) bool { return rivals(o, c) }); i >= 0 {
			t.blocked = l.settled[i]
		}
		l.odds[c] = t
	}
	return t
}

// at gives the chances of a course at a rank.
func (l *lottery) at(c *Course, rank int) *[2]byScene {
	t := l.chances(c)
	if t.at[rank] == nil {
		t.at[rank] = &[2]byScene{}
		for i := range l.scenes {
			t.at[rank][0][i], t.at[rank][1][i] = l.scenes[i].chance(c, rank, false), l.scenes[i].chance(c, rank, true)
		}
	}
	return t.at[rank]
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
func (l *lottery) blocked(c *Course) *Course { return l.chances(c).blocked }

// state is what decides the rest of a draw. Only what still matters is set, so that most draws end up in the same few.
type state struct {
	out     uint32 // choices still to come that will not be drawn, by id
	won     uint32 // subjects that have a course and are still to come
	credits float64
	general int
	last    bool
}

// layer is every state that a draw can be in before one of its choices, with the chance of each in every scene. All
// scenes go through the same states, so they are drawn together.
type layer struct {
	states []state
	chance []byScene
	value  float64 // of what has been won by then
	index  []int32 // where a state is, plus one, by its hash
}

func (y *layer) clear() {
	y.states, y.chance, y.value = y.states[:0], y.chance[:0], 0
	clear(y.index)
}

// find gives the chances of a state, which start from nothing.
func (y *layer) find(st state) *byScene {
	if 2*len(y.states) >= len(y.index) {
		y.index = make([]int32, max(64, 2*len(y.index)))
		for i, had := range y.states {
			*y.slot(had) = int32(i + 1)
		}
	}
	at := y.slot(st)
	if *at == 0 {
		y.states, y.chance = append(y.states, st), append(y.chance, byScene{})
		*at = int32(len(y.states))
	}
	return &y.chance[*at-1]
}

// slot is where the index has a state, or where it belongs.
func (y *layer) slot(st state) *int32 {
	h := (uint64(st.out)<<32 | uint64(st.won)) * 0x9E3779B97F4A7C15
	h = (h ^ h>>32 ^ math.Float64bits(st.credits) ^ uint64(st.general)<<1) * 0xD6E8FEB86659FD93
	if st.last {
		h = ^h
	}
	for i := h >> 32; ; i++ {
		at := &y.index[i&uint64(len(y.index)-1)]
		if *at == 0 || y.states[*at-1] == st {
			return at
		}
	}
}

// deck is a set of ranked choices that can be drawn in any order. It keeps the draw of the last order, because another
// one that starts in the same way goes the same way until they part.
type deck struct {
	*lottery
	out         []uint32 // the choices that each one excludes, by id
	tight, many bool     // whether the credits or the courses of general education can run out
	layers      [maxWishes + 1]layer
	spare       [2]layer
}

// newDeck numbers the choices of order.
func (l *lottery) newDeck(order []bet) *deck {
	d := &deck{lottery: l, out: make([]uint32, len(order))}
	credits, general := l.credits, 0
	for i := range order {
		order[i].id = i
		credits += order[i].Credit
		if order[i].Dim != "" {
			general++
		}
		for j := range order {
			if i != j && l.excludes(order[i].Course, order[j].Course) {
				d.out[i] |= 1 << j
			}
		}
	}
	d.tight, d.many = credits > maxCredits, general > maxGeneral
	first := &d.layers[0]
	first.clear()
	start := first.find(state{credits: l.credits})
	if !d.tight {
		first.clear()
		start = first.find(state{})
	}
	for i := range l.scenes {
		start[i] = 1 / float64(len(l.scenes))
	}
	return d
}

// step draws the choice at one rank: from a layer to the next. won gets the chance of winning it, and of winning it as
// the first of its subject.
func (d *deck) step(order []bet, rank int, from, to *layer) (won, first float64) {
	b := &order[rank]
	var ahead, groups uint32
	for _, o := range order[rank+1:] {
		ahead |= 1 << o.id
		groups |= 1 << o.group
	}
	to.clear()
	odds, dead, n := d.at(b.Course, rank), d.blocked(b.Course) != nil, len(d.scenes)
	for i, st := range from.states {
		p, lost := &from.chance[i], st
		lost.out, lost.won, lost.last = st.out&ahead, st.won&groups, false
		if dead || st.out&(1<<b.id) != 0 || d.tight && st.credits+b.Credit > maxCredits || d.many && b.Dim != "" && st.general == maxGeneral {
			into := to.find(lost)
			for s := range n {
				into[s] += p[s]
			}
			continue
		}
		chance := &odds[0]
		if st.last {
			chance = &odds[1]
		}
		var win byScene
		all, sure := 0.0, true
		for s := range n {
			win[s] = p[s] * chance[s]
			all += win[s]
			sure = sure && chance[s] >= 1
		}
		if all > 0 {
			won += all
			if st.won&(1<<b.group) == 0 {
				first += all
			}
			next := state{out: (st.out | d.out[b.id]) & ahead, won: (st.won | 1<<b.group) & groups, credits: st.credits, general: st.general, last: true}
			if d.tight {
				next.credits += b.Credit
			}
			if d.many && b.Dim != "" {
				next.general++
			}
			into := to.find(next)
			for s := range n {
				into[s] += win[s]
			}
		}
		if !sure {
			into := to.find(lost)
			for s := range n {
				into[s] += p[s] - win[s]
			}
		}
	}
	// A second course of a subject is welcome, but less so.
	to.value = from.value + first*b.weight + (won-first)*b.weight/4
	return won, first
}

// lay draws an order and keeps every layer, for value.
func (d *deck) lay(order []bet) {
	for i := range order {
		d.step(order, i, &d.layers[i], &d.layers[i+1])
	}
}

// value is that of an order which only differs from the one that was laid from some rank on.
func (d *deck) value(order []bet, from int) float64 {
	now := &d.layers[from]
	for i := from; i < len(order); i++ {
		next := &d.spare[i%2]
		d.step(order, i, now, next)
		now = next
	}
	return now.value
}

type result struct {
	win   []float64       // the chance of ending up with each choice
	any   map[int]float64 // the chance of at least one course, by subject
	value float64
}

// draw works out every way that the draw of these choices can go.
func (l *lottery) draw(order []bet) result {
	res := result{win: make([]float64, len(order)), any: map[int]float64{}}
	order = slices.Clone(order[:min(len(order), maxWishes)])
	d := l.newDeck(order)
	now := &d.layers[0]
	for i, b := range order {
		next := &d.spare[i%2]
		won, first := d.step(order, i, now, next)
		res.win[i] = won
		res.any[b.group] += first
		now = next
	}
	res.value = now.value
	return res
}

// cost takes a little from the value of an order for every choice that has overtaken another one: without a gain, the
// user's own order stays.
func cost(order []bet) float64 {
	sum := 0.0
	for i, a := range order {
		for _, b := range order[i+1:] {
			if a.home > b.home {
				sum += a.weight
			}
		}
	}
	return 0.002 * sum
}

func (l *lottery) score(order []bet) float64 { return l.draw(order).value - cost(order) }

// move puts order into next with the choice at one place moved to another.
func move(next, order []bet, from, to int) {
	copy(next, order)
	if from < to {
		copy(next[from:], order[from+1:to+1])
	} else {
		copy(next[to+1:], order[to:from])
	}
	next[to] = order[from]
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
	order = slices.Clone(order)
	d, next := l.newDeck(order), slices.Clone(order)
	for range 2 * maxWishes {
		d.lay(order)
		best, from, to := d.layers[len(order)].value-cost(order), 0, 0
		for i := range order {
			for j := range order {
				if i == j || i == j+1 { // the same as moving j one down
					continue
				}
				if move(next, order, i, j); keeps(next) {
					if s := d.value(next, min(i, j)) - cost(next); s > best+1e-9 {
						best, from, to = s, i, j
					}
				}
			}
		}
		if from == to {
			break
		}
		move(next, order, from, to)
		copy(order, next)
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
					// Of two that are equally good, the more promising one stays.
					if s := l.score(next); s > best+1e-9 && keeps(next) && l.draw(next).any[g] >= was+worthAdding {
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
			hope[o] += l.at(o, min(at, maxWishes-1))[0][s] / float64(len(l.scenes))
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
