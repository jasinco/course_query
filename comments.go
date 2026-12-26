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

func (f *planFiles) comments(semester string) (*Comments, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readComments(semester)
}

func (f *planFiles) readComments(semester string) (*Comments, error) {
	c := &Comments{}
	b, err := os.ReadFile(f.commentsPath(semester))
	if err == nil {
		err = json.Unmarshal(b, c)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		// As with a plan, a damaged file must not be replaced by the next change.
		return nil, fmt.Errorf("cannot read %s: %w", f.commentsPath(semester), err)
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
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return nil, err
	}
	return c, replaceFile(f.commentsPath(semester), append(b, '\n'))
}

func (s *store) getComments(w http.ResponseWriter, _ *http.Request) {
	c, err := s.plans.comments(s.current.Load().Semester)
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, c)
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
