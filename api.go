package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"slices"
	"time"
)

//go:embed API.md
var manual []byte

// courseView is a course as the API returns it, with what follows from its data and from the timetable.
type courseView struct {
	*Course
	Level     string   `json:"level"`
	Left      *float64 `json:"left"`
	Planned   bool     `json:"planned"`
	Starred   bool     `json:"starred"`
	Wish      int      `json:"wish,omitempty"`
	Clashes   []string `json:"clashes"`
	CanBackUp bool     `json:"canBackUp,omitempty"`
	Comment   string   `json:"comment,omitempty"`
}

func (t *table) view(c *Course) courseView {
	return courseView{c, c.level(), c.left(), t.has(c.Code), slices.Contains(t.personal.stars.Stars, c.Code), t.rank[c.Code], t.clashes(c), t.canBackUp(c),
		t.personal.comments.Comments[c.Code]}
}

// planView is the plan with its outcome. Sending it back with changed courses or wishes is a valid update.
type planView struct {
	*Plan
	Summary summary      `json:"summary"`
	Details []courseView `json:"details"`
}

func (c *Catalog) view(p *Plan, m personal) planView {
	t := c.lay(p)
	t.personal = m
	v := planView{p, t.summary(), []courseView{}}
	for _, course := range t.courses {
		v.Details = append(v.Details, t.view(course))
	}
	return v
}

type status struct {
	Semester    string            `json:"semester"`
	AsOf        string            `json:"asof"`
	Courses     int               `json:"courses"`
	PlanRev     int               `json:"planRev"`
	CommentsRev int               `json:"commentsRev"`
	StarsRev    int               `json:"starsRev"`
	ProposalRev int               `json:"proposalRev"`
	Refreshing  bool              `json:"refreshing"`
	NextRefresh *time.Time        `json:"nextRefresh"` // null if one is allowed now
	Files       map[string]string `json:"files"`
}

func (s *store) status() (*status, error) {
	c := s.current.Load()
	p, err := s.plans.load(c.Semester)
	if err != nil {
		return nil, err
	}
	m, err := s.plans.personal(c.Semester)
	if err != nil {
		return nil, err
	}
	x, err := s.plans.loadProposal(c.Semester)
	if err != nil {
		return nil, err
	}
	now := &status{Semester: c.Semester, AsOf: c.AsOf, Courses: len(c.Courses), PlanRev: p.Rev, CommentsRev: m.comments.Rev, StarsRev: m.stars.Rev, ProposalRev: x.Rev,
		Files: map[string]string{"courses": s.path, "plan": s.plans.path(c.Semester), "comments": s.plans.commentsPath(c.Semester), "stars": s.plans.starsPath(c.Semester),
			"proposal": s.plans.proposalPath(c.Semester)}}
	if s.busy.TryLock() {
		if until := s.throttle.Until; time.Now().Before(until) {
			now.NextRefresh = &until
		}
		s.busy.Unlock()
	} else {
		now.Refreshing = true
	}
	return now, nil
}

func reply(w http.ResponseWriter, code int, body any) {
	b, err := json.Marshal(body)
	if err != nil {
		code, b = http.StatusInternalServerError, []byte(`{"error":"cannot write the answer"}`)
		log.Print(err)
	}
	send(w, code, "application/json", b)
}

func refuse(w http.ResponseWriter, code int, err error) {
	reply(w, code, map[string]string{"error": err.Error()})
}

func send(w http.ResponseWriter, code int, kind string, body []byte) {
	w.Header().Set("Content-Type", kind+"; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	w.Write(body)
}

func (s *store) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		send(w, http.StatusOK, "text/html", page)
	})
	// Any website can load this file as a script, so nothing personal may go in it.
	mux.HandleFunc("GET /courses.js", func(w http.ResponseWriter, _ *http.Request) {
		b, err := s.script.of(s.current.Load())
		if err != nil {
			refuse(w, http.StatusInternalServerError, err)
			return
		}
		send(w, http.StatusOK, "text/javascript", b)
	})
	mux.HandleFunc("GET /api", func(w http.ResponseWriter, _ *http.Request) {
		send(w, http.StatusOK, "text/markdown", manual)
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, _ *http.Request) {
		now, err := s.status()
		if err != nil {
			refuse(w, http.StatusInternalServerError, err)
			return
		}
		reply(w, http.StatusOK, now)
	})
	mux.HandleFunc("GET /api/events", s.getEvents)
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, s.current.Load())
	})
	mux.HandleFunc("GET /api/courses", s.getCourses)
	mux.HandleFunc("GET /api/courses.csv", s.getCourses)
	mux.HandleFunc("GET /api/courses/{code}", s.getCourse)
	mux.HandleFunc("GET /api/plan", s.getPlan)
	mux.HandleFunc("GET /api/plan.csv", s.getPlanSheet)
	mux.HandleFunc("PUT /api/plan", s.putPlan)
	mux.HandleFunc("GET /api/plan/odds", s.getOdds)
	mux.HandleFunc("GET /api/proposal", s.getProposal)
	mux.HandleFunc("PUT /api/proposal", s.putProposal)
	mux.HandleFunc("PUT /api/proposal/state", s.putProposalState)
	mux.HandleFunc("POST /api/proposal/pull", s.postPull)
	mux.HandleFunc("GET /api/comments", s.getComments)
	mux.HandleFunc("PUT /api/comments/{code}", s.putComment)
	mux.HandleFunc("GET /api/stars", s.getStars)
	mux.HandleFunc("PUT /api/stars/{code}", s.putStar)
	mux.HandleFunc("POST /api/refresh", s.postRefresh)
	mux.HandleFunc("POST /api/classes/{dept}/{year}", s.postClass)
	mux.HandleFunc("GET /api/grades", s.getGrades)
	mux.HandleFunc("POST /api/grades/{code}", s.postGrades)
	mux.HandleFunc("PUT /api/grades/token", s.putToken)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		refuse(w, http.StatusNotFound, fmt.Errorf("no %s %s; see GET /api", r.Method, r.URL.Path))
	})
	return local(mux)
}

