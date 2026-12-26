package main

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
)

// Stars are the courses that the user wants to find again, in the order in which they were starred. Like comments, they
// are for the user alone and not part of the timetable.
type Stars struct {
	Semester string   `json:"semester"`
	Rev      int      `json:"rev"` // goes up with every change
	Stars    []string `json:"stars"`
}

func (f *planFiles) starsPath(semester string) string {
	return filepath.Join(f.dir, "stars-"+semester+".json")
}

func (f *planFiles) readStars(semester string) (*Stars, error) {
	s := &Stars{}
	if err := readOwn(f.starsPath(semester), s); err != nil {
		return nil, err
	}
	s.Semester = semester
	if s.Stars == nil {
		s.Stars = []string{}
	}
	return s, nil
}

// star adds or removes the star of one course.
func (f *planFiles) star(semester, code string, on bool) (*Stars, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, err := f.readStars(semester)
	if err != nil || slices.Contains(s.Stars, code) == on {
		return s, err
	}
	s.Rev++
	if on {
		s.Stars = append(s.Stars, code)
	} else {
		s.Stars = slices.DeleteFunc(s.Stars, func(o string) bool { return o == code })
	}
	return s, writeOwn(f.starsPath(semester), s)
}

func (s *store) getStars(w http.ResponseWriter, _ *http.Request) {
	m, err := s.plans.personal(s.current.Load().Semester)
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, m.stars)
}

func (s *store) putStar(w http.ResponseWriter, r *http.Request) {
	var body struct{ Starred *bool }
	if !readBody(w, r, &body) {
		return
	}
	code := r.PathValue("code")
	if !codeForm.MatchString(code) {
		refuse(w, http.StatusBadRequest, fmt.Errorf("%q is not a course code", code))
		return
	}
	if body.Starred == nil {
		refuse(w, http.StatusBadRequest, errors.New("starred is required: true or false"))
		return
	}
	now, err := s.plans.star(s.current.Load().Semester, code, *body.Starred)
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, now)
}
