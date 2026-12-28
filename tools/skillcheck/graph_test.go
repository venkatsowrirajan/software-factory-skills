package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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
			`review: next[0]: on "approved" is not one of [approve ask_user changes done fail gap open split]`},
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
		{"limit without loop", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","limit":5}`),
			"review: next[1]: limit and on_limit need loop"},
		{"on_limit without loop", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","on_limit":"ask_user"}`),
			"review: next[1]: limit and on_limit need loop"},
		{"unknown on_limit", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","loop":true,"on_limit":"retry"}`),
			`review: next[1]: on_limit "retry" is not one of [ask_user]`},
		{"limit below one", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","loop":true,"limit":0}`),
			"review: next[1]: limit must be at least 1"},
		{"no graph block", withNext(`"graph":{"version":1,"limit":4,"on_limit":"ask_user"},`, ``),
			"registry.json: no graph; set \"graph\": {\"version\": 1, \"limit\": 4, \"on_limit\": \"ask_user\"}"},
		{"graph without a version", withNext(`"graph":{"version":1,`, `"graph":{`),
			"registry.json: graph: no version"},
		{"unknown graph version", withNext(`"graph":{"version":1,`, `"graph":{"version":2,`),
			"registry.json: graph: version 2 is not a known value"},
		{"graph limit below one", withNext(`"version":1,"limit":4,`, `"version":1,"limit":0,`),
			"registry.json: graph: limit must be at least 1"},
		{"graph with an unknown on_limit", withNext(`"limit":4,"on_limit":"ask_user"}`, `"limit":4,"on_limit":"retry"}`),
			`registry.json: graph: on_limit "retry" is not one of [ask_user]`},
		{"graph with an unknown field", withNext(`"graph":{"version":1,`, `"graph":{"version":1,"limits":3,`),
			`registry.json: graph: json: unknown field "limits"`},
		{"loop on a move to end", withNext(implementNext, `"next":[{"to":"review","default":true},{"to":"end","loop":true}]`),
			"implement: next[1]: loop is set, but implement -> end never repeats"},
		{"loop on a move that never repeats", withNext(`"next":[{"to":"implement","default":true},{"to":"end"}]`,
			`"next":[{"to":"implement","default":true,"loop":true},{"to":"end"}]`),
			"grill-me: next[0]: loop is set, but grill-me -> implement never repeats"},
		{"unknown when", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","when":"merged"}`),
			`review: next[1]: when "merged" is not one of [delivered undelivered]`},
		{"unknown guard", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","guard":"captain"}`),
			`review: next[1]: guard "captain" is not one of [user]`},
		{"guarded default", withNext(implementNext, `"next":[{"to":"review","default":true,"guard":"user"},{"to":"end"}]`),
			"implement: next[0]: a guarded move can't be the default"},
		{"two defaults for one when", withNext(`{"to":"implement","on":"changes"}`,
			`{"to":"implement","on":"changes","when":"delivered","default":true},{"to":"user","on":"changes","when":"delivered","default":true}`),
			"review: 2 defaults on changes when delivered, want one"},
		{"a default for every when and one for none", withNext(`{"to":"implement","on":"changes"}`,
			`{"to":"implement","on":"changes","when":"delivered","default":true},{"to":"user","on":"changes","default":true}`),
			"review: 2 defaults on changes when delivered, want one"},
		{"defaults that cover one when", withNext(`{"to":"implement","on":"changes"}`, `{"to":"implement","on":"changes","when":"delivered","default":true}`),
			"review: no default on changes when undelivered"},
		{"outcome missing from outcomes", withNext(`"outcomes":["approve","changes"]`, `"outcomes":["approve"]`),
			"review: outcomes [approve] don't match the outcomes of its next moves [approve changes]"},
		{"outcome with no move", withNext(`"outcomes":["approve","changes"]`, `"outcomes":["approve","changes","gap"]`),
			"review: outcomes [approve changes gap] don't match the outcomes of its next moves [approve changes]"},
		{"done left out of outcomes", withNext(`"to":"end"}],"outcomes":["done"]`, `"to":"end"}],"outcomes":[]`),
			"implement: outcomes [] don't match the outcomes of its next moves [done]"},
		{"no outcomes on a skill with next", withNext(`,"outcomes":["approve","changes"]`, ``),
			"review: outcomes [] don't match the outcomes of its next moves [approve changes]"},
		{"outcomes on a skill with no next", withNext(`"entry":{"on":["idea"]},"next":[{"to":"implement","default":true},{"to":"end"}],"outcomes":["done"]`,
			`"entry":{"on":["idea"]},"outcomes":["done"]`),
			"grill-me: outcomes [done] don't match the outcomes of its next moves []"},
		{"unknown outcome word", withNext(`"outcomes":["approve","changes"]`, `"outcomes":["approve","changes","approved"]`),
			`review: outcome "approved" is not one of [approve ask_user changes done fail gap open split]`},
		{"outcome listed twice", withNext(`"outcomes":["approve","changes"]`, `"outcomes":["approve","changes","changes"]`),
			"review: outcomes lists changes twice"},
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
		`grill-me: next[0]: on "approved" is not one of [approve ask_user changes done fail gap open split]`,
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

