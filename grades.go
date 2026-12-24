package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// gradesAPI belongs to myNTUST, where students share the grades of past courses. Its terms forbid scraping, so only
// this documented API is used, with a token that the user applied for: https://myntust.com/api
var gradesAPI = "https://myntust.com/api/v1"

const (
	gradesLife = 7 * 24 * time.Hour // new grades appear once a semester
	maxGrades  = 300                // requests in an hour, half of what the site allows
)

// gradesGap separates requests, which keeps them at half of what the site allows in a minute.
var gradesGap = time.Second

// Grades is how one past offering of a course was graded.
type Grades struct {
	Code         string         `json:"code"` // sections change, so this may differ from the course asked about
	Semester     string         `json:"semester"`
	Teacher      string         `json:"teacher"`
	SameTeacher  bool           `json:"sameTeacher"`
	GPA          float64        `json:"gpa"`
	Students     int            `json:"students"`
	Distribution map[string]int `json:"distribution"`
}

// gradesNote is a saved answer. Grades is null if the site has none.
type gradesNote struct {
	AsOf   time.Time `json:"asof"`
	Grades *Grades   `json:"grades"`
}

type gradeBook struct {
	mu    sync.Mutex
	known map[string]gradesNote // by semester and code, because the teacher may change

	asking sync.Mutex // held during a lookup; guards the rest
	last   time.Time
	until  time.Time // when to try again after a failure
	hour   time.Time // when the hour that sent counts began
	sent   int
}

var (
	errNoToken  = errors.New("no myNTUST token; the user can add one in the page, in the details of a course")
	errBadToken = errors.New("myNTUST did not accept the token")
	errNoGrades = errors.New("myNTUST has no grades for it")
)

func (s *store) gradesPath() string { return filepath.Join(filepath.Dir(s.path), "grades.json") }
func (s *store) tokenPath() string  { return filepath.Join(s.plans.dir, "myntust-token") }

func (s *store) token() string {
	b, err := os.ReadFile(s.tokenPath())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("Cannot read the myNTUST token: %v", err)
	}
	return strings.TrimSpace(string(b))
}

func (b *gradeBook) load(path string) {
	if data, err := os.ReadFile(path); err == nil {
		// An unreadable file counts as nothing saved.
		_ = json.Unmarshal(data, &b.known)
	}
}

func (b *gradeBook) get(key string) (gradesNote, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, ok := b.known[key]
	return n, ok
}

func (b *gradeBook) put(key string, n gradesNote, path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.known == nil {
		b.known = map[string]gradesNote{}
	}
	b.known[key] = n
	data, err := json.Marshal(b.known)
	return errors.Join(err, replaceFile(path, data))
}

// grades returns a saved answer from the last week, or asks myNTUST. An older answer is better than none.
func (s *store) grades(ctx context.Context, course *Course) (gradesNote, error) {
	b, key := &s.book, s.current.Load().Semester+"/"+course.Code
	saved, ok := b.get(key)
	if ok && time.Since(saved.AsOf) < gradesLife {
		return saved, nil
	}
	token := s.token()
	if token == "" {
		if ok {
			return saved, nil
		}
		return saved, errNoToken
	}
	b.asking.Lock()
	defer b.asking.Unlock()
	if again, ok := b.get(key); ok && time.Since(again.AsOf) < gradesLife {
		return again, nil
	}
	found, err := b.find(ctx, token, course)
	if err != nil && !errors.Is(err, errNoGrades) {
		if ok && ctx.Err() == nil {
			log.Printf("Using the grades from %s: %v", saved.AsOf.Format(time.DateOnly), err)
			return saved, nil
		}
		return saved, err
	}
	n := gradesNote{time.Now().Truncate(time.Second), found}
	if err := b.put(key, n, s.gradesPath()); err != nil {
		log.Printf("Could not save the grades for next time: %v", err)
	}
	return n, nil
}

type offering struct {
	Code     string `json:"course_no"`
	Name     string `json:"course_name"`
	Teacher  string `json:"lecturer"`
	Semester value  `json:"semester"`
}

