package main

import (
	"strings"
	"testing"
)

func TestGraphProblems(t *testing.T) {
	implementNext := `"next":[{"to":"review","default":true},{"to":"end"}]`
	reviewNext := `"next":[{"to":"end","on":"approve"},{"to":"implement","on":"changes"}]`
	withNext := func(old, repl string) func(map[string]string) {
		return func(f map[string]string) {
			if !strings.Contains(f["registry.json"], old) {
				t.Fatalf("fixture lacks %s", old)
			}
			f["registry.json"] = strings.Replace(f["registry.json"], old, repl, 1)
		}
	}
	cases := []struct {
		name string
		edit func(map[string]string)
		want string
	}{
		{"next to an unregistered skill", withNext(implementNext,
			`"next":[{"to":"reveiw","default":true},{"to":"end"}]`),
			`implement: next[0] goes to "reveiw", which is not in the registry or "end"`},
		{"call to an unregistered skill", withNext(implementNext, implementNext+`,"calls":["simplify"]`),
			"implement: calls simplify, which is not in the registry"},
		{"call listed twice", withNext(implementNext, implementNext+`,"calls":["review","review"]`),
			"implement: calls review twice"},
		{"call to itself", withNext(implementNext, implementNext+`,"calls":["implement"]`),
			"implement: calls itself"},
		{"unknown outcome", withNext(reviewNext,
			`"next":[{"to":"end","on":"approved"},{"to":"implement","on":"changes"}]`),
			`review: next[0]: on "approved" is not one of [approve changes done fail split]`},
		{"unknown artifact", withNext(implementNext,
			`"next":[{"to":"review","default":true,"carries":"code"},{"to":"end"}]`),
			`implement: next[0]: carries "code" is not one of`},
		{"unknown move field", withNext(implementNext,
			`"next":[{"to":"review","defualt":true},{"to":"end"}]`),
			`implement: next[0]: json: unknown field "defualt"`},
		{"move listed twice", withNext(implementNext,
			`"next":[{"to":"review","default":true},{"to":"review","on":"done"},{"to":"end"}]`),
			"implement: next lists review on done twice"},
		{"two defaults", withNext(implementNext,
			`"next":[{"to":"review","default":true},{"to":"end","default":true}]`),
			"implement: 2 defaults on done, want one"},
		{"no default among several moves", withNext(implementNext,
			`"next":[{"to":"review"},{"to":"end"}]`),
			"implement: 2 moves on done and none is the default"},
		{"no path to end", func(f map[string]string) {
			withNext(implementNext, `"next":[{"to":"review"}]`)(f)
			withNext(reviewNext, `"next":[{"to":"implement","on":"changes"}]`)(f)
		}, "review: no path through next reaches end"},
		{"orphan skill", withNext(`"entry":true,"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"next":[{"to":"end"}]`),
			"grill-me: not in the skill graph; mark it entry or utility, or reach it from an entry through calls or next"},
		{"utility with moves", withNext(`"entry":true,"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"utility":true,"next":[{"to":"end"}]`),
			"grill-me: a utility can't set entry, calls or next"},
		{"move into a skill with no next", func(f map[string]string) {
			withNext(`"entry":true,"next":[{"to":"implement","default":true},{"to":"end"}]`, `"entry":true`)(f)
			withNext(implementNext, `"next":[{"to":"grill-me","default":true},{"to":"end"}]`)(f)
		}, "implement: next[0] goes to grill-me, which has no next of its own"},
		{"utility that is an entry", withNext(`"entry":true,"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"entry":true,"utility":true`),
			"grill-me: a utility can't set entry, calls or next"},
		{"utility with calls", withNext(`"entry":true,"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"utility":true,"calls":["implement"]`),
			"grill-me: a utility can't set entry, calls or next"},
		{"unknown skill field", withNext(implementNext, `"nxet":[]`),
			`registry.json: skills[0]: json: unknown field "nxet"`},
		{"called skill outside the caller's role", withNext(implementNext, implementNext+`,"calls":["review"]`),
			"role dev: implement calls review, which is not in the role"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := goodTree()
			c.edit(files)
			errs := Check(writeTree(t, files))
			for _, e := range errs {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("want a problem containing %q, got %v", c.want, errs)
		})
	}
}

func TestGraphCallInRole(t *testing.T) {
	files := goodTree()
	// implement calls review, and every role that carries implement carries review.
	files["registry.json"] = strings.Replace(goodRegistry, `"next":[{"to":"review","default":true},{"to":"end"}]`,
		`"calls":["review"],"next":[{"to":"end"}]`, 1)
	files["registry.json"] = strings.Replace(files["registry.json"], `"skills":["implement"]`, `"skills":["implement","review"]`, 1)
	if errs := Check(writeTree(t, files)); len(errs) != 0 {
		t.Fatalf("want no problems, got %v", errs)
	}
}

// A bad move or call is reported once, not again by the checks that use it.
func TestGraphBadEdgeReportedOnce(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `"entry":true,"next":[{"to":"implement","default":true},{"to":"end"}]`,
		`"entry":true,"next":[{"to":"end","on":"approved"}]`, 1)
	files["registry.json"] = strings.Replace(files["registry.json"], `"next":[{"to":"review","default":true},{"to":"end"}]`,
		`"next":[{"to":"review","default":true},{"to":"end"}],"calls":["simplify","simplify"]`, 1)
	var got []string
	for _, err := range Check(writeTree(t, files)) {
		got = append(got, err.Error())
	}
	want := []string{
		"implement: calls simplify, which is not in the registry",
		"implement: calls simplify twice",
		`grill-me: next[0]: on "approved" is not one of [approve changes done fail split]`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestGraphRepeatedCallReportedOnce(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `"next":[{"to":"review","default":true},{"to":"end"}]`,
		`"next":[{"to":"review","default":true},{"to":"end"}],"calls":["review","review"]`, 1)
	var got []string
	for _, err := range Check(writeTree(t, files)) {
		got = append(got, err.Error())
	}
	want := []string{
		"implement: calls review twice",
		"role dev: implement calls review, which is not in the role",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
