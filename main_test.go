package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func line(change map[string]value) row {
	r := row{
		"CourseNo": "CS1006302", "CourseName": "線性代數", "CourseTeacher": "甲,未  定", "Dimension": "",
		"CreditPoint": "3", "RequireOption": "R", "AllYear": "H", "AllStudent": "5", "Restrict1": "9999",
		"Restrict2": "50", "NTURestrict": "0", "NTNURestrict": "", "CourseTimes": "3", "PracticalTimes": "0",
		"ClassRoomNo": "", "Node": "M3,M4", "Contents": "", "AbroadPeople": "0",
	}
	for k, v := range change {
		r[k] = v
	}
	return r
}

func TestMergeJoinsPeriodsOfOneCourse(t *testing.T) {
	courses, err := merge([]row{line(nil), line(map[string]value{"Node": "r2,M4"}), line(map[string]value{"CourseNo": "CS1006303"})})
	if err != nil {
		t.Fatal(err)
	}
	if len(courses) != 2 || !reflect.DeepEqual(courses[0].Slots, []string{"M3", "M4", "R2"}) {
		t.Errorf("got %d courses, first with %v", len(courses), courses[0].Slots)
	}
}

func TestZeroIsNotMissing(t *testing.T) {
	courses, err := merge([]row{line(map[string]value{"CreditPoint": "0"})})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(courses[0])
	got := string(b)
	for _, want := range []string{`"credit":0`, `"ntu":0`, `"lab":0`, `"cap":50`, `"teacher":"甲、未定"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	for _, not := range []string{`"cap0"`, `"ntnu"`, `"note"`, `"closed"`} {
		if strings.Contains(got, not) {
			t.Errorf("unexpected %s in %s", not, got)
		}
	}
}

func TestMergeRefusesWhatItDoesNotUnderstand(t *testing.T) {
	short := line(nil)
	delete(short, "Node")
	for name, r := range map[string]row{
		"missing field": short,
		"period":        line(map[string]value{"Node": "X1"}),
		"number":        line(map[string]value{"CreditPoint": "three"}),
		"code":          line(map[string]value{"CourseNo": ""}),
	} {
		if _, err := merge([]row{r}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestThrottleSurvivesRestart(t *testing.T) {
	dir, calls := t.TempDir(), 0
	download := func() (*Catalog, error) { calls++; return &Catalog{}, nil }
	if _, err := loadThrottle(dir).run(download); err != nil {
		t.Fatal(err)
	}
	var early *tooSoon
	if _, err := loadThrottle(dir).run(download); !errors.As(err, &early) || calls != 1 {
		t.Errorf("second run: %d downloads, error %v", calls, err)
	}
	later := loadThrottle(dir)
	later.Until = time.Now().Add(-time.Second)
	if _, err := later.run(download); err != nil || calls != 2 {
		t.Errorf("after the wait: %d downloads, error %v", calls, err)
	}
}

func TestThrottleCountsACrash(t *testing.T) {
	dir := t.TempDir()
	func() {
		defer func() { recover() }()
		loadThrottle(dir).run(func() (*Catalog, error) { panic("crash") })
	}()
	if !loadThrottle(dir).Until.After(time.Now()) {
		t.Error("a download that crashed can be repeated at once")
	}
}

func TestBackoff(t *testing.T) {
	plain, asked := errors.New("timeout"), &refusal{"429 Too Many Requests", time.Hour}
	for _, c := range []struct {
		failures int
		err      error
		want     time.Duration
	}{
		{1, plain, 10 * time.Minute}, {2, plain, 20 * time.Minute}, {3, plain, 40 * time.Minute}, {50, plain, 6 * time.Hour},
		{1, asked, time.Hour}, {50, asked, 6 * time.Hour}, {1, &refusal{"503", 48 * time.Hour}, 6 * time.Hour}, {1, &refusal{"503", -time.Hour}, 10 * time.Minute},
	} {
		if got := backoff(c.failures, c.err); got != c.want {
			t.Errorf("backoff(%d, %v) = %v, want %v", c.failures, c.err, got, c.want)
		}
	}
}

func TestFetchStopsAtTheFirstRefusal(t *testing.T) {
	requests := 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer site.Close()
	defer func(a string, p time.Duration) { api, pause = a, p }(api, pause)
	api, pause = site.URL, 0
	_, err := fetch("1152")
	var r *refusal
	if !errors.As(err, &r) || r.wait != 2*time.Minute || requests != 1 {
		t.Errorf("%d requests, error %v", requests, err)
	}
}

func TestLabel(t *testing.T) {
	c := &Catalog{Tags: []string{"英語授課", "EMI"}, Courses: []*Course{
		{Note: []string{"限50人", "EMI課程"}, Tags: []string{"EMI"}},
		{Note: []string{"EMI課程", "英語授課", "PBL課程"}, Tags: []string{"英語授課", "EMI", "PBL"}},
		{Note: []string{"英語授課"}},
		{Note: []string{"限50人"}, Tags: []string{"EMI"}},
	}}
	c.label()
	if want := []string{"英語授課", "PBL", "創新教學", "業界師資"}; !reflect.DeepEqual(c.Tags, want) {
		t.Errorf("filters %v", c.Tags)
	}
	for i, want := range [][]string{{"英語授課"}, {"英語授課", "PBL"}, {"英語授課"}, nil} {
		if got := c.Courses[i].Tags; !reflect.DeepEqual(got, want) {
			t.Errorf("course %d: %v, want %v", i, got, want)
		}
	}
}