// find looks for past offerings by name, because sections and sometimes codes change. The same teacher comes first,
// then the latest semester, then the same code.
func (b *gradeBook) find(ctx context.Context, token string, course *Course) (*Grades, error) {
	var list struct{ Data []offering }
	if err := b.ask(ctx, token, "courses?"+url.Values{"keyword": {course.Name}, "hasGrade": {"true"}, "limit": {"50"}}.Encode(), &list); err != nil {
		return nil, err
	}
	name := fold(course.Name)
	past := slices.DeleteFunc(list.Data, func(o offering) bool { return fold(o.Name) != name || !codeForm.MatchString(o.Code) })
	if len(past) == 0 {
		return nil, errNoGrades
	}
	score := func(o offering) string {
		return fmt.Sprint(b2i(sharesTeacher(o.Teacher, course.Teacher)), text(o.Semester), b2i(o.Code == course.Code))
	}
	best := slices.MaxFunc(past, func(x, y offering) int { return strings.Compare(score(x), score(y)) })
	var answer struct {
		Data struct {
			GPA          *float64
			Students     int            `json:"total_students"`
			Distribution map[string]int `json:"grade_distribution"`
		}
	}
	if err := b.ask(ctx, token, "grades/"+url.PathEscape(best.Code)+"/"+url.PathEscape(text(best.Semester)), &answer); err != nil {
		return nil, err
	}
	d := answer.Data
	if d.GPA == nil || d.Students == 0 {
		return nil, errNoGrades
	}
	return &Grades{best.Code, text(best.Semester), best.Teacher, sharesTeacher(best.Teacher, course.Teacher), *d.GPA, d.Students, d.Distribution}, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

var betweenTeachers = regexp.MustCompile(`[、，,;；/]`)

func sharesTeacher(a, b string) bool {
	names := betweenTeachers.Split(b, -1)
	return slices.ContainsFunc(betweenTeachers.Split(a, -1), func(x string) bool {
		x = fold(strings.TrimSpace(x))
		return x != "" && slices.ContainsFunc(names, func(y string) bool { return fold(strings.TrimSpace(y)) == x })
	})
}

// ask sends one request, slowly enough for the site, and not at all if the person has moved on.
func (b *gradeBook) ask(ctx context.Context, token, path string, into any) error {
	if time.Now().Before(b.until) {
		return &tooSoon{b.until}
	}
	if time.Since(b.hour) >= time.Hour {
		b.hour, b.sent = time.Now(), 0
	}
	if b.sent >= maxGrades {
		return &tooSoon{b.hour.Add(time.Hour)}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(b.last.Add(gradesGap))):
	}
	b.sent++
	defer func() { b.last = time.Now() }()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, gradesAPI+"/"+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "course-query")
	reply, err := client.Do(request)
	if err != nil {
		return err
	}
	defer reply.Body.Close()
	switch code := reply.StatusCode; {
	case code == http.StatusOK:
		if err := json.NewDecoder(io.LimitReader(reply.Body, 1<<20)).Decode(into); err != nil {
			return fmt.Errorf("unreadable answer from myNTUST: %w", err)
		}
		return nil
	case code == http.StatusUnauthorized, code == http.StatusForbidden:
		return errBadToken
	case code == http.StatusNotFound:
		return errNoGrades
	case code == http.StatusTooManyRequests:
		b.until = time.Now().Add(min(max(retryAfter(reply.Header.Get("Retry-After")), time.Minute), time.Hour))
		return &tooSoon{b.until}
	default:
		b.until = time.Now().Add(5 * time.Minute)
		return fmt.Errorf("myNTUST answered %s", reply.Status)
	}
}

// getGrades returns what is already saved, and never the token itself.
func (s *store) getGrades(w http.ResponseWriter, _ *http.Request) {
	found, semester := map[string]*Grades{}, s.current.Load().Semester+"/"
	s.book.mu.Lock()
	for key, n := range s.book.known {
		if code, ok := strings.CutPrefix(key, semester); ok {
			found[code] = n.Grades
		}
	}
	s.book.mu.Unlock()
	reply(w, http.StatusOK, map[string]any{"token": s.token() != "", "grades": found})
}

func (s *store) postGrades(w http.ResponseWriter, r *http.Request) {
	course := s.current.Load().find(r.PathValue("code"))
	if course == nil {
		refuse(w, http.StatusNotFound, fmt.Errorf("no course %s in semester %s", r.PathValue("code"), s.current.Load().Semester))
		return
	}
	n, err := s.grades(r.Context(), course)
	var early *tooSoon
	switch {
	case err == nil:
		reply(w, http.StatusOK, map[string]any{"code": course.Code, "asof": n.AsOf, "grades": n.Grades})
	case errors.Is(err, errNoToken), errors.Is(err, errBadToken):
		refuse(w, http.StatusConflict, err)
	case errors.As(err, &early):
		reply(w, http.StatusTooManyRequests, map[string]string{"error": err.Error(), "until": early.until.Format(time.RFC3339)})
	default:
		if r.Context().Err() == nil {
			log.Printf("No grades for %s: %v", course.Code, err)
		}
		refuse(w, http.StatusBadGateway, err)
	}
}

var tokenForm = regexp.MustCompile(`^[!-~]{1,500}$`)

// putToken saves the user's token where only they can read it. An empty one removes it.
func (s *store) putToken(w http.ResponseWriter, r *http.Request) {
	var body struct{ Token *string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&body); err != nil || body.Token == nil {
		refuse(w, http.StatusBadRequest, errors.New(`send {"token": "..."}`))
		return
	}
	token := strings.TrimSpace(*body.Token)
	if token != "" && !tokenForm.MatchString(token) {
		refuse(w, http.StatusBadRequest, errors.New("this does not look like a token"))
		return
	}
	// Removing the old file first makes sure that the new one gets its permissions from here.
	err := os.Remove(s.tokenPath())
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err == nil && token != "" {
		if err = os.MkdirAll(s.plans.dir, 0o755); err == nil {
			err = os.WriteFile(s.tokenPath(), []byte(token+"\n"), 0o600)
		}
	}
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, map[string]bool{"token": token != ""})
}