// local turns away other websites. Their pages can reach this address from the user's browser, either directly or
// through a domain name of their own that points here.
func local(next http.Handler) http.Handler {
	sameSite := http.NewCrossOriginProtection()
	sameSite.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		refuse(w, http.StatusForbidden, errors.New("requests from other websites are not accepted"))
	}))
	next = sameSite.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			refuse(w, http.StatusForbidden, errors.New("use http://127.0.0.1 or http://localhost"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// lookup returns the current courses, and the plan, comments and stars for them.
func (s *store) lookup(w http.ResponseWriter) (*Catalog, *Plan, personal, bool) {
	c := s.current.Load()
	p, err := s.plans.load(c.Semester)
	var m personal
	if err == nil {
		m, err = s.plans.personal(c.Semester)
	}
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return nil, nil, m, false
	}
	return c, p, m, true
}

func (s *store) getCourses(w http.ResponseWriter, r *http.Request) {
	c, p, m, ok := s.lookup(w)
	if !ok {
		return
	}
	q, err := readQuery(r.URL.Query(), c)
	if err != nil {
		refuse(w, http.StatusBadRequest, err)
		return
	}
	t := c.lay(p)
	t.personal = m
	hits := c.search(q, t)
	sheet := r.URL.Path == "/api/courses.csv"
	if sheet && !r.URL.Query().Has("limit") {
		q.limit = len(hits) // a file has no next page to ask for
	}
	some := hits[min(q.offset, len(hits)):min(q.offset+q.limit, len(hits))]
	if sheet {
		b, err := c.sheet(p, t, some, nil)
		sendSheet(w, "courses-"+c.Semester+".csv", b, err)
		return
	}
	list := []courseView{}
	for _, course := range some {
		list = append(list, t.view(course))
	}
	reply(w, http.StatusOK, map[string]any{"semester": c.Semester, "asof": c.AsOf, "total": len(hits), "offset": q.offset, "courses": list})
}

func (s *store) getCourse(w http.ResponseWriter, r *http.Request) {
	c, p, m, ok := s.lookup(w)
	if !ok {
		return
	}
	course := c.find(r.PathValue("code"))
	if course == nil {
		refuse(w, http.StatusNotFound, fmt.Errorf("no course %s in semester %s", r.PathValue("code"), c.Semester))
		return
	}
	t := c.lay(p)
	t.personal = m
	reply(w, http.StatusOK, t.view(course))
}

func (s *store) getPlan(w http.ResponseWriter, _ *http.Request) {
	if c, p, m, ok := s.lookup(w); ok {
		reply(w, http.StatusOK, c.view(p, m))
	}
}

// readBody reads the JSON that was sent into body, or refuses the request.
func readBody(w http.ResponseWriter, r *http.Request, body any) bool {
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		refuse(w, http.StatusUnsupportedMediaType, errors.New("Content-Type must be application/json"))
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(body); err != nil {
		refuse(w, http.StatusBadRequest, fmt.Errorf("unreadable JSON: %w", err))
		return false
	}
	return true
}

func (s *store) putPlan(w http.ResponseWriter, r *http.Request) {
	// Pointers, so that a forgotten field is an error and not an empty timetable.
	var body struct {
		Semester        *string
		Rev             *int
		Courses, Wishes *[]string
		Required        []string // may be left out
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Semester == nil || body.Rev == nil || body.Courses == nil || body.Wishes == nil {
		refuse(w, http.StatusBadRequest, errors.New("semester, rev, courses and wishes are all required"))
		return
	}
	next := &Plan{Semester: *body.Semester, Rev: *body.Rev, Courses: *body.Courses, Wishes: *body.Wishes, Required: body.Required}
	c := s.current.Load()
	if next.Semester != c.Semester {
		refuse(w, http.StatusBadRequest, fmt.Errorf("the current semester is %s, not %s", c.Semester, next.Semester))
		return
	}
	if err := next.check(); err != nil {
		refuse(w, http.StatusBadRequest, err)
		return
	}
	m, err := s.plans.personal(c.Semester)
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	saved, err := s.plans.save(next)
	switch {
	case errors.Is(err, errStale):
		reply(w, http.StatusConflict, map[string]any{"error": err.Error(), "plan": c.view(saved, m)})
	case err != nil:
		refuse(w, http.StatusInternalServerError, err)
	default:
		reply(w, http.StatusOK, c.view(saved, m))
	}
}

// notNow reports that the school's site could not be asked. until lets the page say when to try again, and keeps it
// quiet until then.
func (s *store) notNow(w http.ResponseWriter, err error) {
	var early *tooSoon
	code, until := http.StatusBadGateway, time.Time{}
	if errors.As(err, &early) {
		code, until = http.StatusTooManyRequests, early.until
	} else {
		s.busy.Lock()
		until = s.throttle.Until
		s.busy.Unlock()
	}
	reply(w, code, map[string]string{"error": err.Error(), "until": until.Format(time.RFC3339)})
}

func (s *store) postRefresh(w http.ResponseWriter, _ *http.Request) {
	if _, err := s.refresh(); err != nil {
		log.Printf("No refresh: %v", err)
		s.notNow(w, err)
		return
	}
	now, err := s.status()
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, now)
}
