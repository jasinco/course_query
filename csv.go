package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"
)

var sheetHead = []string{"課號", "課名", "教師", "開課單位", "時間", "教室", "學分", "必選修", "通識向度", "選課人數", "人數上限", "剩餘名額", "人數時間",
	"標籤", "備註", "課表", "志願", "衝堂", "收藏", "留言"}

// sheet writes courses as CSV for a spreadsheet, in Chinese like the page and with the user's own comments. Codes that
// are not in the catalog come last, with what is known about them.
func (c *Catalog) sheet(p *Plan, t *table, courses []*Course, unknown []string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("\ufeff") // or Excel does not take it for UTF-8
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	w.Write(sheetHead)
	waiting := t.summary().Backups
	place := func(code string) (kind, rank string) {
		i := slices.Index(p.Wishes, code)
		switch {
		case slices.ContainsFunc(waiting, func(x backup) bool { return x.Code == code }):
			kind = "備選"
		case i >= 0:
			kind = "志願"
		case slices.Contains(p.Required, code):
			kind = "必修課"
		case slices.Contains(p.Courses, code):
			kind = "已選"
		}
		if i >= 0 {
			rank = fmt.Sprint(i + 1)
		}
		return kind, rank
	}
	star := func(code string) string {
		if slices.Contains(t.personal.stars.Stars, code) {
			return "★"
		}
		return ""
	}
	for _, o := range courses {
		limit, left, tags := "不限", "", o.Tags
		if n := o.left(); n != nil {
			limit, left = number(*o.Cap), number(*n)
		}
		if o.Closed {
			tags = append([]string{"不開放自選"}, tags...)
		}
		clashes := []string{}
		for _, code := range t.clashes(o) {
			clashes = append(clashes, code+" "+c.find(code).Name)
		}
		kind, rank := place(o.Code)
		w.Write([]string{o.Code, cell(o.Name), cell(o.Teacher), cell(c.Depts[o.Code[:2]]), sayTimes(o.Slots), cell(strings.Join(o.Room, "、")),
			number(o.Credit), terms[o.Req], o.Dim, number(o.Enrolled), limit, left, shortTime(c.AsOf),
			cell(strings.Join(tags, "、")), cell(strings.Join(o.Note, "、")), kind, rank, cell(strings.Join(clashes, "、")), star(o.Code), cell(t.personal.comments.Comments[o.Code])})
	}
	for _, code := range unknown {
		row := make([]string, len(sheetHead))
		row[0], row[1], row[len(row)-2], row[len(row)-1] = code, "不在這份課程資料中", star(code), cell(t.personal.comments.Comments[code])
		row[slices.Index(sheetHead, "課表")], row[slices.Index(sheetHead, "志願")] = place(code)
		w.Write(row)
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

// cell makes text safe to open. A spreadsheet would run text that starts like a formula, and a terminal obeys control
// characters. A comment may have several lines.
func cell(s string) string {
	s = strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, s)
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}

// sayTimes writes periods as the page does: 週二 2–4、週四 2.
func sayTimes(slots []string) string {
	said := []string{}
	for _, r := range runs(slots) {
		s := "週" + string([]rune("一二三四五六日")[strings.Index(days, r[0][:1])]) + " " + r[0][1:]
		if r[0] != r[1] {
			s += "–" + r[1][1:]
		}
		said = append(said, s)
	}
	return strings.Join(said, "、")
}

func sendSheet(w http.ResponseWriter, name string, b []byte, err error) {
	if err != nil {
		refuse(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	send(w, http.StatusOK, "text/csv", b)
}

func (s *store) getPlanSheet(w http.ResponseWriter, _ *http.Request) {
	c, p, m, ok := s.lookup(w)
	if !ok {
		return
	}
	t := c.lay(p)
	t.personal = m
	v := planView{Plan: p}
	courses := slices.Clone(t.courses)
	slices.SortStableFunc(courses, func(a, b *Course) int { return v.place(a.Code) - v.place(b.Code) })
	b, err := c.sheet(p, t, courses, t.unknown)
	sendSheet(w, "plan-"+c.Semester+".csv", b, err)
}
