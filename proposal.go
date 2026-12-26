package main

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Proposal is a ranking for agents to work on, apart from the user's own. Nothing in it counts until the user has
// decided to pull it into the timetable, whole or course by course.
type Proposal struct {
	Semester string            `json:"semester"`
	Rev      int               `json:"rev"`     // goes up with every change and decision
	State    string            `json:"state"`   // see below
	Wishes   []string          `json:"wishes"`  // first choice first
	Reasons  map[string]string `json:"reasons"` // why a course is there, by its code
	Note     string            `json:"note"`    // about the whole, for the user
}

const (
	stateNone      = "none" // there is no course in it
	stateOpen      = "open" // it waits for the user
	statePulled    = "pulled"
	stateDismissed = "dismissed"

	maxReason = 200
	maxNote   = 1000
)

func (f *planFiles) proposalPath(semester string) string {
	return filepath.Join(f.dir, "proposal-"+semester+".json")
}

func (f *planFiles) readProposal(semester string) (*Proposal, error) {
	x := &Proposal{State: stateNone}
	if err := readOwn(f.proposalPath(semester), x); err != nil {
		return nil, err
	}
	x.Semester = semester
	if x.Wishes == nil {
		x.Wishes = []string{}
	}
	if x.Reasons == nil {
		x.Reasons = map[string]string{}
	}
	return x, nil
}

func (f *planFiles) loadProposal(semester string) (*Proposal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readProposal(semester)
}

var errStaleProposal = errors.New("the proposal has changed since that rev")

// changeProposal applies edit to the proposal if it still has this rev. It returns the version now in the file.
func (f *planFiles) changeProposal(semester string, rev int, edit func(*Proposal) error) (*Proposal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	x, err := f.readProposal(semester)
	if err != nil {
		return nil, err
	}
	if x.Rev != rev {
		return x, errStaleProposal
	}
	if err := edit(x); err != nil {
		return nil, err
	}
	x.Rev++
	return x, f.write(f.proposalPath(semester), x)
}

// check refuses what the user could not rank, so that an agent hears of its mistakes at once.
func (x *Proposal) check(c *Catalog, p *Plan) error {
	if len(x.Wishes) > maxCourses {
		return fmt.Errorf("more than %d courses", maxCourses)
	}
	for i, code := range x.Wishes {
		switch {
		case c.find(code) == nil:
			return fmt.Errorf("no course %s in semester %s", code, c.Semester)
		case slices.Contains(x.Wishes[:i], code):
			return fmt.Errorf("%s is listed twice in wishes", code)
		case slices.Contains(p.Required, code):
			return fmt.Errorf("%s is a required class that the school has already given, so it cannot be ranked", code)
		}
	}
	for code, why := range x.Reasons {
		if !slices.Contains(x.Wishes, code) {
			return fmt.Errorf("%s has a reason but is not in wishes", code)
		}
		if utf8.RuneCountInString(why) > maxReason {
			return fmt.Errorf("the reason for %s has more than %d characters", code, maxReason)
		}
	}
	if utf8.RuneCountInString(x.Note) > maxNote {
		return fmt.Errorf("the note has more than %d characters", maxNote)
	}
	return nil
}

// pull returns the plan with courses of the proposal in it: those in only, or all of them in their order if only is
// empty. Nothing is ever taken from the user: choices that the proposal leaves out go last, and required classes stay.
func (x *Proposal) pull(c *Catalog, p *Plan, only []string) *Plan {
	next := &Plan{Semester: p.Semester, Rev: p.Rev, Courses: slices.Clone(p.Courses), Wishes: slices.Clone(p.Wishes), Required: slices.Clone(p.Required)}
	order := slices.DeleteFunc(slices.Clone(x.Wishes), func(code string) bool {
		return slices.Contains(p.Required, code) || c.find(code) == nil && !slices.Contains(p.Courses, code)
	})
	if len(only) == 0 {
		next.Wishes = slices.Clone(order)
		for _, code := range p.Wishes {
			if !slices.Contains(order, code) {
				next.Wishes = append(next.Wishes, code)
			}
		}
	}
	for i, code := range order {
		if len(only) > 0 {
			if !slices.Contains(only, code) {
				continue
			}
			next.Wishes = without(next.Wishes, code)
			next.Wishes = slices.Insert(next.Wishes, beside(next.Wishes, order, i), code)
		}
		if !slices.Contains(next.Courses, code) {
			next.Courses = append(next.Courses, code)
		}
	}
	return next
}

// beside finds the place among wishes for order[i]: after the nearest course before it in order that is there, or else
// ahead of the nearest one after it.
func beside(wishes, order []string, i int) int {
	for j := i - 1; j >= 0; j-- {
		if at := slices.Index(wishes, order[j]); at >= 0 {
			return at + 1
		}
	}
	for _, code := range order[i+1:] {
		if at := slices.Index(wishes, code); at >= 0 {
			return at
		}
	}
	return len(wishes)
}

// proposalView is the proposal with what the timetable would be if the user pulled all of it.
type proposalView struct {
	*Proposal
	After   *Plan        `json:"after"`
	Details []courseView `json:"details"`
}

