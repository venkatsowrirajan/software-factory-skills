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
		{"review tool in a dev skill", implement, "Report it with `approve`.",
			"names tool approve, which the kernel contract doesn't list for role dev"},
		{"worker tool in a captain skill", grill, "Then call `ruling`.",
			"grill-me: " + grill + ":13 names tool ruling, which the kernel contract doesn't list for role captain"},
		{"unknown tool", implement, "Use the `request_review` tool.",
			"names tool request_review, which the kernel contract doesn't list for role dev"},
		{"unknown tool in a list", review, "Use the `approve`, `veto` and `request_changes` tools.",
			"names tool veto, which the kernel contract doesn't list for role review"},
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

func TestContractStartTriggers(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `"pr_conflict",`, ``, 1)
	errs := Check(writeTree(t, files))
	want := "kernel start dev.follow: no entry skill starts on trigger pr_conflict"
	if len(errs) != 1 || errs[0].Error() != want {
		t.Fatalf("want only %q, got %v", want, errs)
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
