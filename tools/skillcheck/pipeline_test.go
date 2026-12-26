package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestDevPipeline pins the dev chain (implement, then simplify, then
// validate, then complete) and the Success criteria heading that clarify,
// plan and validate share.
func TestDevPipeline(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "../..")
	read := func(name string) string {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(body)), " ")
	}

	implement := read("plugins/factory-worker/skills/implement/SKILL.md")
	if !strings.Contains(implement, "**implement → simplify → validate → `complete`**") {
		t.Error("implement does not state the order implement → simplify → validate → complete")
	}
	_, process, ok := strings.Cut(implement, "## Process")
	if !ok {
		t.Fatal("implement has no Process section")
	}
	process, _, _ = strings.Cut(process, "## Rulings, not stalls")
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

	for _, name := range []string{
		"plugins/factory-captain/skills/clarify/SKILL.md",
		"plugins/factory-captain/skills/plan/SKILL.md",
		"plugins/factory-worker/skills/validate/SKILL.md",
	} {
		if !strings.Contains(read(name), "## Success criteria") {
			t.Errorf("%s does not name the shared `## Success criteria` section", name)
		}
	}
}
