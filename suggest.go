package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// suggest is the command for the proposal, the ranking that agents work on.
func (c *command) suggest(args []string) error {
	at, growth, why := 0, 0, ""
	words, err := c.parse(args, func(f *flag.FlagSet) {
		f.IntVar(&at, "at", 0, "")
		f.IntVar(&growth, "growth", usualGrowth, "")
		f.StringVar(&why, "why", "", "")
	})
	if err != nil {
		return err
	}
	action := ""
	if len(words) > 0 {
		action, words = words[0], words[1:]
	}
	codes := []string{}
	for _, word := range words {
		codes = append(codes, strings.ToUpper(word))
	}
	switch {
	case !slices.Contains([]string{"", "set", "add", "remove", "rank", "why", "note", "clear", "odds", "pull", "dismiss"}, action):
		return usageError(fmt.Sprintf("unknown command \"suggest %s\"", action))
	case slices.Contains([]string{"add", "remove", "rank", "why"}, action) && len(codes) == 0:
		return usageError("suggest " + action + " needs a course code")
	case action == "rank" && len(codes) > 1:
		return usageError("suggest rank takes one course code")
	case slices.Contains([]string{"", "clear", "odds", "dismiss"}, action) && len(words) > 0:
		return usageError(fmt.Sprintf("suggest %s does not take %q", action, words[0]))
	case at != 0 && action != "rank" && !(action == "add" && len(codes) == 1):
		return usageError("-at goes with suggest rank, or suggest add with one course")
	case action == "rank" && at == 0:
		return usageError("suggest rank needs -at N")
	case why != "" && action != "rank" && !(action == "add" && len(codes) == 1):
		return usageError("-why goes with suggest rank, or suggest add with one course")
	case growth != usualGrowth && action != "odds":
		return usageError("-growth goes with suggest odds")
	}
	switch action {
	case "":
		answer, err := c.call("GET", "proposal", nil)
		if err != nil {
			return err
		}
		return c.showProposal(answer)
	case "odds":
		return c.proposalOdds(growth)
	case "pull":
		return c.pull(codes)
	case "dismiss":
		return c.dismiss()
	case "set":
		if len(codes) == 0 {
			body, err := io.ReadAll(c.in)
			if err != nil {
				return err
			}
			answer, err := c.call("PUT", "proposal", body)
			if err != nil {
				return err
			}
			return c.showProposal(answer)
		}
	}
	return c.propose(func(x *Proposal) error {
		switch action {
		case "set":
			x.Wishes = codes
		case "clear":
			x.Wishes, x.Note = nil, ""
		case "note":
			x.Note = strings.Join(words, " ")
		case "why":
			if !slices.Contains(x.Wishes, codes[0]) {
				return fmt.Errorf("%s is not in the proposal", codes[0])
			}
			x.Reasons[codes[0]] = strings.Join(words[1:], " ")
		}
		if action == "add" || action == "remove" || action == "rank" {
			for _, code := range codes {
				had := slices.Contains(x.Wishes, code)
				if had == (action == "add") {
					return fmt.Errorf("%s is %s in the proposal", code, map[bool]string{true: "already", false: "not"}[had])
				}
				x.Wishes = without(x.Wishes, code)
				if action == "remove" {
					continue
				}
				last := len(x.Wishes) + 1
				if at < 0 || at > last {
					return fmt.Errorf("-at must be from 1 to %d", last)
				}
				if at > 0 {
					last = at
				}
				x.Wishes = slices.Insert(x.Wishes, last-1, code)
				if why != "" {
					x.Reasons[code] = why
				}
			}
		}
		for code := range x.Reasons {
			if !slices.Contains(x.Wishes, code) {
				delete(x.Reasons, code)
			}
		}
		return nil
	})
}

// propose applies edit to the proposal. One that is empty, or that the user has decided about, is done with, so the next
// one starts from the user's own ranking.
func (c *command) propose(edit func(*Proposal) error) error {
	answer, err := c.call("GET", "proposal", nil)
	if err != nil {
		return err
	}
	for range 4 {
		var now proposalView
		if err := json.Unmarshal(answer, &now); err != nil {
			return err
		}
		if now.Proposal == nil {
			return errors.New("the planner sent no proposal")
		}
		x := now.Proposal
		if x.State != stateOpen {
			answer, err := c.call("GET", "plan", nil)
			if err != nil {
				return err
			}
			var mine Plan
			if err := json.Unmarshal(answer, &mine); err != nil {
				return err
			}
			x.Wishes, x.Note, x.Reasons = mine.Wishes, "", nil
		}
		if x.Reasons == nil {
			x.Reasons = map[string]string{}
		}
		if err := edit(x); err != nil {
			return err
		}
		if x.Wishes == nil {
			x.Wishes = []string{}
		}
		body, err := json.Marshal(x)
		if err != nil {
			return err
		}
		saved, err := c.call("PUT", "proposal", body)
		var refused *apiError
		if errors.As(err, &refused) && refused.status == http.StatusConflict {
			var newer struct{ Proposal json.RawMessage }
			if err := json.Unmarshal(refused.body, &newer); err != nil {
				return err
			}
			answer = newer.Proposal
			continue
		}
		if err != nil {
			return err
		}
		return c.showProposal(saved)
	}
	return errors.New("the proposal keeps changing; try again")
}

