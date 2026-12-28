package main

import (
	"strings"
	"testing"
)

const (
	grillMe   = "plugins/factory-captain/skills/grill-me/SKILL.md"
	reviewMD  = "plugins/factory-reviewer/skills/review/SKILL.md"
	grillHead = "---\nname: grill-me\ndescription: d\ndisable-model-invocation: true\n---\n\n"
)

// checkTree runs Check on the good tree after edit and returns its problems.
func checkTree(t *testing.T, edit func(map[string]string)) []string {
	t.Helper()
	files := goodTree()
	edit(files)
	var got []string
	for _, err := range Check(writeTree(t, files)) {
		got = append(got, err.Error())
	}
	return got
}

func TestOutcomesSection(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"dropped line", "## Outcomes\n\n- approve: no finding.\n",
			"review: ## Outcomes lacks changes, one of its registry outcomes"},
		{"unknown word", reviewOutcomes + "- split: too big.\n",
			"review: ## Outcomes names split, which is not in its registry outcomes [approve changes]"},
		{"word listed twice", reviewOutcomes + "- approve: again.\n",
			"review: ## Outcomes lists approve twice"},
		{"item without a word", reviewOutcomes + "- Approve when clean.\n",
			`review: ## Outcomes item "Approve when clean." must be an outcome word, a colon and its condition`},
		{"section under another heading", strings.Replace(reviewOutcomes, "## Outcomes", "## Results", 1),
			`review: SKILL.md has no ## Outcomes section; list approve, changes there, one "word: condition" item each`},
		{"section one level down", strings.Replace(reviewOutcomes, "## Outcomes", "### Outcomes", 1),
			`review: SKILL.md has no ## Outcomes section`},
		{"section in a code block", "```\n" + reviewOutcomes + "```\n",
			`review: SKILL.md has no ## Outcomes section`},
		{"section with no list", "## Outcomes\n\nApprove or ask for changes.\n",
			"review: SKILL.md's ## Outcomes section has no list"},
		{"list under the next heading", "## Outcomes\n\nSee below.\n\n## Words\n\n- approve: a.\n- changes: b.\n",
			"review: SKILL.md's ## Outcomes section has no list"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkTree(t, func(f map[string]string) {
				f[reviewMD] = "---\nname: review\ndescription: d\n---\nReview locally.\n\n" + c.body
			})
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Fatalf("want only a problem containing %q, got %q", c.want, got)
			}
		})
	}
}

// A paragraph may open the section before its list, and a skill with no
// outcomes may not have the section.
func TestOutcomesSectionShape(t *testing.T) {
	got := checkTree(t, func(f map[string]string) {
		f[reviewMD] = "---\nname: review\ndescription: d\n---\n## Outcomes\n\nHow it ends:\n\n- approve: a.\n- changes: b.\n\n## Next\n\nText.\n"
	})
	if len(got) != 0 {
		t.Fatalf("want no problems, got %q", got)
	}
	got = checkTree(t, func(f map[string]string) {
		f["registry.json"] = withVoice(f["registry.json"])
		f["registry.json"] = strings.Replace(f["registry.json"], `"skills":["review"]`, `"skills":["review","write-like-me"]`, 1)
		f[voiceSkill] = voiceSkillMD + "\n" + doneOutcomes
	})
	want := "write-like-me: SKILL.md has an ## Outcomes section but registry.json lists no outcomes"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("want only %q, got %q", want, got)
	}
}

