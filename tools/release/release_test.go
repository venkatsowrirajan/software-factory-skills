package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/result"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// repo is a skills repo with one commit of the pack.
func repo(t *testing.T) string {
	t.Helper()
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "registry.json", `{"schema": 1, "skills": [{"name": "a", "plugin": "factory-worker"}], "roles": {"dev": {"skills": ["a"]}}}`+"\n")
	write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "one\n")
	write(t, dir, "evals/fixtures/f.bundle", "one\n")
	write(t, dir, "evals/tasks/t1/task.json", `{"id":"t1","fixture":"evals/fixtures/f.bundle","task":"do t1"}`+"\n")
	write(t, dir, "evals/tasks/t2/task.json", `{"id":"t2","fixture":"evals/fixtures/f.bundle","task":"do t2"}`+"\n")
	commit(t, dir, "pack")
	remote := filepath.Join(t.TempDir(), "origin.git")
	run(t, dir, "init", "-q", "--bare", remote)
	run(t, dir, "remote", "add", "origin", remote)
	return dir
}

// tag tags HEAD and pushes the tag to origin, as a release would.
func tag(t *testing.T, dir, name string) {
	t.Helper()
	run(t, dir, "tag", name)
	run(t, dir, "push", "-q", "origin", "refs/tags/"+name)
}

func origin(t *testing.T, dir string) string { return run(t, dir, "remote", "get-url", "origin") }

func write(t *testing.T, dir, path, body string) {
	t.Helper()
	p := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, dir, msg string) {
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", msg)
}

// addResult commits a complete result for the pack and tasks at HEAD.
func addResult(t *testing.T, dir, label string, s *result.Score) {
	t.Helper()
	addRun(t, dir, label, s, false, strings.Fields(run(t, dir, "ls-tree", "--name-only", "HEAD", "evals/tasks/"))...)
}

func addRun(t *testing.T, dir, label string, s *result.Score, partial bool, tasks ...string) {
	t.Helper()
	s.Fill()
	for i := range tasks {
		tasks[i] = filepath.Base(tasks[i])
	}
	all, err := result.DefsAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	defs := map[string]result.Def{}
	for _, id := range tasks {
		defs[id] = all[id]
	}
	r := &result.Result{Version: label, Pack: packAt(t, dir, "HEAD").String(),
		Date: "2026-01-01T00:00:00Z", Tasks: tasks, Defs: defs, Partial: partial, Harness: map[string]*result.Score{"copilot": s}}
	if err := result.Write(filepath.Join(dir, "evals/results", label+".json"), r); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "result "+label)
}

func packAt(t *testing.T, dir, ref string) result.Pack {
	t.Helper()
	p, err := result.PackAt(dir, ref)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func cfg(dir, tag string) config {
	return config{Dir: dir, Tag: tag, Results: "evals/results", Remote: "origin", Out: &bytes.Buffer{}}
}

func tags(t *testing.T, dir string) string { return run(t, dir, "tag", "-l") }

func TestReleaseRefusesWithoutAResultForHEAD(t *testing.T) {
	dir := repo(t)
	err := release(cfg(dir, "v0.1.0"))
	if err == nil || !strings.Contains(err.Error(), "no complete eval result") || tags(t, dir) != "" {
		t.Fatalf("got %v, tags %q", err, tags(t, dir))
	}
}

func TestReleaseRefusesBadTagsAndDirtyTrees(t *testing.T) {
	dir := repo(t)
	addResult(t, dir, "a", score())
	if err := release(cfg(dir, "0.1")); err == nil {
		t.Error("bad tag: want an error")
	}
	write(t, dir, "x", "dirty\n")
	if err := release(cfg(dir, "v0.1.0")); err == nil || !strings.Contains(err.Error(), "changes") {
		t.Errorf("dirty tree: got %v", err)
	}
}

func TestReleaseWantsEveryPluginAtTheTagsVersion(t *testing.T) {
	dir := repo(t)
	manifest := func(plugin, version string) {
		write(t, dir, "plugins/"+plugin+"/.claude-plugin/plugin.json", `{"name":"`+plugin+`","version":"`+version+`"}`+"\n")
	}
	manifest("factory-worker", "0.1.0")
	manifest("factory-captain", "0.0.1")
	manifest("factory-reviewer", "0.1.0")
	commit(t, dir, "manifests")
	addResult(t, dir, "a", score())
	err := release(cfg(dir, "v0.1.0"))
	if err == nil || !strings.Contains(err.Error(), `plugins/factory-captain/.claude-plugin/plugin.json has "0.0.1"`) ||
		strings.Contains(err.Error(), "factory-worker") || tags(t, dir) != "" {
		t.Fatalf("one plugin behind: got %v, tags %q", err, tags(t, dir))
	}
	manifest("factory-captain", "0.1.0")
	commit(t, dir, "bump")
	if err := release(cfg(dir, "v0.1.0")); err != nil {
		t.Fatalf("every plugin at 0.1.0: %v", err)
	}
}

func TestReleaseTagsAFirstReleaseAndMatchesResultsByPack(t *testing.T) {
	dir := repo(t)
	addResult(t, dir, "a", score())
	write(t, dir, "README.md", "docs only\n")
	commit(t, dir, "docs")
	if err := release(cfg(dir, "v0.1.0")); err != nil {
		t.Fatal(err)
	}
	if tags(t, dir) != "v0.1.0" {
		t.Fatalf("tags %q", tags(t, dir))
	}
	if err := release(cfg(dir, "v0.1.0")); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Errorf("same tag again: got %v", err)
	}
}

