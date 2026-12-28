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
			`implement: next[0] goes to "reveiw", which is not a registered skill, "end" or "user"`},
		{"call to an unregistered skill", withNext(implementNext, implementNext+`,"calls":["simplify"]`),
			"implement: calls simplify, which is not in the registry"},
		{"call listed twice", withNext(implementNext, implementNext+`,"calls":["review","review"]`),
			"implement: calls review twice"},
		{"call to itself", withNext(implementNext, implementNext+`,"calls":["implement"]`),
			"implement: calls itself"},
		{"unknown outcome", withNext(reviewNext,
			`"next":[{"to":"end","on":"approved"},{"to":"implement","on":"changes"}]`),
			`review: next[0]: on "approved" is not one of [approve ask_user changes done fail split]`},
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
		}, "review: no path through next reaches end or user"},
		{"orphan skill", withNext(`"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"next":[{"to":"end"}]`),
			"grill-me: not in the skill graph; mark it entry or utility, or reach it from an entry through calls or next"},
		{"utility with moves", withNext(`"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"utility":true,"next":[{"to":"end"}]`),
			"grill-me: a utility can't set entry, calls, next or lenses"},
		{"move into a skill with no next", func(f map[string]string) {
			withNext(`"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}]`, `"entry":{"on":["idea"]}`)(f)
			withNext(implementNext, `"next":[{"to":"grill-me","default":true},{"to":"end"}]`)(f)
		}, "implement: next[0] goes to grill-me, which has no next of its own"},
		{"utility that is an entry", withNext(`"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"entry":{"on":["idea"]},"utility":true`),
			"grill-me: a utility can't set entry, calls, next or lenses"},
		{"utility with calls", withNext(`"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"utility":true,"calls":["implement"]`),
			"grill-me: a utility can't set entry, calls, next or lenses"},
		{"unknown skill field", withNext(implementNext, `"nxet":[]`),
			`registry.json: skills[0]: json: unknown field "nxet"`},
		{"entry with no trigger", withNext(`"entry":{"on":["idea"]}`, `"entry":{"on":[]}`),
			"grill-me: entry has no trigger in on"},
		{"unknown trigger", withNext(`"entry":{"on":["idea"]}`, `"entry":{"on":["ideas"]}`),
			`grill-me: entry trigger "ideas" is not one of`},
		{"trigger listed twice", withNext(`"entry":{"on":["idea"]}`, `"entry":{"on":["idea","idea"]}`),
			"grill-me: entry lists trigger idea twice"},
		{"trigger on two entries", withNext(`"entry":{"on":["idea"]}`, `"entry":{"on":["clear_change"]}`),
			"trigger clear_change starts both implement and grill-me"},
		{"entry as a bool", withNext(`"entry":{"on":["idea"]}`, `"entry":true`),
			"json: cannot unmarshal bool"},
		{"limit with no on_limit", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","limit":5}`),
			"review: next[1]: limit needs an on_limit"},
		{"on_limit with no limit", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","on_limit":"ask_user"}`),
			"review: next[1]: on_limit needs a limit"},
		{"unknown on_limit", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","limit":5,"on_limit":"retry"}`),
			`review: next[1]: on_limit "retry" is not one of [ask_user]`},
		{"limit below one", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","limit":0,"on_limit":"ask_user"}`),
			"review: next[1]: limit must be at least 1"},
		{"lens with an unknown when", withNext(implementNext, implementNext+`,"lenses":[{"name":"x","ref":"SKILL.md","when":"always"}]`),
			`implement: lens x: when "always" is not one of [requested]`},
		{"lens with a missing ref", withNext(implementNext, implementNext+`,"lenses":[{"name":"x","ref":"references/x.md","when":"requested"}]`),
			"implement: lens x: plugins/factory-worker/skills/implement/references/x.md does not exist"},
		{"lens ref outside the skill", withNext(implementNext, implementNext+`,"lenses":[{"name":"x","ref":"../review/SKILL.md","when":"requested"}]`),
			`implement: lens x: ref "../review/SKILL.md" must stay inside the skill dir`},
		{"lens listed twice", withNext(implementNext, implementNext+`,"lenses":[{"name":"x","ref":"SKILL.md","when":"requested"},{"name":"x","ref":"SKILL.md","when":"requested"}]`),
			"implement: lens x listed twice"},
		{"utility with lenses", withNext(`"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"utility":true,"lenses":[{"name":"x","ref":"SKILL.md","when":"requested"}]`),
			"grill-me: a utility can't set entry, calls, next or lenses"},
		{"prose skill that doesn't call the voice", withNext(reviewNext, reviewNext+`,"writes_prose":true`),
			"review: writes prose but calls doesn't list write-like-me"},
		{"loops with no round_limit", withNext(`"round_limit":{"rounds":4,"on_limit":"ask_user"},`, ``),
			"registry.json: no round_limit, but implement -> review repeats"},
		{"round_limit below one", withNext(`"round_limit":{"rounds":4,`, `"round_limit":{"rounds":0,`),
			"registry.json: round_limit: rounds must be at least 1"},
		{"round_limit with an unknown on_limit", withNext(`"on_limit":"ask_user"},"roles"`, `"on_limit":"retry"},"roles"`),
			`registry.json: round_limit: on_limit "retry" is not one of [ask_user]`},
		{"round_limit with an unknown field", withNext(`"round_limit":{"rounds":4,`, `"round_limit":{"round":4,`),
			`registry.json: round_limit: json: unknown field "round"`},
		{"limit on a move that never repeats", withNext(implementNext,
			`"next":[{"to":"review","default":true},{"to":"end","limit":2,"on_limit":"ask_user"}]`),
			"implement: next[1]: limit is set, but implement -> end never repeats"},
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
	files["registry.json"] = strings.Replace(goodRegistry, `"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}]`,
		`"entry":{"on":["idea"]},"next":[{"to":"end","on":"approved"}]`, 1)
	files["registry.json"] = strings.Replace(files["registry.json"], `"next":[{"to":"review","default":true},{"to":"end"}]`,
		`"next":[{"to":"review","default":true},{"to":"end"}],"calls":["simplify","simplify"]`, 1)
	var got []string
	for _, err := range Check(writeTree(t, files)) {
		got = append(got, err.Error())
	}
	want := []string{
		"implement: calls simplify, which is not in the registry",
		"implement: calls simplify twice",
		`grill-me: next[0]: on "approved" is not one of [approve ask_user changes done fail split]`,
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

// A move to user and a capped loop with an on_limit pass, and so does a lens
// whose reference exists.
func TestGraphUserExitLimitAndLens(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `{"to":"implement","on":"changes"}`,
		`{"to":"implement","on":"changes","limit":5,"on_limit":"ask_user"},{"to":"user","on":"ask_user"}`, 1)
	files["registry.json"] = strings.Replace(files["registry.json"], `"next":[{"to":"review","default":true},{"to":"end"}]`,
		`"next":[{"to":"review","default":true},{"to":"end"}],"lenses":[{"name":"tidy","ref":"references/tidy.md","when":"requested"}]`, 1)
	files["plugins/factory-worker/skills/implement/references/tidy.md"] = "Tidy.\n"
	if errs := Check(writeTree(t, files)); len(errs) != 0 {
		t.Fatalf("want no problems, got %v", errs)
	}
}