// Moves split by when, a guarded move, a move to user and a loop with its
// own limit pass, and so does a lens
// whose reference exists.
func TestGraphUserExitLimitAndLens(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `{"to":"implement","on":"changes"}`,
		`{"to":"implement","on":"changes","when":"undelivered","default":true,"loop":true,"limit":5,"on_limit":"ask_user"},`+
			`{"to":"implement","on":"changes","when":"delivered","default":true,"loop":true},{"to":"user","on":"changes","guard":"user"},{"to":"user","on":"ask_user"}`, 1)
	files["registry.json"] = strings.Replace(files["registry.json"], `"outcomes":["approve","changes"]`, `"outcomes":["approve","changes","ask_user"]`, 1)
	files["registry.json"] = strings.Replace(files["registry.json"], `"next":[{"to":"review","default":true},{"to":"end"}]`,
		`"next":[{"to":"review","default":true},{"to":"end"}],"lenses":[{"name":"tidy","ref":"references/tidy.md","when":"requested"}]`, 1)
	files["plugins/factory-worker/skills/implement/references/tidy.md"] = "Tidy.\n"
	files["plugins/factory-reviewer/skills/review/SKILL.md"] += "- ask_user: a question for the user.\n"
	if errs := Check(writeTree(t, files)); len(errs) != 0 {
		t.Fatalf("want no problems, got %v", errs)
	}
}

// An unknown when is reported once, not again as a missing default.
func TestGraphBadWhenReportedOnce(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `{"to":"implement","on":"changes"}`,
		`{"to":"implement","on":"changes","when":"merged","default":true}`, 1)
	var got []string
	for _, err := range Check(writeTree(t, files)) {
		got = append(got, err.Error())
	}
	want := `review: next[1]: when "merged" is not one of [delivered undelivered]`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want only %q", got, want)
	}
}

// TestRegistryDocListsLoopMoves wants docs/registry.md to list exactly the
// moves registry.json marks loop, so the doc's list of capped moves can't
// drift from the graph.
func TestRegistryDocListsLoopMoves(t *testing.T) {
	var reg registry
	if err := readJSON(filepath.Join(repoRoot(), "registry.json"), &reg); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, e := range reg.Skills {
		for _, raw := range e.Next {
			var m edge
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			if m.Loop {
				want = append(want, fmt.Sprintf("%s %s %s %s", e.Name, m.To, m.On, m.When))
			}
		}
	}
	doc, err := os.ReadFile(filepath.Join(repoRoot(), "docs", "registry.md"))
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile("(?m)^- `([^`]+)` to `([^`]+)` on `([^`]+)`(?: when `([^`]+)`)?")
	var got []string
	for _, m := range line.FindAllStringSubmatch(string(doc), -1) {
		got = append(got, strings.Join(m[1:], " "))
	}
	sort.Strings(want)
	sort.Strings(got)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("docs/registry.md lists loop moves\n%s\nregistry.json has\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
