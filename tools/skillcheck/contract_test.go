package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestContractSource(t *testing.T) {
	readme, err := os.ReadFile("contract/README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^Source: agent-kernel commit [0-9a-f]{40} `).Match(readme) {
		t.Error("contract/README.md doesn't name the agent-kernel commit contract.json came from")
	}
}

func TestContractToolNames(t *testing.T) {
	const implement = "skills/implement/SKILL.md"
	const grill = "skills/grill-me/SKILL.md"
	const review = "skills/review/SKILL.md"
	cases := []struct {
		name, file, text, want string
	}{
		{"dev tools in a dev skill", implement, "Call the `ruling` tool, then `complete`.", ""},
		{"captain tool in a captain skill", grill, "File it with `submit_task`.", ""},
		{"review tools in a review skill", review, "End with the `approve` or `request_changes` tool.", ""},
		{"backticked word that is no tool", implement, "The verdict is `pass` or `done`.", ""},
		{"captain tool in a dev skill", implement, "Then call `submit_task`.",
			"implement: " + implement + ":13 names tool submit_task, which the kernel contract doesn't list for role dev"},
		{"verdict word in a dev skill", implement, "The verdict is `approve` or `request_changes`.", ""},
		{"verdict word on a line that says call", implement, "Call it done when the verdict is `approve`.", ""},
		{"misspelt tool", implement, "Report it with the `aprove` tool.",
			"names tool aprove, which the kernel contract doesn't list for role dev"},
		{"other tool in a dev skill", implement, "Use the `gh` tool or the `go_vet` command.", ""},
		{"review tool in a dev skill", implement, "Report it with the `approve` tool.",
			"names tool approve, which the kernel contract doesn't list for role dev"},
		{"worker tool in a captain skill", grill, "Then call `ruling`.",
			"grill-me: " + grill + ":13 names tool ruling, which the kernel contract doesn't list for role captain"},
		{"unknown tool", implement, "Use the `request_review` tool.",
			"names tool request_review, which the kernel contract doesn't list for role dev"},
		{"unknown tool in a list", review, "Use the `approve`, `request_veto` and `request_changes` tools.",
			"names tool request_veto, which the kernel contract doesn't list for role review"},
		{"tool phrase wrapped", implement, "Report it with the `approve`\ntool.",
			"implement: " + implement + ":13 names tool approve, which the kernel contract doesn't list for role dev"},
		{"call phrase wrapped", implement, "When it is ready, call\n`submit_task` on it.",
			"implement: " + implement + ":14 names tool submit_task, which the kernel contract doesn't list for role dev"},
		{"in a reference", implement + "/../references/x.md", "Call `add_todo`.",
			"skills/implement/references/x.md:1 names tool add_todo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := goodTree()
			path := filepath.ToSlash(filepath.Clean(tc.file))
			if _, ok := files[path]; ok {
				// Line 13 is the first line after the fixture's Outcomes section.
				files[path] += "\n" + tc.text + "\n"
			} else {
				files[path] = tc.text + "\n"
			}
			errs := Check(writeTree(t, files))
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("want no problems, got %v", errs)
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.want) {
				t.Fatalf("want only %q, got %v", tc.want, errs)
			}
		})
	}
}

func TestContractStarts(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]string)
		want []string
	}{
		{"trigger on no skill", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"pr_ci_failure","pr_conflict"`, `"pr_ci_failure"`, 1)
		}, []string{"kernel start dev.follow: trigger pr_conflict starts no skill, but the kernel starts pr-fix"}},
		{"trigger on the wrong skill", func(f map[string]string) {
			reg := strings.Replace(goodRegistry, `"pr_ci_failure","pr_conflict"`, `"pr_conflict"`, 1)
			f["registry.json"] = strings.Replace(reg, `"on":["clear_change"]`, `"on":["clear_change","pr_ci_failure"]`, 1)
		}, []string{"kernel start dev.follow: trigger pr_ci_failure starts implement, but the kernel starts pr-fix"}},
		{"start skill missing", func(f map[string]string) {
			reg := strings.Replace(goodRegistry, `"name":"review-pr"`, `"name":"pr-review"`, 1)
			f["registry.json"] = strings.Replace(reg, `"review","review-pr"`, `"review","pr-review"`, 1)
			f["skills/pr-review/SKILL.md"] = strings.Replace(f["skills/review-pr/SKILL.md"], "review-pr", "pr-review", 1)
			delete(f, "skills/review-pr/SKILL.md")
		}, []string{"kernel start report.pr: the kernel starts review-pr, which is not registered"}},
		{"start skill in the wrong role", func(f map[string]string) {
			reg := strings.Replace(goodRegistry, `"review","review-pr"`, `"review"`, 1)
			f["registry.json"] = strings.Replace(reg, `"skills":["grill-me"]`, `"skills":["grill-me","review-pr"]`, 1)
		}, []string{"kernel start report.pr: review-pr is in no role a report lane loads (review)"}},
		{"review skill in the wrong role", func(f map[string]string) {
			reg := strings.Replace(goodRegistry, `"review","review-pr"`, `"review-pr"`, 1)
			f["registry.json"] = strings.Replace(reg, `"implement","pr-fix"`, `"implement","pr-fix","review"`, 1)
		}, []string{"kernel start review: review is in no role a review lane loads (review)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := goodTree()
			tc.edit(files)
			var got []string
			for _, err := range Check(writeTree(t, files)) {
				got = append(got, err.Error())
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestContractGraphSchema(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	reg, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateJSON(kernel.Graph.Schema, reg); err != nil {
		t.Fatalf("registry.json fails the graph schema: %v", err)
	}
	for name, mutant := range map[string][2]string{
		"pack-chosen on_limit": {`"on_limit": "ask_user"`, `"on_limit": "ship"`},
		"negative limit":       {`"limit": 4`, `"limit": -1`},
		"fraction":             {`"limit": 4`, `"limit": 4.0`},
		"duplicate key":        {`"limit": 4`, `"limit": 4, "limit": 4`},
		"unknown lane state":   {`"to": "review"`, `"to": "review", "when": "merged"`},
		"guarded default":      {`"to": "review"`, `"to": "review", "guard": "user"`},
	} {
		bad := strings.Replace(string(reg), mutant[0], mutant[1], 1)
		if bad == string(reg) {
			t.Errorf("%s: mutation didn't apply", name)
		} else if validateJSON(kernel.Graph.Schema, []byte(bad)) == nil {
			t.Errorf("%s: the graph schema accepts it", name)
		}
	}
}
