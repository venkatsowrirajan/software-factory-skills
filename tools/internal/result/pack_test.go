package result

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitT(t *testing.T, dir string, args ...string) string {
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

func put(t *testing.T, dir, path, body string) {
	t.Helper()
	p := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir, msg string) {
	t.Helper()
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", msg)
}

const pluginRegistry = `{"schema": 1, "skills": [
  {"name": "implement", "plugin": "factory-worker"},
  {"name": "write-like-me", "plugin": "factory-reviewer"},
  {"name": "review", "plugin": "factory-reviewer"}],
 "roles": {"dev": {"skills": ["write-like-me", "implement"]}, "review": {"skills": ["review", "write-like-me"]}}}
`

const flatRegistry = `{"schema": 1, "skills": [
  {"name": "implement"}, {"name": "write-like-me"}, {"name": "review"}],
 "roles": {"dev": {"skills": ["implement", "write-like-me"]}, "review": {"skills": ["review", "write-like-me"]}}}
`

// pluginRepo is a pack in the 0.4 layout: each skill under its plugin.
func pluginRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "registry.json", pluginRegistry)
	put(t, dir, "plugins/factory-worker/.claude-plugin/plugin.json", `{"version": "0.4.1"}`)
	put(t, dir, "plugins/factory-worker/skills/implement/SKILL.md", "implement\n")
	put(t, dir, "plugins/factory-worker/skills/implement/references/a.md", "a\n")
	put(t, dir, "plugins/factory-reviewer/skills/write-like-me/SKILL.md", "voice\n")
	put(t, dir, "plugins/factory-reviewer/skills/review/SKILL.md", "review\n")
	commitAll(t, dir, "pack")
	return dir
}

func TestPackIsTheSameAfterSkillsMoveToTheFlatLayout(t *testing.T) {
	dir := pluginRepo(t)
	before, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "mv", "plugins/factory-worker/skills/implement", "skills/implement")
	gitT(t, dir, "mv", "plugins/factory-reviewer/skills/write-like-me", "skills/write-like-me")
	gitT(t, dir, "mv", "plugins/factory-reviewer/skills/review", "skills/review")
	gitT(t, dir, "rm", "-q", "-r", "plugins")
	put(t, dir, "registry.json", flatRegistry)
	commitAll(t, dir, "flatten")
	after, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if before.Skills == "" || before.Skills != after.Skills {
		t.Fatalf("the skill set hash changed with the layout: %q -> %q", before.Skills, after.Skills)
	}
	if before.Tree == "" || after.Tree != "" {
		t.Fatalf("legacy tree before %q after %q, want one only before the move", before.Tree, after.Tree)
	}
	if !before.Same(after) {
		t.Fatal("the two layouts aren't the same pack")
	}
}

func TestPackChangesOnlyWithTheDevRolesSkills(t *testing.T) {
	dir := pluginRepo(t)
	base, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, path, body string
		same             bool
	}{
		{"a reviewer-only skill", "plugins/factory-reviewer/skills/review/SKILL.md", "review two\n", true},
		{"the plugin version", "plugins/factory-worker/.claude-plugin/plugin.json", `{"version": "0.5.0"}`, true},
		{"docs", "docs/x.md", "x\n", true},
		{"a dev skill's reference", "plugins/factory-worker/skills/implement/references/a.md", "b\n", false},
		{"a dev skill from another plugin", "plugins/factory-reviewer/skills/write-like-me/SKILL.md", "voice two\n", false},
	} {
		put(t, dir, c.path, c.body)
		commitAll(t, dir, c.name)
		got, err := PackAt(dir, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		if (got.Skills == base.Skills) != c.same {
			t.Errorf("%s: skill set %q, base %q, want same=%v", c.name, got.Skills, base.Skills, c.same)
		}
		base = got
	}
}