func TestReleaseComparesWithTheLastTag(t *testing.T) {
	dir := repo(t)
	addResult(t, dir, "a", score())
	tag(t, dir, "v0.1.0")

	write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
	commit(t, dir, "worse skill")
	bad := score()
	bad.FirstPasses = 2
	addResult(t, dir, "b", bad)
	err := release(cfg(dir, "v0.2.0"))
	if err == nil || !strings.Contains(err.Error(), "regression") || strings.Contains(tags(t, dir), "v0.2.0") {
		t.Fatalf("regression: got %v, tags %q", err, tags(t, dir))
	}

	write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "three\n")
	commit(t, dir, "better skill")
	addResult(t, dir, "c", score())
	if err := release(cfg(dir, "v0.2.0")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tags(t, dir), "v0.2.0") {
		t.Fatalf("tags %q", tags(t, dir))
	}
}

func TestReleaseWantsABaselineUnlessToldNot(t *testing.T) {
	dir := repo(t)
	tag(t, dir, "v0.0.1")
	write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
	commit(t, dir, "skill")
	addResult(t, dir, "a", score())
	err := release(cfg(dir, "v0.1.0"))
	if err == nil || !strings.Contains(err.Error(), "-no-baseline") {
		t.Fatalf("got %v", err)
	}
	c := cfg(dir, "v0.1.0")
	c.NoBaseline = true
	if err := release(c); err != nil {
		t.Fatal(err)
	}
}

func TestReleasePushesTheTag(t *testing.T) {
	dir := repo(t)
	remote := origin(t, dir)
	addResult(t, dir, "a", score())
	c := cfg(dir, "v0.1.0")
	c.Push = true
	if err := release(c); err != nil {
		t.Fatal(err)
	}
	if got := run(t, dir, "--git-dir="+remote, "tag", "-l"); got != "v0.1.0" {
		t.Fatalf("remote tags %q", got)
	}
}

func TestReleaseRefusesAPartialOrIncompleteRun(t *testing.T) {
	dir := repo(t)
	addRun(t, dir, "part", score(), true, "t1")
	addRun(t, dir, "old", score(), false, "t1")
	err := release(cfg(dir, "v0.1.0"))
	if err == nil || !strings.Contains(err.Error(), "no complete eval result") || tags(t, dir) != "" {
		t.Fatalf("got %v, tags %q", err, tags(t, dir))
	}
}

func TestReleaseWantsTheBaselinesTasks(t *testing.T) {
	dir := repo(t)
	addResult(t, dir, "a", score())
	tag(t, dir, "v0.1.0")
	write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
	write(t, dir, "evals/tasks/t3/task.json", "{}\n")
	commit(t, dir, "skill and a task")
	addResult(t, dir, "b", score())
	err := release(cfg(dir, "v0.2.0"))
	if err == nil || !strings.Contains(err.Error(), "tasks changed") || strings.Contains(tags(t, dir), "v0.2.0") {
		t.Fatalf("got %v, tags %q", err, tags(t, dir))
	}
}

func TestReleaseReadsTheBaselineFromTheTag(t *testing.T) {
	dir := repo(t)
	addResult(t, dir, "a", score())
	tag(t, dir, "v0.1.0")

	// A newer result for the tag's pack, committed after the tag, doesn't
	// replace the baseline the tag shipped with.
	soft := score()
	soft.FirstPasses = 0
	soft.Fill()
	defs, err := result.DefsAt(dir, "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	r := &result.Result{Version: "a", Pack: packAt(t, dir, "v0.1.0").String(), Date: "2026-06-01T00:00:00Z",
		Tasks: []string{"t1", "t2"}, Defs: defs, Harness: map[string]*result.Score{"copilot": soft}}
	if err := os.WriteFile(filepath.Join(dir, "evals/results/a.json"), mustJSON(t, r), 0o644); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "rerun the old pack")

	write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
	commit(t, dir, "worse skill")
	bad := score()
	bad.FirstPasses = 2
	addResult(t, dir, "b", bad)
	err = release(cfg(dir, "v0.2.0"))
	if err == nil || !strings.Contains(err.Error(), "regression") {
		t.Fatalf("want the tag's own baseline to catch the regression, got %v", err)
	}
}

