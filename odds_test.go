package main

import (
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func room(n float64) *float64 { return &n }

func choice(code string, enrolled, cap0 float64, slots ...string) *Course {
	return &Course{Code: code, Name: code[:7], Credit: 2, Enrolled: enrolled, Cap0: room(cap0), Cap: room(cap0), Slots: slots}
}

func near(t *testing.T, what string, got, want, by float64) {
	t.Helper()
	if math.Abs(got-want) > by {
		t.Errorf("%s: %.3f, want %.3f", what, got, want)
	}
}

// The examples in the school's explanation: 200 for 50 places at rank 1, and 80 at rank 2 for the 20 places that are left.
func TestChanceOfTheSchoolsExamples(t *testing.T) {
	s := &scene{growth: 1}
	s.share[0] = 1
	near(t, "200 for 50", s.chance(choice("AA1000001", 200, 50), 0, false), 50.0/201, 0.01)
	near(t, "30 for 50", s.chance(choice("AA1000001", 30, 50), 0, false), 1, 0.001)
	s.before[1] = 1
	near(t, "full after rank 1", s.chance(choice("AA1000001", 200, 50), 1, false), 0, 0)
	s.share[0], s.share[1], s.before[1] = 30.0/110, 80.0/110, 30.0/110
	c := choice("AA1000001", 110, 50)
	near(t, "80 for 20, nothing won before", s.chance(c, 1, false), 20.0/41, 0.03)
	near(t, "80 for 20, won before", s.chance(c, 1, true), 0, 0.03)
	near(t, "no limit in the first round", s.chance(&Course{Enrolled: 500}, 5, true), 1, 0)
}

// Draws a course again and again with students who have ranks of their own.
func TestChanceAgainstDraws(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	for _, s := range scenes(0)[1:5] {
		for _, x := range []struct {
			n, seats, rank int
			after          bool
		}{{120, 50, 0, false}, {90, 50, 1, false}, {90, 50, 1, true}, {70, 50, 2, false}, {60, 50, 3, true}} {
			wins, runs := 0, 6000
			for range runs {
				first, late, before := 0, 0, 0
				for range x.n {
					p, at := r.Float64(), 0
					for at < maxWishes-1 && p >= s.share[at] {
						p -= s.share[at]
						at++
					}
					switch {
					case at < x.rank:
						before++
					case at == x.rank && x.rank > 0 && r.Float64() < winners:
						late++
					case at == x.rank:
						first++
					}
				}
				left, mine := x.seats-before, first
				if x.after {
					left, mine = left-first, late
				}
				if left > 0 && r.IntN(mine+1) < left {
					wins++
				}
			}
			near(t, "draws", s.chance(choice("AA1000001", float64(x.n), float64(x.seats)), x.rank, x.after), float64(wins)/float64(runs), 0.07) // the page rounds to 5%
		}
	}
}

func someChoices(r *rand.Rand, n int) []*Course {
	var all []*Course
	for i := range n {
		code := []string{"AA1000", "BB2000", "CC3000", "PE4000", "GE5000"}[r.IntN(5)] + "1" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		c := choice(code, float64(20+r.IntN(200)), 50, []string{"M", "T", "W"}[r.IntN(3)]+[]string{"1", "2", "3"}[r.IntN(3)])
		if code[:2] == "GE" {
			c.Dim = "A"
		}
		c.Credit = float64(1 + r.IntN(4))
		all = append(all, c)
	}
	return all
}

// Plays the rules out by chance, and compares that with the exact answer.
func TestDrawAgainstPlayingItOut(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 9))
	for range 6 {
		bets, _ := wager(someChoices(r, 8))
		l := newLottery(30, []*Course{{Code: "ZZ9000001", Credit: 12, Slots: []string{"M1"}}})
		want, runs := make([]float64, len(bets)), 40000
		for range runs {
			s, credits, general, last := r.IntN(len(l.scenes)), l.credits, 0, false
			var won []*Course
			for i, b := range bets {
				p := l.scenes[s].chance(b.Course, i, last)
				last = false
				if slices.Contains(b.Slots, "M1") || credits+b.Credit > maxCredits || b.Dim != "" && general == maxGeneral ||
					slices.ContainsFunc(won, func(o *Course) bool { return excludes(o, b.Course) }) || r.Float64() >= p {
					continue
				}
				want[i]++
				won, credits, last = append(won, b.Course), credits+b.Credit, true
				if b.Dim != "" {
					general++
				}
			}
		}
		for i, got := range l.draw(bets).win {
			near(t, bets[i].Code, got, want[i]/float64(runs), 0.012)
		}
	}
}

