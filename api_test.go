package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

// testStore has four courses: A1 and A2 are sections of one course at the same time, B overlaps them, C is free.
func testStore(t *testing.T) *store {
	t.Helper()
	seats := 10.0
	c := &Catalog{Semester: "1152", AsOf: "2026-12-24", Tags: []string{"PBL"}, Depts: map[string]string{"CS": "資訊工程系", "TC": "通識"}, Courses: []*Course{
		{Code: "CS1000301", Name: "臺灣Ａ", Credit: 3, Slots: []string{"M3", "M4"}, Cap: &seats, Enrolled: 10},
		{Code: "CS1000302", Name: "台灣A", Credit: 3, Slots: []string{"M3", "M4"}},
		{Code: "CS5000301", Name: "B", Credit: 2, Slots: []string{"M4", "W1"}, Cap: &seats},
		{Code: "TCG500301", Name: "C", Credit: 0, Dim: "A", Tags: []string{"PBL"}},
	}}
	s := &store{plans: planFiles{dir: t.TempDir()}, throttle: loadThrottle(t.TempDir())}
	s.current.Store(c)
	return s
}

func request(s *store, method, path, body string, header ...string) (int, map[string]any) {
	r := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i < len(header); i += 2 {
		if header[i] == "Host" {
			r.Host = header[i+1]
		}
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	var answer map[string]any
	json.Unmarshal(w.Body.Bytes(), &answer)
	return w.Code, answer
}

func TestPlanVersions(t *testing.T) {
	s := testStore(t)
	put := func(rev, courses, wishes string) (int, map[string]any) {
		return request(s, "PUT", "/api/plan", `{"semester":"1152","rev":`+rev+`,"courses":`+courses+`,"wishes":`+wishes+`}`)
	}
	for _, step := range []struct {
		name, rev, courses, wishes string
		code                       int
		newRev                     float64
	}{
		{"first", "0", `["CS1000301"]`, `[]`, 200, 1},
		{"stale", "0", `[]`, `[]`, 409, 0},
		{"same again", "1", `["CS1000301"]`, `[]`, 200, 1},
		{"next", "1", `["CS1000301","CS5000301"]`, `["CS5000301"]`, 200, 2},
		{"twice", "2", `["CS1000301","CS1000301"]`, `[]`, 400, 0},
		{"wish not planned", "2", `["CS1000301"]`, `["CS5000301"]`, 400, 0},
		{"not a code", "2", `["../x"]`, `[]`, 400, 0},
		{"unknown course is kept", "2", `["CS9999901"]`, `[]`, 200, 3},
	} {
		code, answer := put(step.rev, step.courses, step.wishes)
		if rev, _ := answer["rev"].(float64); code != step.code || rev != step.newRev {
			t.Errorf("%s: status %d, rev %v; want %d, %v", step.name, code, rev, step.code, step.newRev)
		}
	}
	if _, answer := put("0", `[]`, `[]`); answer["plan"].(map[string]any)["rev"] != 3.0 {
		t.Errorf("a refused change does not come with the current plan: %v", answer)
	}
}

func TestRequiredClasses(t *testing.T) {
	s := testStore(t)
	for _, step := range []struct {
		name, body string
		code       int
		required   []any
	}{
		{"set", `"rev":0,"courses":["CS1000301","CS5000301"],"wishes":[],"required":["CS1000301"]`, 200, []any{"CS1000301"}},
		{"left out: kept", `"rev":1,"courses":["CS1000301"],"wishes":[]`, 200, []any{"CS1000301"}},
		{"not planned", `"rev":2,"courses":[],"wishes":[],"required":["CS1000301"]`, 400, nil},
		{"also ranked", `"rev":2,"courses":["CS1000301"],"wishes":["CS1000301"],"required":["CS1000301"]`, 400, nil},
		{"twice", `"rev":2,"courses":["CS1000301"],"wishes":[],"required":["CS1000301","CS1000301"]`, 400, nil},
		{"left out, but now ranked", `"rev":2,"courses":["CS1000301"],"wishes":["CS1000301"]`, 200, []any{}},
		{"only required changes", `"rev":3,"courses":["CS1000301"],"wishes":[],"required":["CS1000301"]`, 200, []any{"CS1000301"}},
		{"emptied", `"rev":4,"courses":["CS1000301"],"wishes":[],"required":[]`, 200, []any{}},
	} {
		code, answer := request(s, "PUT", "/api/plan", `{"semester":"1152",`+step.body+`}`)
		got, _ := answer["required"].([]any)
		if code != step.code || !reflect.DeepEqual(got, step.required) {
			t.Errorf("%s: status %d, required %#v", step.name, code, answer["required"])
		}
	}
	// A file from before this field existed.
	os.WriteFile(s.plans.path("1152"), []byte(`{"semester":"1152","rev":9,"courses":["CS1000301"],"wishes":[]}`), 0o644)
	if code, answer := request(s, "GET", "/api/plan", ""); code != 200 || !reflect.DeepEqual(answer["required"], []any{}) {
		t.Errorf("older file: status %d, required %#v", code, answer["required"])
	}
}

func TestPlanNeedsEveryField(t *testing.T) {
	s := testStore(t)
	for _, body := range []string{`{}`, `{"semester":"1152","rev":0,"courses":[]}`, `{"semester":"1151","rev":0,"courses":[],"wishes":[]}`, `[`} {
		if code, _ := request(s, "PUT", "/api/plan", body); code != 400 {
			t.Errorf("%s: status %d", body, code)
		}
	}
	if code, _ := request(s, "PUT", "/api/plan", `{}`, "Content-Type", "text/plain"); code != 415 {
		t.Errorf("text/plain: status %d", code)
	}
}

func TestDamagedPlanIsNotReplaced(t *testing.T) {
	s := testStore(t)
	path := s.plans.path("1152")
	os.WriteFile(path, []byte("{oops"), 0o644)
	code, _ := request(s, "PUT", "/api/plan", `{"semester":"1152","rev":0,"courses":[],"wishes":[]}`)
	if b, _ := os.ReadFile(path); code != 500 || string(b) != "{oops" {
		t.Errorf("status %d, file now %q", code, b)
	}
}

func TestSummary(t *testing.T) {
	c := testStore(t).current.Load()
	for _, x := range []struct {
		name            string
		courses, wishes []string
		credits         float64
		backups         []backup
		clashes         []clash
	}{
		{"settled overlap is a clash", []string{"CS1000301", "CS5000301"}, nil, 5, []backup{}, []clash{{[2]string{"CS1000301", "CS5000301"}, []string{"M4"}}}},
		{"ranked overlap is a backup", []string{"CS1000301", "CS5000301"}, []string{"CS5000301", "CS1000301"}, 2, []backup{{"CS1000301", "CS5000301"}}, []clash{}},
		{"a wish behind a settled course", []string{"CS1000301", "CS1000302"}, []string{"CS1000302"}, 3, []backup{{"CS1000302", "CS1000301"}}, []clash{{[2]string{"CS1000301", "CS1000302"}, []string{"M3", "M4"}}}},
	} {
		got := c.lay(&Plan{Courses: x.courses, Wishes: x.wishes}).summary()
		if got.Credits != x.credits || !reflect.DeepEqual(got.Backups, x.backups) || !reflect.DeepEqual(got.Clashes, x.clashes) {
			t.Errorf("%s: %+v", x.name, got)
		}
	}
}

func TestSearch(t *testing.T) {
	s := testStore(t)
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":0,"courses":["CS1000301"],"wishes":[]}`)
	for query, want := range map[string]float64{
		"": 4, "q=台灣a": 2, "q=m4+b": 1, "q=PBL": 0, "tag=PBL": 1, "dim=any": 1, "level=gr": 1, "seats=true": 3,
		"slots=M4": 3, "slots=M4,W1&within=true": 1, "slots=m3,m4&within=true": 2, "fit=true": 2, "credit=0": 1, "limit=1": 4, "offset=99": 4,
		"q=/^cs1/": 2, "q=/^CS1|^TCG/": 3, "q=台灣a+/301$/": 1, "q=/301$/+/^cs/": 2, "q=/臺灣Ａ/": 2, "q=/^\\D%2B$/+cs1": 2, "q=/^1000/": 0,
		"q=/^cs1": 0, "q=//": 0, "q=/m4/": 0,
	} {
		if code, answer := request(s, "GET", "/api/courses?"+query, ""); code != 200 || answer["total"] != want {
			t.Errorf("%q: status %d, total %v, want %v", query, code, answer["total"], want)
		}
	}
	for _, query := range []string{"slot=M4", "slots=X1", "level=phd", "credit=x", "tag=no", "seats=1", "limit=999", "q=a&q=b", "dept=ZZ", "q=/(/", "q=/a(?!b)/", "q=/%2B/"} {
		if code, _ := request(s, "GET", "/api/courses?"+query, ""); code != 400 {
			t.Errorf("%q: status %d, want 400", query, code)
		}
	}
}

func TestOtherWebsitesAreRefused(t *testing.T) {
	s := testStore(t)
	body := `{"semester":"1152","rev":0,"courses":[],"wishes":[]}`
	for _, x := range []struct {
		name, method, path, body string
		header                   []string
		code                     int
	}{
		{"own page", "PUT", "/api/plan", body, []string{"Sec-Fetch-Site", "same-origin"}, 200},
		{"another site", "PUT", "/api/plan", body, []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"another port", "PUT", "/api/plan", body, []string{"Origin", "http://127.0.0.1:3000"}, 403},
		{"refresh from another site", "POST", "/api/refresh", "", []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"a domain that points here", "GET", "/api/plan", "", []string{"Host", "evil.example:8765"}, 403},
		{"localhost", "GET", "/api/plan", "", []string{"Host", "localhost:8765"}, 200},
	} {
		if code, _ := request(s, x.method, x.path, x.body, x.header...); code != x.code {
			t.Errorf("%s: status %d, want %d", x.name, code, x.code)
		}
	}
}

// Any website can load courses.js as a script, so the timetable must not be in it.
func TestScriptHoldsNoTimetable(t *testing.T) {
	s := testStore(t)
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":0,"courses":["CS9999901"],"wishes":[]}`)
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/courses.js", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "CS9999901") {
		t.Errorf("status %d, or the timetable is in courses.js", w.Code)
	}
}

func TestManualNamesEveryParameter(t *testing.T) {
	for _, name := range []string{"q", "level", "dept", "dim", "req", "credit", "tag", "slots", "within", "seats", "open", "fit", "starred", "sort", "limit", "offset"} {
		if !strings.Contains(string(manual), "`"+name+"`") {
			t.Errorf("API.md does not mention %s", name)
		}
	}
}
