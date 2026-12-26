package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Comments are what the user has written about courses, by course code. They are for the user alone, so they stay out
// of courses.js and are never sent to another site. They are not part of the timetable: a course can have one without
// being planned, and keeps it when it is removed.
type Comments struct {
	Semester string            `json:"semester"`
	Rev      int               `json:"rev"` // goes up with every change
	Comments map[string]string `json:"comments"`
}

const maxComment = 500

func (f *planFiles) commentsPath(semester string) string {
	return filepath.Join(f.dir, "comments-"+semester+".json")
}

// personal is what the user has added to courses for themselves.
type personal struct {
	comments Comments
	stars    Stars
}

func (f *planFiles) personal(semester string) (personal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, err := f.readComments(semester)
	if err != nil {
		return personal{}, err
	}
	s, err := f.readStars(semester)
	if err != nil {
		return personal{}, err
	}
	return personal{*c, *s}, nil
}

// readOwn reads one of the user's files into v. Without such a file, v stays as it is.
func readOwn(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		// Never treat a damaged file as an empty one, or the next change would replace it.
		return fmt.Errorf("cannot read %s: %w", path, err)
	}
	return nil
}

func writeOwn(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return replaceFile(path, append(b, '\n'))
}

func (f *planFiles) write(path string, v any) error {
	err := writeOwn(path, v)
	if err == nil {
		f.changed.ring()
	}
	return err
}

func (f *planFiles) readComments(semester string) (*Comments, error) {
	c := &Comments{}
	if err := readOwn(f.commentsPath(semester), c); err != nil {
		return nil, err
	}
	c.Semester = semester
	if c.Comments == nil {
		c.Comments = map[string]string{}
	}
	return c, nil
}

// comment replaces the comment on one course. An empty text removes it.
func (f *planFiles) comment(semester, code, text string) (*Comments, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, err := f.readComments(semester)
	if err != nil || c.Comments[code] == text {
		return c, err
	}
	c.Rev++
	if c.Comments[code] = text; text == "" {
		delete(c.Comments, code)
	}
	return c, f.write(f.commentsPath(semester), c)
}

func (s *store) getComments(w http.ResponseWriter, _ *http.Request) {
	m, err := s.plans.personal(s.current.Load().Semester)
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, m.comments)
}

func (s *store) putComment(w http.ResponseWriter, r *http.Request) {
	var body struct{ Text *string }
	if !readBody(w, r, &body) {
		return
	}
	code := r.PathValue("code")
	if !codeForm.MatchString(code) {
		refuse(w, http.StatusBadRequest, fmt.Errorf("%q is not a course code", code))
		return
	}
	if body.Text == nil {
		refuse(w, http.StatusBadRequest, errors.New(`text is required; "" removes the comment`))
		return
	}
	text := strings.TrimSpace(*body.Text)
	if utf8.RuneCountInString(text) > maxComment {
		refuse(w, http.StatusBadRequest, fmt.Errorf("a comment has at most %d characters", maxComment))
		return
	}
	c, err := s.plans.comment(s.current.Load().Semester, code, text)
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, c)
}