// A search only draws what an order has changed. That must give the same as drawing all of it.
func TestValueOfAChangedOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 4))
	for range 40 {
		bets, _ := wager(someChoices(r, 2+r.IntN(maxWishes-1)))
		l := newLottery(30, []*Course{{Code: "ZZ9000001", Credit: float64(r.IntN(20)), Slots: []string{"M1"}}})
		d, next := l.newDeck(bets), slices.Clone(bets)
		d.lay(bets)
		for range 10 {
			from, to := r.IntN(len(bets)), r.IntN(len(bets))
			move(next, bets, from, to)
			near(t, "value", d.value(next, min(from, to)), l.draw(next).value, 1e-9)
		}
	}
}

// Tries every order of short lists. The search must come close to the best of them.
func TestImproveAgainstEveryOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	for range 25 {
		bets, _ := wager(someChoices(r, 5))
		l := newLottery(0, nil)
		best := 0.0
		var try func(done, rest []bet)
		try = func(done, rest []bet) {
			if len(rest) == 0 && keeps(done) {
				best = max(best, l.score(done))
			}
			for i, b := range rest {
				try(append(slices.Clone(done), b), slices.Delete(slices.Clone(rest), i, i+1))
			}
		}
		try(nil, bets)
		found := l.improve(bets)
		if got := l.score(found); got < best-0.01 || got < l.score(bets) || !keeps(found) {
			t.Errorf("found an order worth %.4f, the best is %.4f", got, best)
		}
	}
}

func oddsCatalog() *Catalog {
	c := &Catalog{Semester: "1152", AsOf: "2026-12-26T11:10:08+08:00", Courses: []*Course{
		choice("CC1257301", 190, 50, "F2"), choice("CC1257302", 20, 50, "F2"), choice("CC1257303", 20, 50, "M1"), choice("CC1257304", 20, 50, "T1"),
		choice("PE1110301", 180, 50, "W1"), choice("PE1120301", 10, 50, "W2"), choice("PE1130301", 10, 50, "W3"),
		choice("AB1000301", 5, 50, "R1"), choice("AB2000301", 5, 50, "M1"),
	}}
	for _, o := range c.Courses[:4] {
		o.Name, o.Note = "中文", []string{"國文領域"}
	}
	c.Courses[3].Closed = true
	return c
}

func TestOddsSuggestsSectionsOfTheSameSubject(t *testing.T) {
	c := oddsCatalog()
	p := &Plan{Courses: []string{"AB2000301", "AB1000301", "CC1257301", "PE1110301"}, Wishes: []string{"AB1000301", "CC1257301", "PE1110301"}}
	v := c.odds(p, 30)
	if len(v.Subjects) != 3 || v.Subjects[1].Subject != "國文" || !v.Subjects[1].Weak || v.Subjects[2].Subject != "體育" || v.Subjects[0].Weak {
		t.Fatalf("subjects: %+v", v.Subjects)
	}
	if v.Suggestion == nil {
		t.Fatal("no suggestion")
	}
	added := []string{}
	for _, o := range v.Suggestion.Added {
		added = append(added, o.Code)
	}
	slices.Sort(added)
	// Not CC1257303, which meets a settled course, and not CC1257304, which is closed. One PE class is enough.
	if !slices.Equal(added, []string{"CC1257302", "PE1120301"}) && !slices.Equal(added, []string{"CC1257302", "PE1130301"}) {
		t.Errorf("added %v", added)
	}
	for i, s := range v.Suggestion.Subjects {
		if s.Chance < v.Subjects[i].Chance-0.02 || s.Weak {
			t.Errorf("%s went from %.2f to %.2f", s.Subject, v.Subjects[i].Chance, s.Chance)
		}
	}
	// What was suggested is good enough to need nothing more.
	again := c.odds(&Plan{Courses: append([]string{"AB2000301"}, v.Suggestion.Wishes...), Wishes: v.Suggestion.Wishes}, 30)
	if again.Suggestion != nil {
		t.Errorf("suggested %v and then %v", v.Suggestion.Wishes, again.Suggestion.Wishes)
	}
}