func TestHandoffsAndRoundCounts(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"handoff to a skill outside calls", "Write the notes, then hand it to `implement`.\n",
			`grill-me: SKILL.md:7: "Write the notes, then hand it to ` + "`implement`" + `." hands off to implement, which is not in its calls`},
		{"feeds in a list item", "- Its output feeds `review`.\n",
			"grill-me: SKILL.md:7: \"Its output feeds `review`.\" hands off to review"},
		{"route across lines", "Route the\nfindings to `review`.\n", "hands off to review"},
		{"route to", "Route to `review` when done.\n", "hands off to review"},
		{"invoke", "Invoke the `implement` skill.\n", "hands off to implement"},
		{"start", "A fix starts at `implement`.\n", "hands off to implement"},
		{"runs", "This skill runs after `review`.\n", "hands off to review"},
		{"in a link", "Then read [the `review` skill](https://example.com).\n", "hands off to review"},
		{"named without a handoff verb", "Read `implement`'s plan and copy `review`'s findings.\n", ""},
		{"verb in another sentence", "Run the tests. Read `implement`'s plan.\n", ""},
		{"verb only in code", "Read `git run` and `implement`.\n", ""},
		{"itself", "Then run `grill-me` again.\n", ""},
		{"unregistered name", "Then hand it to `deploy`.\n", ""},
		{"fenced code", "```\nthen hand it to `implement`\n```\n", ""},
		{"word count", "Stop after five rounds.\n", `grill-me: SKILL.md:7: "five rounds" counts rounds`},
		{"digit count", "Stop after 5 rounds.\n", `"5 rounds" counts rounds`},
		{"cycles", "An open question after three cycles.\n", `"three cycles" counts rounds`},
		{"passes", "Make two passes.\n", `"two passes" counts rounds`},
		{"review rounds", "After 4 review rounds, ask.\n", `"4 review rounds" counts rounds`},
		{"any word between", "At most three disagreement cycles.\n", `"three disagreement cycles" counts rounds`},
		{"hyphen join", "A 3-round cap.\n", `"3-round" counts rounds`},
		{"hyphenated count word", "A three-cycle limit.\n", `"three-cycle" counts rounds`},
		{"slash in the word between", "Two review/fix passes.\n", `"Two review/fix passes" counts rounds`},
		{"slash join", "Up to 4/rounds.\n", `"4/rounds" counts rounds`},
		{"two words between", "Three long disagreement cycles.\n", ""},
		{"one word between one", "In one review round.\n", ""},
		{"one round", "Ask the whole frontier in one round, in one pass.\n", ""},
		{"rounds without a count", "Work in rounds.\n", ""},
		{"count in code", "Run `pass 2 rounds`.\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkTree(t, func(f map[string]string) {
				f[grillMe] = grillHead + c.body + "\n" + doneOutcomes
			})
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problems, got %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Fatalf("want only a problem containing %q, got %q", c.want, got)
			}
		})
	}
}

// A handoff in the description is caught, and a handoff to a skill in calls
// passes. A sentence naming one skill twice is reported once.
func TestHandoffInDescriptionAndCalls(t *testing.T) {
	got := checkTree(t, func(f map[string]string) {
		f[grillMe] = strings.Replace(f[grillMe], "description: d", "description: Grill. Its output feeds `implement`.", 1)
	})
	want := "grill-me: description: \"Its output feeds `implement`.\" hands off to implement"
	if len(got) != 1 || !strings.HasPrefix(got[0], want) {
		t.Fatalf("want only %q, got %q", want, got)
	}
	got = checkTree(t, func(f map[string]string) {
		f[grillMe] = grillHead + "Run `implement`, then hand its diff to `implement`.\n\n" + doneOutcomes
	})
	if len(got) != 1 {
		t.Fatalf("want one problem, got %q", got)
	}
	got = checkTree(t, func(f map[string]string) {
		f["registry.json"] = strings.Replace(f["registry.json"],
			`"entry":{"on":["idea"]}`, `"entry":{"on":["idea"]},"calls":["implement"]`, 1)
		f["registry.json"] = strings.Replace(f["registry.json"],
			`"captain":{"skills":["grill-me"]}`, `"captain":{"skills":["grill-me","implement"]}`, 1)
		f[grillMe] = grillHead + "Then invoke `implement`.\n\n" + doneOutcomes
	})
	if len(got) != 0 {
		t.Fatalf("want no problems, got %q", got)
	}
}

func TestProseSentences(t *testing.T) {
	got := proseSentences("One. Two (`a.b`) three?  Four!\nFive")
	want := []string{"One.", "Two (`a.b`) three?", "Four!", "Five"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}
