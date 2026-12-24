package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const repoRoot = "../.."

func TestFixturesTasksValidate(t *testing.T) {
	tasks, err := LoadTasks(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	mix := map[string]int{}
	for _, tk := range tasks {
		key := tk.Kind
		if key == "feature" {
			key += "/" + tk.Lang
		}
		mix[key]++
	}
	// `ak mine` lanes add tasks, so this holds the floor the set was built with,
	// not its exact size.
	min := map[string]int{"feature/go": 4, "feature/python": 2, "bug": 2, "refactor": 1, "ambiguous": 1}
	if len(tasks) < 10 {
		t.Errorf("%d tasks, want at least 10", len(tasks))
	}
	for k, n := range min {
		if mix[k] < n {
			t.Errorf("%s: %d tasks, want at least %d", k, mix[k], n)
		}
	}
}

// TestFixturesClone clones each task's fixture at its base and runs its
// checks: a bug task's checks fail before the change and every other task's
// pass, so a failed first check is the worker's doing.
func TestFixturesClone(t *testing.T) {
	tasks, err := LoadTasks(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, tk := range tasks {
		t.Run(tk.ID, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "repo")
			if out, err := exec.Command("git", "clone", "-q", "-b", tk.Base, filepath.Join(repoRoot, tk.Fixture), dir).CombinedOutput(); err != nil {
				t.Fatalf("clone: %v\n%s", err, out)
			}
			tool := map[string]string{"go": "go", "python": "python3"}[tk.Lang]
			if _, err := exec.LookPath(tool); err != nil {
				t.Skipf("%s not installed", tool)
			}
			failed := ""
			for _, c := range tk.Checks {
				cmd := exec.Command("sh", "-c", c)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-count=1", "PYTHONDONTWRITEBYTECODE=1")
				if out, err := cmd.CombinedOutput(); err != nil {
					failed = c + ": " + strings.TrimSpace(string(out))
					break
				}
			}
			switch {
			case tk.Kind == "bug" && failed == "":
				t.Fatal("a bug task's checks must fail before the change, and they pass")
			case tk.Kind != "bug" && failed != "":
				t.Fatalf("checks fail before the change: %s", failed)
			}
		})
	}
}

func TestFixturesRefuseBadTask(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "evals", "fixtures"), 0o755)
	os.WriteFile(filepath.Join(root, "evals", "fixtures", "f.bundle"), nil, 0o644)
	for name, body := range map[string]string{
		"unknown field": `{"id":"x","lang":"go","kind":"feature","fixture":"evals/fixtures/f.bundle","base":"main","task":"t","checks":["c"],"timeout_min":5,"extra":1}`,
		"id mismatch":   `{"id":"y","lang":"go","kind":"feature","fixture":"evals/fixtures/f.bundle","base":"main","task":"t","checks":["c"],"timeout_min":5}`,
		"no fixture":    `{"id":"x","lang":"go","kind":"feature","fixture":"evals/fixtures/none.bundle","base":"main","task":"t","checks":["c"],"timeout_min":5}`,
		"bad kind":      `{"id":"x","lang":"go","kind":"chore","fixture":"evals/fixtures/f.bundle","base":"main","task":"t","checks":["c"],"timeout_min":5}`,
		"no checks":     `{"id":"x","lang":"go","kind":"feature","fixture":"evals/fixtures/f.bundle","base":"main","task":"t","checks":[],"timeout_min":5}`,
		"no timeout":    `{"id":"x","lang":"go","kind":"feature","fixture":"evals/fixtures/f.bundle","base":"main","task":"t","checks":["c"]}`,
	} {
		dir := filepath.Join(root, "evals", "tasks", "x")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "task.json"), []byte(body), 0o644)
		if _, err := LoadTasks(root); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