func (c *command) proposal() (*proposalView, error) {
	answer, err := c.call("GET", "proposal", nil)
	if err != nil {
		return nil, err
	}
	v := &proposalView{}
	if err := json.Unmarshal(answer, v); err != nil {
		return nil, err
	}
	if v.Proposal == nil || v.After == nil {
		return nil, errors.New("the planner sent no proposal")
	}
	return v, nil
}

func (c *command) pull(codes []string) error {
	v, err := c.proposal()
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"rev": v.Rev, "courses": codes})
	if err != nil {
		return err
	}
	answer, err := c.call("POST", "proposal/pull", body)
	if err != nil {
		return err
	}
	if c.json {
		_, err := c.read(answer, nil)
		return err
	}
	var done struct{ Plan json.RawMessage }
	if err := json.Unmarshal(answer, &done); err != nil {
		return err
	}
	return c.showPlan(done.Plan)
}

func (c *command) dismiss() error {
	v, err := c.proposal()
	if err != nil {
		return err
	}
	answer, err := c.call("PUT", "proposal/state", fmt.Appendf(nil, `{"rev":%d,"state":%q}`, v.Rev, stateDismissed))
	if err != nil {
		return err
	}
	return c.showProposal(answer)
}

// proposalOdds compares the chances of the user's ranking with those after pulling the proposal.
func (c *command) proposalOdds(growth int) error {
	v, err := c.proposal()
	if err != nil {
		return err
	}
	if v.State == stateNone {
		return errors.New("there is no proposal")
	}
	q := url.Values{"growth": {strconv.Itoa(growth)}, "courses": {strings.Join(v.After.Courses, ",")}, "wishes": {strings.Join(v.After.Wishes, ",")}, "required": {strings.Join(v.After.Required, ",")}}
	answer, err := c.call("GET", "plan/odds?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	var then, now oddsView
	if done, err := c.read(answer, &then); done || err != nil {
		return err
	}
	if answer, err = c.call("GET", "plan/odds?growth="+strconv.Itoa(growth), nil); err != nil {
		return err
	}
	if err := json.Unmarshal(answer, &now); err != nil {
		return err
	}
	names, err := c.named(then.Subjects)
	if err != nil {
		return err
	}
	c.say("Estimated chances after pulling the proposal, if %d%% more register. Numbers as of %s.", then.Growth, shortTime(then.AsOf))
	c.showSubjects(then.Subjects, names, nil)
	for _, s := range then.Subjects {
		was := "not ranked"
		if i := slices.IndexFunc(now.Subjects, func(o subjectOdds) bool { return o.Subject == s.Subject }); i >= 0 {
			was = likely(now.Subjects[i].Chance)
		}
		if is := likely(s.Chance); was != is {
			c.say("%s: %s now, %s then", s.Subject, was, is)
		}
	}
	c.say("How other students rank a course is not known, so take these as a rough guide.")
	return nil
}

func (c *command) showProposal(answer []byte) error {
	var v proposalView
	if done, err := c.read(answer, &v); done || err != nil {
		return err
	}
	if v.Proposal == nil || v.After == nil {
		return errors.New("the planner sent no proposal")
	}
	if v.State == stateNone {
		c.say("There is no proposal. The first change starts one from the user's own ranking.")
		return nil
	}
	c.say("Proposal for semester %s, version %d: %s", v.Semester, v.Rev, map[string]string{
		stateOpen: "waiting for the user", statePulled: "the user has pulled it", stateDismissed: "the user has turned it down"}[v.State])
	if v.Note != "" {
		c.say("%s", v.Note)
	}
	rows := [][]string{}
	for i, code := range v.Wishes {
		k := slices.IndexFunc(v.Details, func(o courseView) bool { return o.Code == code })
		if k < 0 {
			rows = append(rows, []string{fmt.Sprintf("%d", i+1), "not in this semester's data", code})
			continue
		}
		o, now := v.Details[k], "new"
		switch {
		case o.Wish == i+1:
			now = "same"
		case o.Wish > 0:
			now = fmt.Sprintf("now %d", o.Wish)
		case o.Planned:
			now = "not ranked yet"
		}
		rows = append(rows, append(append([]string{strconv.Itoa(i + 1), now}, courseRow(o.Course, "")...), v.Reasons[code]))
	}
	c.table(rows)
	if left := slices.DeleteFunc(slices.Clone(v.After.Wishes), func(code string) bool { return slices.Contains(v.Wishes, code) }); len(left) > 0 {
		c.say("Not in it, so last after a pull: %s", strings.Join(left, ", "))
	}
	if v.State == stateOpen {
		c.say("The timetable has not changed. The user decides in the page, or tells you to run \"suggest pull\".")
	}
	return nil
}