func TestPackAtATagWithNoDevRoleIsItsWorkerTree(t *testing.T) {
	dir := t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "plugins/factory-worker/skills/implement/SKILL.md", "implement\n")
	commitAll(t, dir, "old pack")
	p, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if want := gitT(t, dir, "rev-parse", "HEAD:plugins/factory-worker"); p.Skills != "" || p.Tree != want || p.String() != want {
		t.Fatalf("got %+v, want only the tree %s", p, want)
	}
	if _, err := SkillSetAt(dir, "HEAD"); err == nil {
		t.Fatal("want an error for a ref with no dev role")
	}
}

func TestPackAtRefusesAMissingDevSkill(t *testing.T) {
	dir := pluginRepo(t)
	gitT(t, dir, "rm", "-q", "-r", "plugins/factory-worker/skills/implement")
	commitAll(t, dir, "drop implement")
	if _, err := PackAt(dir, "HEAD"); err == nil || !strings.Contains(err.Error(), "implement") {
		t.Fatalf("want an error naming implement, got %v", err)
	}
}

func TestForPackMatchesAnOldResultByItsWorkerTree(t *testing.T) {
	p := Pack{Skills: "s", Tree: "t"}
	old, now := complete("t", "a"), complete("s", "a")
	now.Date = "2026-02-01T00:00:00Z"
	if r := ForPack([]*Result{old}, p, defs("a")); r == nil || r.Pack != "t" {
		t.Fatalf("an old result keyed on the worker tree didn't count: %+v", r)
	}
	if r := ForPack([]*Result{old, now}, p, defs("a")); r == nil || r.Pack != "s" {
		t.Fatalf("want the newer skill set result, got %+v", r)
	}
	if r := ForPack([]*Result{complete("x", "a")}, p, defs("a")); r != nil {
		t.Fatalf("another pack counted: %+v", r)
	}
}

func TestPackSameComparesSkillSetsBeforeTrees(t *testing.T) {
	for _, c := range []struct {
		p, q Pack
		want bool
	}{
		{Pack{Skills: "s", Tree: "t"}, Pack{Skills: "s", Tree: "u"}, true},
		{Pack{Skills: "s", Tree: "t"}, Pack{Skills: "r", Tree: "t"}, false},
		{Pack{Tree: "t"}, Pack{Skills: "s", Tree: "t"}, true},
		{Pack{Tree: "t"}, Pack{Skills: "s", Tree: "u"}, false},
		{Pack{Skills: "s"}, Pack{Tree: "t"}, false},
	} {
		if got := c.p.Same(c.q); got != c.want {
			t.Errorf("%+v.Same(%+v) = %v, want %v", c.p, c.q, got, c.want)
		}
	}
}

func TestPackHashesTheSkillNames(t *testing.T) {
	dir := pluginRepo(t)
	before, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "mv", "plugins/factory-worker/skills/implement", "plugins/factory-worker/skills/build")
	put(t, dir, "registry.json", strings.ReplaceAll(pluginRegistry, "implement", "build"))
	commitAll(t, dir, "rename")
	after, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if before.Skills == after.Skills {
		t.Fatal("renaming a dev skill kept the hash")
	}
}

// With a skill in both layouts, agent-kernel loads skills/<name>, so the
// hash follows that copy and not the plugin's.
func TestPackPrefersTheFlatCopyOfASkill(t *testing.T) {
	dir := pluginRepo(t)
	put(t, dir, "skills/implement/SKILL.md", "flat implement\n")
	commitAll(t, dir, "flat copy")
	base, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "skills/implement/SKILL.md", "flat implement two\n")
	commitAll(t, dir, "edit the flat copy")
	flat, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if flat.Skills == base.Skills {
		t.Fatal("an edit to skills/implement, the copy the kernel loads, kept the hash")
	}
	put(t, dir, "plugins/factory-worker/skills/implement/SKILL.md", "plugin implement two\n")
	commitAll(t, dir, "edit the plugin copy")
	plugin, err := PackAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if plugin.Skills != flat.Skills {
		t.Fatal("an edit to the plugin copy, which the kernel doesn't load, changed the hash")
	}
}
