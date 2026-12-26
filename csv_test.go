package main

import (
	"encoding/csv"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readSheet reads CSV as a spreadsheet would, into one map for each row.
func readSheet(t *testing.T, text string) []map[string]string {
	t.Helper()
	text, marked := strings.CutPrefix(text, "\ufeff")
	rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil || !marked || len(rows) == 0 {
		t.Fatalf("not CSV with a mark for UTF-8: %v\n%s", err, text)
	}
	list := []map[string]string{}
	for _, row := range rows[1:] {
		m := map[string]string{}
		for i, name := range rows[0] {
			m[name] = row[i]
		}
		list = append(list, m)
	}
	return list
}

func download(s *store, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8765"+path, nil))
	return w
}

func TestPlanSheet(t *testing.T) {
	s := testStore(t)
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":0,"courses":["CS9999901","TCG500301","CS1000301","CS1000302","CS5000301"],"wishes":["CS1000302","CS1000301"],"required":["TCG500301"]}`)
	request(s, "PUT", "/api/comments/CS1000301", `{"text":"-先問\"加簽\", 再決定\n第二行"}`)
	request(s, "PUT", "/api/comments/CS9999901", `{"text":"停開了？"}`)
	w := download(s, "/api/plan.csv")
	if h := w.Header(); w.Code != 200 || h.Get("Content-Type") != "text/csv; charset=utf-8" || h.Get("Content-Disposition") != `attachment; filename="plan-1152.csv"` {
		t.Errorf("%d, %v", w.Code, h)
	}
	rows := readSheet(t, w.Body.String())
	order := []string{}
	for _, r := range rows {
		order = append(order, r["課號"]+r["課表"]+r["志願"])
	}
	if got := strings.Join(order, " "); got != "CS1000302備選1 CS1000301備選2 CS5000301已選 TCG500301必修課 CS9999901已選" {
		t.Fatalf("rows are %s", got)
	}
	for name, want := range map[string]string{"課名": "臺灣Ａ", "開課單位": "資訊工程系", "時間": "週一 3–4", "學分": "3", "選課人數": "10", "人數上限": "10", "剩餘名額": "0",
		"衝堂": "CS5000301 B", "留言": "'-先問\"加簽\", 再決定\n第二行"} {
		if got := rows[1][name]; got != want {
			t.Errorf("%s is %q, not %q", name, got, want)
		}
	}
	if r := rows[0]; r["人數上限"] != "不限" || r["剩餘名額"] != "" || r["留言"] != "" {
		t.Errorf("a course without a limit or comment: %v", r)
	}
	if rows[2]["時間"] != "週一 4、週三 1" || rows[3]["標籤"] != "PBL" || rows[4]["留言"] != "停開了？" {
		t.Errorf("rows are %v", rows[2:])
	}
	// Without the settled course at the same time, the first choice is no longer a backup.
	request(s, "PUT", "/api/plan", `{"semester":"1152","rev":1,"courses":["CS1000301","CS1000302"],"wishes":["CS1000302","CS1000301"]}`)
	if rows := readSheet(t, download(s, "/api/plan.csv").Body.String()); rows[0]["課表"] != "志願" || rows[1]["課表"] != "備選" || rows[1]["衝堂"] != "" {
		t.Errorf("ranked rows are %v", rows)
	}
}

func TestCoursesSheet(t *testing.T) {
	s := testStore(t)
	request(s, "PUT", "/api/comments/CS1000302", `{"text":"想旁聽"}`)
	rows := readSheet(t, download(s, "/api/courses.csv?q=%E5%8F%B0%E7%81%A3a").Body.String())
	if len(rows) != 2 || rows[1]["課號"] != "CS1000302" || rows[1]["留言"] != "想旁聽" || rows[1]["課表"] != "" {
		t.Errorf("rows are %v", rows)
	}
	// Every match, and not only the first 20 as in the JSON answer.
	c := s.current.Load()
	for i := range 40 {
		c.Courses = append(c.Courses, &Course{Code: "MA10003" + string(rune('A'+i/10)) + string(rune('0'+i%10)), Name: "Many"})
	}
	for path, want := range map[string]int{"/api/courses.csv?q=many": 40, "/api/courses.csv?q=many&limit=5": 5, "/api/courses.csv?q=many&offset=30": 10, "/api/courses.csv?q=none": 0} {
		if n := len(readSheet(t, download(s, path).Body.String())); n != want {
			t.Errorf("%s: %d rows, not %d", path, n, want)
		}
	}
	if code, answer := request(s, "GET", "/api/courses.csv?colour=red", ""); code != 400 || answer["error"] == nil {
		t.Errorf("unknown filter: %d, %v", code, answer)
	}
}

func TestCell(t *testing.T) {
	for text, want := range map[string]string{"=1+1": "'=1+1", "+1": "'+1", "-a": "'-a", "@a": "'@a", "a=b": "a=b", "": "", "a\x1b[2J\u202eb\nc\r\t": "a[2Jb\nc", "👩‍🎓": "👩‍🎓"} {
		if got := cell(text); got != want {
			t.Errorf("%q became %q, not %q", text, got, want)
		}
	}
}

func TestCommandSheet(t *testing.T) {
	s := testStore(t)
	x := newTerminal(t, s.handler())
	x.ok("plan add CS1000301")
	request(s, "PUT", "/api/comments/CS1000301", `{"text":"note"}`)
	for line, path := range map[string]string{"plan -csv": "/api/plan.csv", "search 台灣a -csv": "/api/courses.csv?q=%E5%8F%B0%E7%81%A3a"} {
		if out := x.ok(line, "note"); out != download(s, path).Body.String() {
			t.Errorf("%s differs from the API:\n%s", line, out)
		}
	}
	file := filepath.Join(t.TempDir(), "plan.csv")
	for range 2 { // the second time replaces it
		if out := x.ok("plan -csv -o "+file, "Saved "+file); out != "" {
			t.Errorf("-o also prints %q", out)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != download(s, "/api/plan.csv").Body.String() {
		t.Errorf("the file has %q, %v", b, err)
	}
	for _, line := range []string{"plan -csv -json", "search a -csv -json", "plan -o x.csv", "plan add CS1000302 -csv", "status -csv", "plan -csv -o"} {
		x.no(line, 2, "see course-query help")
	}
	x.no("search -csv -dept XX", 1, "has no courses")
	x.no("plan -csv -o "+filepath.Join(file, "no"), 1, "plan.csv")
}
