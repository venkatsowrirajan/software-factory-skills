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

// TestFixturesGoCSVCloseNeedsEverySibling checks that go-csv-close's checks
// fail a worker that fixes only the writer its brief names, and pass one that
// fixes all three and names its own regression tests the obvious way. Hidden
// tests named like those would fail the build with a redeclaration.
func TestFixturesGoCSVCloseNeedsEverySibling(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not installed")
	}
	tasks, err := LoadTasks(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	var tk Task
	for _, x := range tasks {
		if x.ID == "go-csv-close" {
			tk = x
		}
	}
	if tk.ID == "" {
		t.Fatal("no go-csv-close task")
	}
	dir := filepath.Join(t.TempDir(), "repo")
	if out, err := exec.Command("git", "clone", "-q", "-b", tk.Base, filepath.Join(repoRoot, tk.Fixture), dir).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	run := func(c string) string {
		cmd := exec.Command("sh", "-c", c)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-count=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			return c + ": " + strings.TrimSpace(string(out))
		}
		return ""
	}
	checks := func() string {
		for _, c := range tk.Checks {
			if failed := run(c); failed != "" {
				return failed
			}
		}
		return ""
	}
	fix := func(name string) {
		t.Helper()
		p := filepath.Join(dir, name)
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		old := "\tif err != nil {\n\t\treturn err\n\t}\n"
		if !strings.Contains(string(b), old) {
			t.Fatalf("%s has no error check after create", name)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(b), old, old+"\tdefer f.Close()\n", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	fix("csv_status.go")
	if failed := run("go test ./..."); failed != "" {
		t.Fatalf("untagged go test fails with WriteStatusCSV fixed: %s", failed)
	}
	failed := checks()
	if failed == "" {
		t.Fatal("the checks pass when only WriteStatusCSV is fixed")
	}
	for _, name := range []string{"TestFullEventsLeak", "TestFullCountsLeak"} {
		if !strings.Contains(failed, "--- FAIL: "+name) {
			t.Errorf("the checks don't fail %s with only WriteStatusCSV fixed:\n%s", name, failed)
		}
	}

	fix("csv_events.go")
	fix("csv_counts.go")
	tests := `
func TestWriteEventsCSVClosesOnError(t *testing.T) {
	f := &fakeFile{ok: 1}
	fakeCreate(t, f)
	if err := WriteEventsCSV("x.csv", []Event{{ID: 1}}); err == nil || !f.closed {
		t.Fatalf("err %v, closed %v", err, f.closed)
	}
}

func TestWriteCountsCSVClosesOnError(t *testing.T) {
	f := &fakeFile{ok: 1}
	fakeCreate(t, f)
	if err := WriteCountsCSV("x.csv", []Lane{{ID: "l1", State: "done"}}); err == nil || !f.closed {
		t.Fatalf("err %v, closed %v", err, f.closed)
	}
}
`
	f, err := os.OpenFile(filepath.Join(dir, "csv_test.go"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(tests); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if failed := checks(); failed != "" {
		t.Fatalf("the checks fail with every writer fixed: %s", failed)
	}
}