func TestOddsOnlySuggestsTheOwnDepartment(t *testing.T) {
	general := func(code string, enrolled float64, slots ...string) *Course {
		c := choice(code, enrolled, 50, slots...)
		c.Dim = "C"
		return c
	}
	english := func(code, note string, enrolled float64, slots ...string) *Course {
		c := choice(code, enrolled, 50, slots...)
		c.Note = []string{"多元英文必修課程", "中階模組課程"}
		if note != "" {
			c.Note = append(c.Note, note)
		}
		return c
	}
	c := &Catalog{Semester: "1152"}
	c.Courses = []*Course{
		choice("CS1000301", 10, 50, "M1"), choice("CS2000301", 10, 50, "M2"), choice("EE1000301", 10, 50, "M3"),
		general("TCG100301", 200, "T1"), general("TCG200301", 30, "T2"), general("DTG100301", 1, "T3"), general("CSG100301", 20, "T4"),
		english("FE1000701", "", 200, "W1"), english("FE2000701", "建議設計學院學生修習", 1, "W2"), english("FE3000701", "建議工程、電資學院學生修習", 20, "W3"),
	}
	settled := []string{"EE1000301", "CS1000301", "CS2000301"}
	for _, x := range []struct {
		name, wish    string
		settled, must []string
		dept          string
		added         []string
	}{
		{"required", "TCG100301", settled, settled, "CS", []string{"CSG100301"}},
		{"settled", "TCG100301", settled, nil, "CS", []string{"CSG100301"}},
		{"required before settled", "TCG100301", settled, settled[:1], "EE", []string{"TCG200301"}},
		{"unknown", "TCG100301", nil, nil, "", []string{"TCG200301"}},
		{"for the own college", "FE1000701", settled, settled, "CS", []string{"FE3000701"}},
	} {
		p := &Plan{Courses: append(slices.Clone(x.settled), x.wish), Wishes: []string{x.wish}, Required: x.must}
		v, added := c.odds(p, 30), []string{}
		if v.Suggestion != nil {
			for _, o := range v.Suggestion.Added {
				added = append(added, o.Code)
			}
		}
		if v.Dept != x.dept || !slices.Equal(added, x.added) {
			t.Errorf("%s: department %q, added %v; want %q, %v", x.name, v.Dept, added, x.dept, x.added)
		}
	}
	// Nothing at all is better than a course of another department.
	c.Courses = slices.DeleteFunc(c.Courses, func(o *Course) bool { return o.Code == "TCG200301" || o.Code == "CSG100301" })
	if v := c.odds(&Plan{Courses: append(slices.Clone(settled), "TCG100301"), Wishes: []string{"TCG100301"}, Required: settled}, 30); v.Suggestion != nil {
		t.Errorf("suggested %v", v.Suggestion.Wishes)
	}
}

func TestOddsLeavesAGoodOrderAlone(t *testing.T) {
	c := oddsCatalog()
	v := c.odds(&Plan{Courses: []string{"CC1257302", "PE1120301", "AB1000301"}, Wishes: []string{"CC1257302", "PE1120301", "AB1000301"}}, 30)
	if v.Suggestion != nil {
		t.Errorf("suggested %v", v.Suggestion.Wishes)
	}
	v = c.odds(&Plan{Courses: []string{"CC1257301", "CC1257303", "AB2000301"}, Wishes: []string{"CC1257303"}}, 30)
	if w := v.Subjects[0].Wishes[0]; w.Chance != 0 || w.Why != "clash" || w.With != "CC1257301" {
		t.Errorf("a wish against a settled course: %+v", w)
	}
}

