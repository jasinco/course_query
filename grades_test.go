package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The answers have the form shown in myNTUST's documentation.
func TestGrades(t *testing.T) {
	asked, status, list := []string{}, 0, `{"success":true,"data":[
		{"course_no":"CS1000301","course_name":"B","lecturer":"丙","semester":1142},
		{"course_no":"CS5000399","course_name":"Ｂ","lecturer":"甲、乙","semester":1131},
		{"course_no":"CS5000301","course_name":"B","lecturer":"乙","semester":1122},
		{"course_no":"CS5000302","course_name":"B 專題","lecturer":"乙","semester":1142}]}`
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String()+" "+r.Header.Get("Authorization"))
		if status != 0 {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(status)
		} else if strings.HasPrefix(r.URL.Path, "/courses") {
			w.Write([]byte(list))
		} else {
			w.Write([]byte(`{"success":true,"data":{"course_no":"x","semester":1131,"gpa":4.04,"total_students":52,"grade_distribution":{"A+":24,"A":28}}}`))
		}
	}))
	defer site.Close()
	oldAPI, oldGap := gradesAPI, gradesGap
	gradesAPI, gradesGap = site.URL, 0
	defer func() { gradesAPI, gradesGap = oldAPI, oldGap }()
	s := testStore(t)
	s.path = filepath.Join(t.TempDir(), "latest.json")
	s.current.Load().find("CS5000301").Teacher = "乙、丁"

	if code, _ := request(s, "POST", "/api/grades/CS5000301", ""); code != 409 || len(asked) != 0 {
		t.Fatalf("without a token: status %d, %d requests", code, len(asked))
	}
	for _, bad := range []string{`{}`, `{"token":"a b"}`, `{"token":"a\nb"}`, `nonsense`} {
		if code, _ := request(s, "PUT", "/api/grades/token", bad); code != 400 {
			t.Errorf("token %s: status %d", bad, code)
		}
	}
	if code, _ := request(s, "PUT", "/api/grades/token", `{"token":"x"}`, "Sec-Fetch-Site", "cross-site"); code != 403 {
		t.Errorf("a token from another website: status %d", code)
	}
	if code, _ := request(s, "PUT", "/api/grades/token", `{"token":" 7|secret "}`); code != 200 {
		t.Fatalf("saving a token: status %d", code)
	}
	if info, err := os.Stat(s.tokenPath()); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("token file: %v, %v", info, err)
	}

	code, answer := request(s, "POST", "/api/grades/CS5000301", "")
	g, _ := answer["grades"].(map[string]any)
	// The same teacher wins over a newer semester and over the same code.
	if code != 200 || g["code"] != "CS5000399" || g["semester"] != "1131" || g["sameTeacher"] != true || g["gpa"] != 4.04 || g["students"] != 52.0 {
		t.Fatalf("status %d: %v", code, answer)
	}
	if len(asked) != 2 || !strings.HasPrefix(asked[0], "/courses?hasGrade=true&keyword=B&limit=50 Bearer 7|secret") || !strings.HasPrefix(asked[1], "/grades/CS5000399/1131 ") {
		t.Errorf("asked for %q", asked)
	}
	request(s, "POST", "/api/grades/CS5000301", "")
	_, all := request(s, "GET", "/api/grades", "")
	if known, _ := all["grades"].(map[string]any); len(asked) != 2 || all["token"] != true || known["CS5000301"] == nil {
		t.Errorf("%d requests; saved: %v", len(asked), all)
	}
	if again := new(gradeBook); true {
		again.load(s.gradesPath())
		if n, ok := again.get("1152/CS5000301"); !ok || n.Grades == nil || n.Grades.GPA != 4.04 {
			t.Errorf("after a restart: %v, %v", n, ok)
		}
	}

	s.current.Load().find("CS5000301").Teacher = "戊"
	delete(s.book.known, "1152/CS5000301")
	if _, answer = request(s, "POST", "/api/grades/CS5000301", ""); answer["grades"].(map[string]any)["sameTeacher"] != false || answer["grades"].(map[string]any)["semester"] != "1142" {
		t.Errorf("another teacher: %v", answer)
	}
	list = `{"data":[]}`
	if code, answer = request(s, "POST", "/api/grades/TCG500301", ""); code != 200 || answer["grades"] != nil {
		t.Errorf("a course without grades: status %d, %v", code, answer)
	}
	before := len(asked)
	request(s, "POST", "/api/grades/TCG500301", "")
	if code, _ = request(s, "POST", "/api/grades/XX0000000", ""); code != 404 || len(asked) != before {
		t.Errorf("an unknown course: status %d, %d requests", code, len(asked)-before)
	}

	gone, cancel := context.WithCancel(context.Background())
	cancel()
	gradesGap = time.Hour
	if _, err := s.grades(gone, s.current.Load().find("CS1000301")); err == nil || len(asked) != before {
		t.Errorf("someone who has left still causes a request: %v", err)
	}
	gradesGap, status = 0, 401
	if code, _ = request(s, "POST", "/api/grades/CS1000301", ""); code != 409 {
		t.Errorf("a refused token: status %d", code)
	}
	status = 429
	code, answer = request(s, "POST", "/api/grades/CS1000301", "")
	until, _ := time.Parse(time.RFC3339, answer["until"].(string))
	if code != 429 || time.Until(until) < 100*time.Second {
		t.Errorf("too many requests: status %d, %v", code, answer)
	}
	before, status = len(asked), 0
	if code, _ = request(s, "POST", "/api/grades/CS1000301", ""); code != 429 || len(asked) != before {
		t.Errorf("it asks again too early: status %d", code)
	}
	s.book.until, s.book.hour, s.book.sent = time.Time{}, time.Now(), maxGrades
	if code, _ = request(s, "POST", "/api/grades/CS1000301", ""); code != 429 || len(asked) != before {
		t.Errorf("over the hourly limit: status %d", code)
	}
	// An answer that is too old still beats none.
	n := s.book.known["1152/CS5000301"]
	n.AsOf = time.Now().Add(-2 * gradesLife)
	s.book.known["1152/CS5000301"] = n
	if code, answer = request(s, "POST", "/api/grades/CS5000301", ""); code != 200 || answer["grades"] == nil {
		t.Errorf("an old answer during a failure: status %d, %v", code, answer)
	}

	if code, _ = request(s, "PUT", "/api/grades/token", `{"token":""}`); code != 200 || s.token() != "" {
		t.Errorf("removing the token: status %d", code)
	}
}
