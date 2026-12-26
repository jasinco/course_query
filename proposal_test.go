package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestPullingAProposal(t *testing.T) {
	c := &Catalog{Semester: "1152"}
	for _, x := range "ABCDEFGH" {
		c.Courses = append(c.Courses, &Course{Code: fmt.Sprintf("%c", x)})
	}
	for _, x := range []struct{ name, wishes, settled, required, proposal, only, want, added string }{
		{"a new order", "A B C", "", "", "C A B", "", "C A B", ""},
		{"with a new course", "A B", "", "", "A D B", "", "A D B", "D"},
		{"left out", "A B C", "", "", "C D", "", "C D A B", "D"},
		{"settled before", "A", "E", "", "E A", "", "E A", ""},
		{"required since", "A", "", "F", "F B A", "", "B A", "B"},
		{"gone from the data", "A", "", "", "Z A", "", "A", ""},
		{"only one, after the one before it", "A B C", "", "", "B D C A", "D", "A B D C", "D"},
		{"only the first", "A B", "", "", "D B A", "D", "A D B", "D"},
		{"only one, with nothing in common", "A B", "", "", "D E", "E", "A B E", "E"},
		{"only one that moves", "A B C", "", "", "C A B", "C", "C A B", ""},
		{"only two", "A B", "", "", "D A E B", "D E", "D A E B", "D E"},
	} {
		p := &Plan{Wishes: strings.Fields(x.wishes), Required: strings.Fields(x.required)}
		p.Courses = append(append(slices.Clone(p.Wishes), strings.Fields(x.settled)...), p.Required...)
		was := strings.Join(p.Courses, " ")
		next := (&Proposal{Wishes: strings.Fields(x.proposal)}).pull(c, p, strings.Fields(x.only))
		if got := strings.Join(next.Wishes, " "); got != x.want {
			t.Errorf("%s: the ranking is %s, want %s", x.name, got, x.want)
		}
		if got := strings.Join(next.Courses, " "); got != strings.TrimSpace(was+" "+x.added) {
			t.Errorf("%s: the courses are %s; before: %s", x.name, got, was)
		}
		if strings.Join(p.Courses, " ") != was || strings.Join(p.Wishes, " ") != x.wishes {
			t.Errorf("%s: it changed the plan that it was given", x.name)
		}
	}
}

func wishesOf(answer any) string {
	m, _ := answer.(map[string]any)
	list, _ := m["wishes"].([]any)
	return strings.Trim(fmt.Sprint(list), "[]")
}

func TestProposalAPI(t *testing.T) {
	s := testStore(t)
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":0,"courses":["CS5000301","CS1000301"],"wishes":["CS1000301"],"required":["CS5000301"]}`)
	if code, x := request(s, "GET", "/api/proposal", ""); code != 200 || x["state"] != "none" || x["rev"] != 0.0 || wishesOf(x["after"]) != "CS1000301" {
		t.Errorf("at first: %d %v", code, x)
	}
	for body, want := range map[string]string{
		`{"semester":"1152","wishes":[]}`:                                                         "required",
		`{"semester":"1151","rev":0,"wishes":[]}`:                                                 "current semester",
		`{"semester":"1152","rev":0,"wishes":["CS9999999"]}`:                                      "no course CS9999999",
		`{"semester":"1152","rev":0,"wishes":["CS1000302","CS1000302"]}`:                          "twice",
		`{"semester":"1152","rev":0,"wishes":["CS5000301"]}`:                                      "required class",
		`{"semester":"1152","rev":0,"wishes":["CS1000302"],"reasons":{"CS1000301":"x"}}`:          "has a reason",
		`{"semester":"1152","rev":0,"wishes":[],"note":"` + strings.Repeat("長", maxNote+1) + `"}`: "note has more",
	} {
		if code, x := request(s, "PUT", "/api/proposal", body); code != 400 || !strings.Contains(fmt.Sprint(x["error"]), want) {
			t.Errorf("%.60s: %d %v", body, code, x["error"])
		}
	}
	put := `{"semester":"1152","rev":%d,"wishes":["CS1000302","TCG500301"],"reasons":{"CS1000302":" 人比較少 ","TCG500301":""},"note":"換老師"}`
	code, x := request(s, "PUT", "/api/proposal", fmt.Sprintf(put, 0))
	if code != 200 || x["state"] != "open" || x["rev"] != 1.0 || fmt.Sprint(x["reasons"]) != "map[CS1000302:人比較少]" || wishesOf(x["after"]) != "CS1000302 TCG500301 CS1000301" || len(x["details"].([]any)) != 2 {
		t.Errorf("proposed: %d %v", code, x)
	}
	if courses, wishes, _ := planned(t, s); courses != "CS5000301 CS1000301" || wishes != "CS1000301" {
		t.Errorf("a proposal changed the timetable: %s, ranked %s", courses, wishes)
	}
	if _, now := request(s, "GET", "/api/status", ""); now["proposalRev"] != 1.0 || now["planRev"] != 1.0 {
		t.Errorf("status %v", now)
	}
	for _, old := range []struct{ method, path, body string }{
		{"PUT", "/api/proposal", fmt.Sprintf(put, 0)}, {"PUT", "/api/proposal/state", `{"rev":0,"state":"dismissed"}`}, {"POST", "/api/proposal/pull", `{"rev":0}`},
	} {
		if code, x := request(s, old.method, old.path, old.body); code != 409 || wishesOf(x["proposal"]) != "CS1000302 TCG500301" {
			t.Errorf("%s with an old rev: %d %v", old.path, code, x)
		}
	}
	// Turned down, and back again
	if code, x := request(s, "PUT", "/api/proposal/state", `{"rev":1,"state":"dismissed"}`); code != 200 || x["state"] != "dismissed" || x["note"] != "換老師" {
		t.Errorf("dismissed: %d %v", code, x)
	}
	if code, x := request(s, "PUT", "/api/proposal/state", `{"rev":2,"state":"open"}`); code != 200 || x["state"] != "open" {
		t.Errorf("open again: %d %v", code, x)
	}
	if code, _ := request(s, "PUT", "/api/proposal/state", `{"rev":3,"state":"pulled"}`); code != 400 {
		t.Errorf("pulled without a pull: %d", code)
	}
	// One course, and then the rest
	if code, x := request(s, "POST", "/api/proposal/pull", `{"rev":3,"courses":["CS1000301"]}`); code != 400 {
		t.Errorf("a course that is not in it: %d %v", code, x)
	}
	code, x = request(s, "POST", "/api/proposal/pull", `{"rev":3,"courses":["TCG500301"]}`)
	if code != 200 || wishesOf(x["plan"]) != "CS1000301 TCG500301" || x["proposal"].(map[string]any)["state"] != "open" {
		t.Errorf("one course: %d %v", code, x)
	}
	code, x = request(s, "POST", "/api/proposal/pull", `{"rev":4}`)
	if code != 200 || wishesOf(x["plan"]) != "CS1000302 TCG500301 CS1000301" || x["proposal"].(map[string]any)["state"] != "pulled" {
		t.Errorf("all: %d %v", code, x)
	}
	if _, _, required := planned(t, s); required != "CS5000301" {
		t.Errorf("required classes are now %q", required)
	}
	if code, x := request(s, "PUT", "/api/proposal", `{"semester":"1152","rev":5,"wishes":[]}`); code != 200 || x["state"] != "none" {
		t.Errorf("emptied: %d %v", code, x)
	}
	for path, method := range map[string]string{"/api/proposal/pull": "POST", "/api/proposal/state": "PUT"} {
		if code, _ := request(s, method, path, `{"rev":6,"state":"open"}`); code != 400 {
			t.Errorf("%s without a proposal: %d", path, code)
		}
	}
}

