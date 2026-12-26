package main

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestComments(t *testing.T) {
	s := testStore(t)
	for _, step := range []struct {
		name, code, body string
		status           int
		rev              float64
	}{
		{"first", "CS1000301", `{"text":" 先問加簽\n再決定 "}`, 200, 1},
		{"same again", "CS1000301", `{"text":"先問加簽\n再決定"}`, 200, 1},
		{"another course", "TCG500301", `{"text":"x"}`, 200, 2},
		{"longest", "TCG500301", `{"text":"` + strings.Repeat("字", 500) + `"}`, 200, 3},
		{"too long", "TCG500301", `{"text":"` + strings.Repeat("字", 501) + `"}`, 400, 0},
		{"removed", "TCG500301", `{"text":""}`, 200, 4},
		{"nothing to remove", "TCG500301", `{"text":" "}`, 200, 4},
		{"no text", "CS1000301", `{}`, 400, 0},
		{"not a code", "cs1", `{"text":"x"}`, 400, 0},
	} {
		code, answer := request(s, "PUT", "/api/comments/"+step.code, step.body)
		if rev, _ := answer["rev"].(float64); code != step.status || rev != step.rev {
			t.Errorf("%s: %d, rev %v: %v", step.name, code, rev, answer["error"])
		}
	}
	if code, _ := request(s, "PUT", "/api/comments/CS1000301", `{"text":"x"}`, "Content-Type", "text/plain"); code != 415 {
		t.Errorf("text/plain: %d", code)
	}
	_, all := request(s, "GET", "/api/comments", "")
	if list := all["comments"].(map[string]any); len(list) != 1 || list["CS1000301"] != "先問加簽\n再決定" {
		t.Errorf("kept %v", list)
	}
	if _, now := request(s, "GET", "/api/status", ""); now["commentsRev"] != 4.0 {
		t.Errorf("status has commentsRev %v", now["commentsRev"])
	}
}

// A comment is about the course, so changes to the timetable leave it alone.
func TestCommentsStayWithTheCourse(t *testing.T) {
	s := testStore(t)
	request(s, "PUT", "/api/comments/CS1000301", `{"text":"note"}`)
	seen := func(when string) {
		if _, o := request(s, "GET", "/api/courses/CS1000301", ""); o["comment"] != "note" {
			t.Errorf("%s: comment is %v", when, o["comment"])
		}
	}
	seen("not planned")
	_, p := request(s, "PUT", "/api/plan", `{"semester":"1152","rev":0,"courses":["CS1000301"],"wishes":[]}`)
	if o := p["details"].([]any)[0].(map[string]any); o["comment"] != "note" {
		t.Errorf("the timetable has comment %v", o["comment"])
	}
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":1,"courses":[],"wishes":[]}`)
	seen("removed again")
	if _, o := request(s, "GET", "/api/courses/CS1000302", ""); o["comment"] != nil {
		t.Errorf("another section has comment %v", o["comment"])
	}
}

func TestScriptHoldsNoComments(t *testing.T) {
	s := testStore(t)
	request(s, "PUT", "/api/comments/CS1000301", `{"text":"private words"}`)
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8765/courses.js", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "private words") {
		t.Errorf("courses.js: %d, with the comment: %v", w.Code, w.Code == 200)
	}
}

func TestDamagedCommentsAreNotReplaced(t *testing.T) {
	s := testStore(t)
	path := s.plans.commentsPath("1152")
	os.WriteFile(path, []byte(`{"rev":3,`), 0o644)
	if code, _ := request(s, "PUT", "/api/comments/CS1000301", `{"text":"x"}`); code != 500 {
		t.Errorf("saving: %d", code)
	}
	if b, _ := os.ReadFile(path); string(b) != `{"rev":3,` {
		t.Errorf("the file is now %s", b)
	}
}
