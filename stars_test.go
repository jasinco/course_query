package main

import (
	"os"
	"slices"
	"testing"
)

func TestStars(t *testing.T) {
	s := testStore(t)
	for _, step := range []struct {
		name, code, body string
		status           int
		rev              float64
	}{
		{"first", "TCG500301", `{"starred":true}`, 200, 1},
		{"same again", "TCG500301", `{"starred":true}`, 200, 1},
		{"another course", "CS1000301", `{"starred":true}`, 200, 2},
		{"a third", "CS1000302", `{"starred":true}`, 200, 3},
		{"removed", "CS1000302", `{"starred":false}`, 200, 4},
		{"nothing to remove", "CS1000302", `{"starred":false}`, 200, 4},
		{"no value", "CS1000301", `{}`, 400, 0},
		{"not a code", "cs1", `{"starred":true}`, 400, 0},
	} {
		code, answer := request(s, "PUT", "/api/stars/"+step.code, step.body)
		if rev, _ := answer["rev"].(float64); code != step.status || rev != step.rev {
			t.Errorf("%s: %d, rev %v: %v", step.name, code, rev, answer["error"])
		}
	}
	if _, all := request(s, "GET", "/api/stars", ""); !slices.Equal(all["stars"].([]any), []any{"TCG500301", "CS1000301"}) {
		t.Errorf("kept %v", all["stars"])
	}
	if _, now := request(s, "GET", "/api/status", ""); now["starsRev"] != 4.0 || now["commentsRev"] != 0.0 {
		t.Errorf("status is %v", now)
	}
	for query, want := range map[string]float64{"starred=true": 2, "starred=false": 4, "starred=true&dept=CS": 1, "starred=true&q=/^b/": 0} {
		if _, found := request(s, "GET", "/api/courses?"+query, ""); found["total"] != want {
			t.Errorf("%s finds %v, not %v", query, found["total"], want)
		}
	}
	// A star is about the course, so changes to the timetable leave it alone.
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":0,"courses":["CS1000301"],"wishes":[]}`)
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":1,"courses":[],"wishes":[]}`)
	if _, o := request(s, "GET", "/api/courses/CS1000301", ""); o["starred"] != true || o["planned"] != false {
		t.Errorf("after removing it from the timetable: %v", o)
	}
	rows := readSheet(t, download(s, "/api/courses.csv").Body.String())
	for _, r := range rows {
		if want := map[string]string{"TCG500301": "★", "CS1000301": "★"}[r["課號"]]; r["收藏"] != want {
			t.Errorf("%s has %q in the file", r["課號"], r["收藏"])
		}
	}
}

func TestDamagedStarsAreNotReplaced(t *testing.T) {
	s := testStore(t)
	path := s.plans.starsPath("1152")
	if err := os.WriteFile(path, []byte(`{"stars":["CS10003`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := request(s, "PUT", "/api/stars/CS1000301", `{"starred":true}`); code != 500 {
		t.Errorf("status %d", code)
	}
	if b, _ := os.ReadFile(path); string(b) != `{"stars":["CS10003` {
		t.Errorf("the file is now %s", b)
	}
}

func TestCommandStar(t *testing.T) {
	x := newTerminal(t, testStore(t).handler())
	x.ok("star cs1000301 TCG500301", "Starred CS1000301  臺灣Ａ", "Starred TCG500301  C")
	x.ok("search -starred", "2 found", "starred")
	x.ok("show TCG500301", "starred")
	x.no("star CS1000302 CS9999999", 1, "CS9999999")
	x.ok("search -starred -dept CS", "CS1000301", "1 found") // a wrong code stops it before the first change
	x.ok("unstar CS1000301 CS9999999", "No star on CS1000301")
	x.ok("search -starred", "TCG500301", "1 found")
	x.ok("star CS1000301 -json", `"stars":["TCG500301","CS1000301"]`)
	x.no("star", 2, "star needs a course code")
	x.no("unstar", 2, "unstar needs a course code")
}