func TestReleaseDoesNotCompareAPackWithItself(t *testing.T) {
	dir := repo(t)
	addResult(t, dir, "a", score())
	tag(t, dir, "v0.1.0")
	write(t, dir, "README.md", "docs only\n")
	commit(t, dir, "docs")
	c := cfg(dir, "v0.1.1")
	if err := release(c); err != nil {
		t.Fatal(err)
	}
	out := c.Out.(*bytes.Buffer).String()
	if !strings.Contains(out, "same pack as v0.1.0") || strings.Contains(out, "->") {
		t.Fatalf("output:\n%s", out)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReleaseBootstrapsATagThatPredatesEvalsOnlyWhenTold(t *testing.T) {
	dir := repo(t)
	tag(t, dir, "v0.0.1")
	addResult(t, dir, "a", score()) // the same pack as v0.0.1
	err := release(cfg(dir, "v0.1.0"))
	if err == nil || !strings.Contains(err.Error(), "predates the evals") {
		t.Fatalf("got %v", err)
	}
	c := cfg(dir, "v0.1.0")
	c.NoBaseline = true
	if err := release(c); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseChecksTagsAgainstOrigin(t *testing.T) {
	setup := func(t *testing.T) string {
		dir := repo(t)
		addResult(t, dir, "a", score())
		tag(t, dir, "v0.1.0")
		write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
		commit(t, dir, "skill")
		addResult(t, dir, "b", score())
		return dir
	}
	for name, c := range map[string]struct {
		break_ func(t *testing.T, dir string)
		tag    string
		want   string
	}{
		"latest tag missing locally": {func(t *testing.T, dir string) {
			run(t, dir, "push", "-q", "origin", "HEAD:refs/tags/v0.1.5")
		}, "v0.2.0", "fetch"},
		"local tag differs from origin's": {func(t *testing.T, dir string) {
			run(t, dir, "tag", "-f", "v0.1.0")
		}, "v0.2.0", "differs"},
		"latest tag is local only": {func(t *testing.T, dir string) {
			run(t, dir, "tag", "v0.1.5")
		}, "v0.2.0", "local only"},
		"origin unreachable": {func(t *testing.T, dir string) {
			run(t, dir, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
		}, "v0.2.0", "origin"},
		"tag on origin already": {func(t *testing.T, dir string) {
			run(t, dir, "push", "-q", "origin", "HEAD:refs/tags/v0.2.0")
		}, "v0.2.0", "exists"},
		"tag not after the latest": {func(t *testing.T, dir string) {}, "v0.0.9", "after"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := setup(t)
			c.break_(t, dir)
			for _, noBase := range []bool{false, true} {
				cf := cfg(dir, c.tag)
				cf.NoBaseline = noBase
				err := release(cf)
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("-no-baseline=%v: want an error with %q, got %v", noBase, c.want, err)
				}
			}
		})
	}
}

func TestReleaseRefusesAnInfrastructureFailureEvenWithNoBaseline(t *testing.T) {
	dir := repo(t)
	s := score()
	s.Infra = []string{"t1"}
	addResult(t, dir, "a", s)
	c := cfg(dir, "v0.1.0")
	c.NoBaseline = true
	err := release(c)
	if err == nil || !strings.Contains(err.Error(), "infrastructure") || tags(t, dir) != "" {
		t.Fatalf("got %v, tags %q", err, tags(t, dir))
	}
}

func TestReleaseWantsAResultForTheTasksAsTheyAreNow(t *testing.T) {
	for name, edit := range map[string]func(t *testing.T, dir string){
		"brief": func(t *testing.T, dir string) {
			write(t, dir, "evals/tasks/t1/task.json", `{"id":"t1","fixture":"evals/fixtures/f.bundle","task":"do more"}`+"\n")
		},
		"fixture": func(t *testing.T, dir string) { write(t, dir, "evals/fixtures/f.bundle", "two\n") },
	} {
		t.Run(name, func(t *testing.T) {
			dir := repo(t)
			addResult(t, dir, "a", score())
			tag(t, dir, "v0.1.0")
			write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
			commit(t, dir, "skill")
			addResult(t, dir, "b", score())
			edit(t, dir)
			commit(t, dir, "edit a task")
			// b ran the old task, so it doesn't count for HEAD.
			if err := release(cfg(dir, "v0.2.0")); err == nil || !strings.Contains(err.Error(), "no complete eval result") {
				t.Fatalf("stale result: got %v", err)
			}
			// A run of the edited task does, but the tag ran the old one.
			addResult(t, dir, "c", score())
			err := release(cfg(dir, "v0.2.0"))
			if err == nil || !strings.Contains(err.Error(), "tasks changed") || strings.Contains(tags(t, dir), "v0.2.0") {
				t.Fatalf("against the tag: got %v, tags %q", err, tags(t, dir))
			}
			c := cfg(dir, "v0.2.0")
			c.NoBaseline = true
			if err := release(c); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestReleaseRerunsDecideATaskFailure covers the gate end to end: a task
// that failed once and passed on a rerun still tags, with the rerun in the
// tag message, and a task that failed all three runs doesn't.
func TestReleaseRerunsDecideATaskFailure(t *testing.T) {
	setup := func(t *testing.T, head *result.Score) string {
		dir := repo(t)
		base := score()
		base.Failed = nil
		addResult(t, dir, "a", base)
		tag(t, dir, "v0.1.0")
		write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
		commit(t, dir, "skill")
		addResult(t, dir, "b", head)
		return dir
	}

	t.Run("passes on a rerun", func(t *testing.T) {
		h := score()
		h.Failed = nil
		h.Runs = map[string][]string{"t1": {"lane failed", "passed"}}
		dir := setup(t, h)
		c := cfg(dir, "v0.2.0")
		if err := release(c); err != nil {
			t.Fatalf("a task that passed on a rerun: %v\n%s", err, c.Out.(*bytes.Buffer))
		}
		msg := run(t, dir, "tag", "-l", "--format=%(contents)", "v0.2.0")
		if !strings.Contains(msg, "copilot t1: rerun, passed on a rerun (lane failed; passed)") {
			t.Fatalf("the tag message doesn't record the rerun:\n%s", msg)
		}
	})

	t.Run("fails every run", func(t *testing.T) {
		h := score()
		h.Failed = []string{"t1"}
		h.Runs = map[string][]string{"t1": {"lane failed", "lane failed", "timed out after 20 min"}}
		dir := setup(t, h)
		c := cfg(dir, "v0.2.0")
		err := release(c)
		if err == nil || !strings.Contains(err.Error(), "1 regression,") || strings.Contains(tags(t, dir), "v0.2.0") {
			t.Fatalf("got %v, tags %q", err, tags(t, dir))
		}
		out := c.Out.(*bytes.Buffer).String()
		if !strings.Contains(out, "regression: copilot t1: finished in the baseline, failed all 3 runs at HEAD") {
			t.Fatalf("output:\n%s", out)
		}
	})
}

// legacyBaseline tags v0.1.0 with a result keyed on the worker tree, as
// results were before the skill set hash.
func legacyBaseline(t *testing.T) string {
	t.Helper()
	dir := repo(t)
	addResult(t, dir, "a", score())
	path := filepath.Join(dir, "evals/results/a.json")
	r, err := result.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	r.Pack = run(t, dir, "rev-parse", "HEAD:plugins/factory-worker")
	if err := os.WriteFile(path, mustJSON(t, r), 0o644); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "key the result on the worker tree")
	tag(t, dir, "v0.1.0")
	return dir
}

func TestReleaseComparesWithAResultKeyedOnTheWorkerTree(t *testing.T) {
	dir := legacyBaseline(t)
	write(t, dir, "plugins/factory-worker/skills/a/SKILL.md", "two\n")
	commit(t, dir, "worse skill")
	bad := score()
	bad.FirstPasses = 0
	addResult(t, dir, "b", bad)
	if err := release(cfg(dir, "v0.2.0")); err == nil || !strings.Contains(err.Error(), "regression") {
		t.Fatalf("want the old result to catch the regression, got %v", err)
	}

	addResult(t, dir, "b", score())
	c := cfg(dir, "v0.2.0")
	if err := release(c); err != nil {
		t.Fatal(err)
	}
	if out := c.Out.(*bytes.Buffer).String(); !strings.Contains(out, "comparing v0.1.0") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestReleaseSeesAMoveToTheFlatLayoutAsTheSamePack(t *testing.T) {
	dir := legacyBaseline(t)
	write(t, dir, "skills/a/SKILL.md", "one\n")
	run(t, dir, "rm", "-q", "-r", "plugins/factory-worker/skills")
	write(t, dir, "registry.json", `{"schema": 1, "skills": [{"name": "a"}], "roles": {"dev": {"skills": ["a"]}}}`+"\n")
	commit(t, dir, "flatten")
	addResult(t, dir, "b", score())
	c := cfg(dir, "v0.2.0")
	if err := release(c); err != nil {
		t.Fatal(err)
	}
	if out := c.Out.(*bytes.Buffer).String(); !strings.Contains(out, "same pack as v0.1.0") {
		t.Fatalf("output:\n%s", out)
	}
}
