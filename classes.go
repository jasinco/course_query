package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// classGap separates requests for class lists. They are small, but easy to ask for many times in a row.
var classGap = 10 * time.Second

// Class is what the school lists for one year of a department's four-year programme (四技). It includes courses
// that other departments offer, such as 國文.
type Class struct {
	Semester string   `json:"semester"`
	Dept     string   `json:"dept"`
	Year     string   `json:"year"`
	AsOf     string   `json:"asof"`
	Courses  []string `json:"courses"`
	Others   []string `json:"others"` // listed by name only, such as 體育必修課程
}

// classDepts lists the departments that have classes in this semester.
func (c *Catalog) classDepts() []string {
	found := []string{}
	for _, course := range c.Courses {
		dept, level := course.Code[:2], course.Code[2]
		if colleges[dept] != "" && level >= '1' && level <= '4' && !slices.Contains(found, dept) {
			found = append(found, dept)
		}
	}
	return found
}

// class returns today's list, asking the school for it if necessary. An older list is better than none.
func (s *store) class(ctx context.Context, dept, year string) (*Class, error) {
	s.classes.Lock()
	defer s.classes.Unlock()
	semester := s.current.Load().Semester
	path := filepath.Join(filepath.Dir(s.path), "class-"+semester+"-"+dept+"-"+year+".json")
	var saved *Class
	if b, err := os.ReadFile(path); err == nil {
		c := new(Class)
		if json.Unmarshal(b, c) == nil && c.AsOf != "" {
			saved = c
		}
	}
	if saved != nil && saved.AsOf[:min(10, len(saved.AsOf))] == time.Now().Format(time.DateOnly) {
		return saved, nil
	}

	// Someone who is stepping through the years has moved on by the time it is their turn, and then nothing is sent.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Until(s.lastClass.Add(classGap))):
	}
	if !s.busy.TryLock() {
		s.busy.Lock()
		time.Sleep(pause)
	}
	defer s.busy.Unlock()
	c := &Class{Semester: semester, Dept: dept, Year: year, Courses: []string{}, Others: []string{}}
	err := s.throttle.small(func() error {
		defer func() { s.lastClass = time.Now() }()
		return c.fetch()
	})
	if err != nil {
		if saved != nil {
			log.Printf("Using the class list from %s: %v", saved.AsOf, err)
			return saved, nil
		}
		return nil, err
	}
	log.Printf("Class %s %s: %d courses", dept, year, len(c.Courses))
	b, err := json.Marshal(c)
	if err = errors.Join(err, replaceFile(path, b)); err != nil {
		log.Printf("Could not save the class list for next time: %v", err)
	}
	return c, nil
}

func (c *Class) fetch() error {
	// The code of a class is its college, B0 for 四技, its department and its year.
	query := map[string]string{"Semester": c.Semester, "Language": "zh", "EduCode": colleges[c.Dept] + "B0" + c.Dept + c.Year}
	var rows []row
	if err := ask("CourseSchedule", query, &rows); err != nil {
		return err
	}
	for _, r := range rows {
		if _, ok := r["CourseNo"]; !ok {
			return errors.New("the school's class list has no CourseNo")
		}
		code, name := text(r["CourseNo"]), html.UnescapeString(text(r["CourseName"]))
		// A course that meets in several blocks has several rows.
		if codeForm.MatchString(code) {
			if !slices.Contains(c.Courses, code) {
				c.Courses = append(c.Courses, code)
			}
		} else if name != "" && !slices.Contains(c.Others, name) {
			c.Others = append(c.Others, name)
		}
	}
	c.AsOf = time.Now().Format(time.RFC3339)
	return nil
}

func (s *store) postClass(w http.ResponseWriter, r *http.Request) {
	dept, year := r.PathValue("dept"), r.PathValue("year")
	if colleges[dept] == "" || len(year) != 1 || year < "1" || year > "4" {
		refuse(w, http.StatusNotFound, fmt.Errorf("no class %s/%s; use a department such as CS and a year from 1 to 4", dept, year))
		return
	}
	c, err := s.class(r.Context(), dept, year)
	if err != nil {
		log.Printf("No class list for %s %s: %v", dept, year, err)
		s.notNow(w, err)
		return
	}
	reply(w, http.StatusOK, c)
}