func (c *Catalog) viewProposal(x *Proposal, p *Plan, m personal) proposalView {
	t := c.lay(p)
	t.personal = m
	v := proposalView{x, x.pull(c, p, nil), []courseView{}}
	for _, code := range x.Wishes {
		if o := c.find(code); o != nil {
			v.Details = append(v.Details, t.view(o))
		}
	}
	return v
}

func (s *store) getProposal(w http.ResponseWriter, _ *http.Request) {
	c, p, m, ok := s.lookup(w)
	if !ok {
		return
	}
	x, err := s.plans.loadProposal(c.Semester)
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, c.viewProposal(x, p, m))
}

// answerProposal sends the outcome of a change to the proposal.
func answerProposal(w http.ResponseWriter, c *Catalog, x *Proposal, p *Plan, m personal, err error) {
	switch {
	case errors.Is(err, errStaleProposal):
		reply(w, http.StatusConflict, map[string]any{"error": err.Error(), "proposal": c.viewProposal(x, p, m)})
	case err != nil:
		refuse(w, http.StatusInternalServerError, err)
	default:
		reply(w, http.StatusOK, c.viewProposal(x, p, m))
	}
}

// putProposal is for agents. Whatever the user decided about an earlier version, the new one waits for them again.
func (s *store) putProposal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Semester *string
		Rev      *int
		Wishes   *[]string
		Reasons  map[string]string // may be left out, like the note
		Note     string
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Semester == nil || body.Rev == nil || body.Wishes == nil {
		refuse(w, http.StatusBadRequest, errors.New("semester, rev and wishes are all required"))
		return
	}
	c, p, m, ok := s.lookup(w)
	if !ok {
		return
	}
	next := &Proposal{Wishes: *body.Wishes, Reasons: map[string]string{}, Note: strings.TrimSpace(body.Note)}
	for code, why := range body.Reasons {
		if why = strings.TrimSpace(why); why != "" {
			next.Reasons[code] = why
		}
	}
	err := next.check(c, p)
	if *body.Semester != c.Semester {
		err = fmt.Errorf("the current semester is %s, not %s", c.Semester, *body.Semester)
	}
	if err != nil {
		refuse(w, http.StatusBadRequest, err)
		return
	}
	x, err := s.plans.changeProposal(c.Semester, *body.Rev, func(x *Proposal) error {
		x.Wishes, x.Reasons, x.Note, x.State = append([]string{}, next.Wishes...), next.Reasons, next.Note, stateOpen
		if len(x.Wishes) == 0 {
			x.State = stateNone
		}
		return nil
	})
	answerProposal(w, c, x, p, m, err)
}

// putProposalState turns a proposal down, or lets it wait again.
func (s *store) putProposalState(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rev   *int
		State string
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Rev == nil || body.State != stateDismissed && body.State != stateOpen {
		refuse(w, http.StatusBadRequest, errors.New(`rev is required, and state: "dismissed" or "open"`))
		return
	}
	c, p, m, ok := s.lookup(w)
	if !ok {
		return
	}
	empty := false
	x, err := s.plans.changeProposal(c.Semester, *body.Rev, func(x *Proposal) error {
		if empty = x.State == stateNone; empty {
			return errors.New("there is no proposal")
		}
		x.State = body.State
		return nil
	})
	if empty {
		refuse(w, http.StatusBadRequest, err)
		return
	}
	answerProposal(w, c, x, p, m, err)
}

// postPull moves the proposal, or some courses of it, into the user's own ranking.
func (s *store) postPull(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rev     *int
		Courses []string // all if left out
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Rev == nil {
		refuse(w, http.StatusBadRequest, errors.New("rev is required: that of the proposal which the user has agreed to"))
		return
	}
	c, p, m, ok := s.lookup(w)
	if !ok {
		return
	}
	var wrong error
	x, err := s.plans.changeProposal(c.Semester, *body.Rev, func(x *Proposal) error {
		if x.State == stateNone {
			wrong = errors.New("there is no proposal to pull")
		}
		for _, code := range body.Courses {
			if !slices.Contains(x.Wishes, code) {
				wrong = fmt.Errorf("%s is not in the proposal", code)
			}
		}
		if wrong != nil {
			return wrong
		}
		// The timetable is read again: the proposal is locked by now, and so is everything else in the folder.
		now, err := s.plans.read(c.Semester)
		if err != nil {
			return err
		}
		if p, err = s.plans.store(now, x.pull(c, now, body.Courses)); err != nil {
			return err
		}
		if all := x.pull(c, p, nil); slices.Equal(all.Wishes, p.Wishes) {
			x.State = statePulled // nothing is left to decide
		}
		return nil
	})
	switch {
	case wrong != nil:
		refuse(w, http.StatusBadRequest, wrong)
	case err != nil:
		answerProposal(w, c, x, p, m, err)
	default:
		reply(w, http.StatusOK, map[string]any{"plan": c.view(p, m), "proposal": c.viewProposal(x, p, m)})
	}
}
