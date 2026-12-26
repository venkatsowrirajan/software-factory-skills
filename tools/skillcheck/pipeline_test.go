package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// TestDevPipeline pins the dev chain in implement's Process (simplify, then
// validate, then complete), a real `## Success criteria` heading line in
// clarify and validate, a mention of that heading in plan, and validate's
// `## Validation` block.
func TestDevPipeline(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "../..")
	read := func(name string) string {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	collapse := func(s string) string { return strings.Join(strings.Fields(s), " ") }

	implement := collapse(read("plugins/factory-worker/skills/implement/SKILL.md"))
	if !strings.Contains(implement, "**implement → simplify → validate → `complete`**") {
		t.Error("implement does not state the order implement → simplify → validate → complete")
	}
	_, process, ok := strings.Cut(implement, "## Process")
	if !ok {
		t.Fatal("implement has no Process section")
	}
	process, _, ok = strings.Cut(process, "## Rulings, not stalls")
	if !ok {
		t.Fatal("implement has no Rulings, not stalls section after Process")
	}
	steps := []string{"Invoke the `simplify` skill", "Invoke the `validate` skill", "**Complete.** Report `complete`"}
	last := -1
	for _, step := range steps {
		i := strings.Index(process, step)
		if i < 0 {
			t.Errorf("implement's Process has no step %q", step)
			continue
		}
		if i < last {
			t.Errorf("implement's Process has %q out of order", step)
		}
		last = i
	}

	heading := regexp.MustCompile(`(?m)^## Success criteria`)
	for _, name := range []string{
		"plugins/factory-captain/skills/clarify/SKILL.md",
		"plugins/factory-worker/skills/validate/SKILL.md",
	} {
		if !heading.MatchString(read(name)) {
			t.Errorf("%s has no `## Success criteria` heading line", name)
		}
	}
	if !strings.Contains(read("plugins/factory-captain/skills/plan/SKILL.md"), "`## Success criteria`") {
		t.Error("plan does not name the shared `## Success criteria` heading")
	}
	if !regexp.MustCompile(`(?m)^## Validation$`).MatchString(read("plugins/factory-worker/skills/validate/SKILL.md")) {
		t.Error("validate has no `## Validation` block")
	}
}