func TestOddsPutsWhatIsNeverDrawnLast(t *testing.T) {
	c := oddsCatalog()
	courses := []string{"AB2000301", "CC1257303", "PE1110301", "AB1000301"}
	v := c.odds(&Plan{Courses: courses, Wishes: courses[1:]}, 30)
	if v.Suggestion == nil {
		t.Fatal("no suggestion")
	}
	if w := v.Suggestion.Wishes; w[len(w)-1] != "CC1257303" || !slices.Contains(w, "CC1257302") {
		t.Errorf("suggested %v", w)
	}
}

func TestOddsAPI(t *testing.T) {
	s := testStore(t)
	s.current.Store(oddsCatalog())
	put := `{"semester":"1152","rev":0,"courses":["CC1257301","AB1000301"],"wishes":["CC1257301","AB1000301"]}`
	if code, _ := request(s, "PUT", "/api/plan", put); code != http.StatusOK {
		t.Fatal(code)
	}
	code, answer := request(s, "GET", "/api/plan/odds", "")
	if subjects, _ := answer["subjects"].([]any); code != http.StatusOK || len(subjects) != 2 || answer["growth"] != 30.0 || answer["suggestion"] == nil {
		t.Errorf("status %d: %v", code, answer)
	}
	// Another list than the saved one, which stays.
	_, answer = request(s, "GET", "/api/plan/odds?growth=0&courses=AB1000301&wishes=AB1000301", "")
	if subjects, _ := answer["subjects"].([]any); len(subjects) != 1 || answer["growth"] != 0.0 {
		t.Errorf("for another list: %v", answer)
	}
	if _, answer = request(s, "GET", "/api/plan", ""); answer["rev"] != 1.0 {
		t.Errorf("asking changed the timetable: %v", answer)
	}
	for _, bad := range []string{"growth=7", "growth=x", "wishes=AB1000301", "courses=nonsense"} {
		if code, _ := request(s, "GET", "/api/plan/odds?"+bad, ""); code != http.StatusBadRequest {
			t.Errorf("%s: status %d", bad, code)
		}
	}
}

func TestCommandOdds(t *testing.T) {
	s := testStore(t)
	s.current.Store(oddsCatalog())
	x := newTerminal(t, s.handler())
	x.ok("plan odds", "no ranked choices")
	x.ok("plan add AB1000301 CC1257301 AB2000301")
	x.ok("plan rank AB1000301")
	x.ok("plan rank CC1257301")
	x.ok("plan odds", "國文", "about", "Suggested order", "CC1257302", "new", "plan odds -apply")
	if _, wishes, _ := planned(t, s); wishes != "AB1000301 CC1257301" {
		t.Errorf("asking changed the order to %s", wishes)
	}
	x.ok("plan odds -growth 0 -apply", "CC1257302")
	if courses, wishes, _ := planned(t, s); !strings.Contains(wishes, "CC1257302") || !strings.Contains(courses, "AB2000301") {
		t.Errorf("after -apply: %s, ranked %s", courses, wishes)
	}
	x.ok("plan odds -growth 0 -apply", "nothing to change")
	x.no("plan odds -growth 7", 1, "growth must be")
	x.no("plan odds CC1257301", 2, "plan odds takes no course codes")
	x.no("plan -apply", 2, "-apply goes with plan odds")
}

// The page asks for the odds after every change of the timetable, so a full list has to be quick.
func BenchmarkOdds(b *testing.B) {
	r := rand.New(rand.NewPCG(1, 2))
	all := someChoices(r, 90)
	p := &Plan{}
	for _, c := range all[:maxWishes] {
		p.Courses, p.Wishes = append(p.Courses, c.Code), append(p.Wishes, c.Code)
	}
	c := &Catalog{Courses: all}
	for b.Loop() {
		c.odds(p, 30)
	}
}
