package main

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The page reads the courses from a string inside a script, which the names and notes must not be able to end.
func TestScriptKeepsTheText(t *testing.T) {
	c := &Catalog{Semester: "1152", Depts: map[string]string{}, Courses: []*Course{{Code: "CS1001301", Name: `it's a \ and "</script>`, Note: []string{"a\nb\u2028c", `\'`}}}}
	for _, live := range []bool{false, true} {
		b, err := c.script(live)
		if err != nil {
			t.Fatal(err)
		}
		// All that a string in single quotes can have in it, up to the quote that ends it.
		m := regexp.MustCompile(`(?m)^window\.CATALOG\.courses=JSON\.parse\('((?:[^'\\]|\\['\\])*)'\);$`).FindSubmatch(b)
		if m == nil {
			t.Fatalf("no whole string in %s", b)
		}
		var got []*Course
		if err := json.Unmarshal([]byte(strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(string(m[1]))), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.Courses) {
			t.Errorf("got %+v", got[0])
		}
	}
}

// The script is made once for each catalog, however many pages open.
func TestScriptIsKept(t *testing.T) {
	var s script
	one, two := &Catalog{Semester: "1151"}, &Catalog{Semester: "1152"}
	a, _ := s.of(one)
	b, _ := s.of(one)
	if &a[0] != &b[0] {
		t.Error("made again for the same catalog")
	}
	if c, _ := s.of(two); !strings.Contains(string(c), `"1152"`) {
		t.Errorf("new courses are not in %s", c)
	}
}
