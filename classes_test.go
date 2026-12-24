package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestClass(t *testing.T) {
	asked, fail := []string{}, false
	school := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			http.Error(w, "no", http.StatusServiceUnavailable)
			return
		}
		var b strings.Builder
		r.Write(&b)
		asked = append(asked, b.String())
		w.Write([]byte(`[{"CourseNo":"CS1000301","CourseName":"A"},{"CourseNo":"CC1000301","CourseName":"B"},
			{"CourseNo":"CS1000301","CourseName":"A"},{"CourseNo":"  ","CourseName":" 體育 "},{"CourseNo":null,"CourseName":null}]`))
	}))
	defer school.Close()
	oldAPI, oldGap := api, classGap
	api, classGap = school.URL, 50*time.Millisecond
	defer func() { api, classGap = oldAPI, oldGap }()
	s := testStore(t)
	s.path = filepath.Join(t.TempDir(), "latest.json")

	code, answer := request(s, "POST", "/api/classes/CS/1", "")
	if code != 200 || !reflect.DeepEqual(answer["courses"], []any{"CS1000301", "CC1000301"}) || !reflect.DeepEqual(answer["others"], []any{"體育"}) {
		t.Fatalf("status %d: %v", code, answer)
	}
	if !strings.Contains(asked[0], `"EduCode":"2B0CS1"`) || !strings.Contains(asked[0], `"Semester":"1152"`) {
		t.Errorf("asked for %s", asked[0])
	}
	request(s, "POST", "/api/classes/CS/1", "")
	if len(asked) != 1 {
		t.Errorf("asked %d times for one class on one day", len(asked))
	}
	start := time.Now()
	request(s, "POST", "/api/classes/CS/2", "")
	if len(asked) != 2 || time.Since(start) < classGap/2 {
		t.Errorf("%d requests, the last after %v", len(asked), time.Since(start))
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	classGap = time.Hour
	if _, err := s.class(gone, "CS", "3"); err == nil || len(asked) != 2 {
		t.Errorf("someone who has left still causes a request: %v", err)
	}
	classGap = 0
	for _, path := range []string{"XX/1", "CS/5", "CS/0", "CS/12"} {
		if code, _ := request(s, "POST", "/api/classes/"+path, ""); code != 404 {
			t.Errorf("%s: status %d", path, code)
		}
	}
	if code, _ := request(s, "POST", "/api/classes/CS/3", "", "Sec-Fetch-Site", "cross-site"); code != 403 {
		t.Errorf("from another website: status %d", code)
	}

	s.throttle.Small = maxSmall
	if code, answer := request(s, "POST", "/api/classes/CS/3", ""); code != 429 || answer["until"] == "" {
		t.Errorf("over the daily limit: status %d, %v", code, answer)
	}
	s.throttle.Small, fail = 0, true
	if code, _ := request(s, "POST", "/api/classes/CS/3", ""); code != 502 {
		t.Errorf("a failure: status %d", code)
	}
	fail = false
	if code, _ := request(s, "POST", "/api/classes/CS/3", ""); code != 429 || len(asked) != 2 {
		t.Errorf("right after a failure: status %d, %d requests", code, len(asked))
	}
	if code, _ := request(s, "POST", "/api/classes/CS/1", ""); code != 200 {
		t.Errorf("a saved list is not used after a failure: status %d", code)
	}
}

func TestClassDepts(t *testing.T) {
	c := &Catalog{Courses: []*Course{{Code: "CS5000301"}, {Code: "EE1000301"}, {Code: "EE2000301"}, {Code: "PE1110301"}, {Code: "MEG000301"}}}
	if got := c.classDepts(); !reflect.DeepEqual(got, []string{"EE"}) {
		t.Errorf("departments with classes: %v", got)
	}
}
