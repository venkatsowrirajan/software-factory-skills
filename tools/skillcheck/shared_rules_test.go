package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestSimplificationLensRunsSimplify keeps one set of simplify rules. The
// review-core lens runs simplify in its suggest-only mode and carries no
// checklist of its own, and the registry declares the call, so skillcheck
// wants simplify in every role that carries review-core.
func TestSimplificationLensRunsSimplify(t *testing.T) {
	const lens = "plugins/factory-reviewer/skills/review-core/references/simplification.md"
	body := readRepo(t, lens)
	if !strings.Contains(flat(body), "Invoke the `simplify` skill in suggest-only mode") {
		t.Errorf("%s does not invoke simplify in suggest-only mode", lens)
	}
	if regexp.MustCompile(`(?m)^\s*([-*+]|\d+[.)])\s`).MatchString(body) {
		t.Errorf("%s has a list; the simplify rules belong in simplify alone", lens)
	}
	const simplify = "plugins/factory-worker/skills/simplify/SKILL.md"
	mode := mdSection(t, simplify, readRepo(t, simplify), "## Suggest-only mode")
	for _, want := range []string{"change nothing", "Don't edit a file, commit"} {
		if !strings.Contains(mode, want) {
			t.Errorf("simplify's Suggest-only mode lacks %q", want)
		}
	}
	var reg registry
	if err := readJSON(filepath.Join(repoRoot(), "registry.json"), &reg); err != nil {
		t.Fatal(err)
	}
	for _, e := range reg.Skills {
		if e.Name == "review-core" && !slices.Contains(e.Calls, "simplify") {
			t.Error("registry: review-core does not call simplify")
		}
	}
}

// TestInvestigationsLoadSources wants the worker skills that gather evidence
// to read the shared where-to-look reference, and investigate's brief to
// name the worker skill and the sources' scope.
func TestInvestigationsLoadSources(t *testing.T) {
	for file, link := range map[string]string{
		"plugins/factory-worker/skills/gather-evidence/SKILL.md": "](references/sources.md)",
		"plugins/factory-worker/skills/diagnosing-bugs/SKILL.md": "](../gather-evidence/references/sources.md)",
	} {
		if !strings.Contains(readRepo(t, file), link) {
			t.Errorf("%s does not link %s", file, link)
		}
	}
	sources := readRepo(t, "plugins/factory-worker/skills/gather-evidence/references/sources.md")
	for _, h := range []string{"## Datadog", "## Kusto (KQL)", "## Grafana", "## Local logs", "## CI run logs", "## Code and git history"} {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(h) + `$`).MatchString(sources) {
			t.Errorf("sources.md has no %q section", h)
		}
	}
	const investigate = "plugins/factory-captain/skills/investigate/SKILL.md"
	brief := mdSection(t, investigate, readRepo(t, investigate), "## Write the brief")
	for _, want := range []string{"`gather-evidence` skill", "Name the sources that apply and the scope of each", "the user's notes"} {
		if !strings.Contains(brief, want) {
			t.Errorf("investigate's brief lacks %q", want)
		}
	}
}