func TestDamagedProposalIsNotReplaced(t *testing.T) {
	s := testStore(t)
	path := s.plans.proposalPath("1152")
	if err := os.WriteFile(path, []byte(`{"wishes":["CS`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := request(s, "PUT", "/api/proposal", `{"semester":"1152","rev":0,"wishes":["CS1000301"]}`); code != 500 {
		t.Errorf("status %d", code)
	}
	if b, _ := os.ReadFile(path); string(b) != `{"wishes":["CS` {
		t.Errorf("the file is now %s", b)
	}
}

func TestCommandSuggest(t *testing.T) {
	s := testStore(t)
	s.current.Store(oddsCatalog())
	x := newTerminal(t, s.handler())
	mine := func(want string) {
		t.Helper()
		if _, wishes, _ := planned(t, s); wishes != want {
			t.Errorf("the user's ranking is %s, want %s", wishes, want)
		}
	}
	x.ok("suggest", "There is no proposal")
	x.no("suggest pull", 1, "no proposal")
	x.no("suggest odds", 1, "no proposal")
	x.ok("plan add AB1000301 CC1257301")
	x.ok("plan rank AB1000301")
	x.ok("plan rank CC1257301")
	// It starts from the user's own ranking.
	x.ok("suggest add cc1257302 -at 2 -why 人數少很多", "waiting for the user", "CC1257302", "new", "人數少很多", "now 2", "The timetable has not changed")
	x.ok("suggest rank CC1257301 -at 1", "now 2", "now 1")
	x.ok("suggest note 國文 比較 難抽", "國文 比較 難抽")
	x.ok("suggest why CC1257301 你最想上", "你最想上", "人數少很多")
	x.ok("suggest odds", "國文", "after pulling", "now, over 95% then")
	x.no("suggest add CC1257302", 1, "already in the proposal")
	x.no("suggest remove PE1110301", 1, "not in the proposal")
	x.no("suggest add ZZ1000301", 1, "no course ZZ1000301")
	x.no("suggest rank CC1257302 -at 9", 1, "from 1 to 3")
	x.no("suggest rank CC1257302", 2, "needs -at")
	x.no("suggest add", 2, "needs a course code")
	x.no("suggest what", 2, "unknown command")
	x.no("suggest note x -at 2", 2, "-at goes with")
	mine("AB1000301 CC1257301")
	x.ok("suggest pull CC1257302", "Semester 1152")
	mine("AB1000301 CC1257302 CC1257301")
	x.ok("suggest pull")
	mine("CC1257301 AB1000301 CC1257302")
	x.ok("suggest", "the user has pulled it")
	// What was decided is done with: the next one starts from the ranking again, without the old reasons.
	if out := x.ok("suggest remove AB1000301", "Not in it, so last after a pull: AB1000301"); strings.Contains(out, "人數少很多") {
		t.Errorf("old reasons are still there:\n%s", out)
	}
	x.ok("suggest dismiss", "turned it down")
	x.ok("suggest set PE1120301 CC1257301", "waiting", "PE1120301", "new")
	now, err := s.plans.loadProposal("1152")
	if err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := x.run("suggest set", fmt.Sprintf(`{"semester":"1152","rev":%d,"wishes":["PE1120301"],"note":"JSON"}`, now.Rev)); code != 0 || !strings.Contains(out, "JSON") {
		t.Errorf("from JSON: %d %s%s", code, out, errOut)
	}
	x.ok("suggest clear", "There is no proposal")
	mine("CC1257301 AB1000301 CC1257302")
}
