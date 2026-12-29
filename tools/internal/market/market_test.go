package market

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repo(t *testing.T) (string, map[string][]string) {
	t.Helper()
	root := t.TempDir()
	for _, s := range []string{"implement", "review", "plan", "write-like-me"} {
		if err := os.MkdirAll(filepath.Join(root, "skills", s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	want, err := Want(map[string][]string{
		"dev":     {"write-like-me", "implement"},
		"review":  {"review", "write-like-me"},
		"captain": {"plan"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return root, want
}

func TestWriteThenCheck(t *testing.T) {
	root, want := repo(t)
	if err := Write(root, want); err != nil {
		t.Fatal(err)
	}
	if errs := Check(root, want); len(errs) > 0 {
		t.Fatalf("fresh links fail: %v", errs)
	}
	if _, err := os.Stat(filepath.Join(root, "plugins/factory-worker/skills/implement")); err != nil {
		t.Fatalf("link doesn't resolve: %v", err)
	}
	// A second write replaces the links in place.
	if err := Write(root, want); err != nil {
		t.Fatal(err)
	}
}

func TestCheckFindsDrift(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(root string)
		want   string
	}{
		{"copied skill dir", func(root string) {
			p := filepath.Join(root, "plugins/factory-captain/skills/plan")
			os.Remove(p)
			os.MkdirAll(p, 0o755)
		}, "plugins/factory-captain/skills/plan is not a symlink"},
		{"missing link", func(root string) {
			os.Remove(filepath.Join(root, "plugins/factory-worker/skills/implement"))
		}, "plugins/factory-worker/skills/implement is missing: role dev carries it"},
		{"extra link", func(root string) {
			os.Symlink("../../../skills/plan", filepath.Join(root, "plugins/factory-worker/skills/plan"))
		}, "plugins/factory-worker/skills/plan: role dev doesn't carry plan"},
		{"wrong target", func(root string) {
			p := filepath.Join(root, "plugins/factory-reviewer/skills/review")
			os.Remove(p)
			os.Symlink("../../../skills/plan", p)
		}, "plugins/factory-reviewer/skills/review points at ../../../skills/plan"},
		{"no skills dir", func(root string) {
			os.RemoveAll(filepath.Join(root, "plugins/factory-captain/skills"))
		}, "plugins/factory-captain/skills: "},
		{"unknown plugin", func(root string) {
			os.MkdirAll(filepath.Join(root, "plugins/factory-extra/skills"), 0o755)
		}, "plugins/factory-extra/skills: factory-extra is not a marketplace plugin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, want := repo(t)
			if err := Write(root, want); err != nil {
				t.Fatal(err)
			}
			tc.mutate(root)
			errs := Check(root, want)
			for _, err := range errs {
				if strings.Contains(err.Error(), tc.want) {
					return
				}
			}
			t.Fatalf("want %q, got %v", tc.want, errs)
		})
	}
}

func TestWriteKeepsRealDirs(t *testing.T) {
	root, want := repo(t)
	p := filepath.Join(root, "plugins/factory-captain/skills/plan")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, want); err == nil || !strings.Contains(err.Error(), "is not a symlink") {
		t.Fatalf("want a refusal, got %v", err)
	}
	if info, err := os.Lstat(p); err != nil || !info.IsDir() {
		t.Fatalf("Write removed a real dir: %v", err)
	}
}

func TestWantNeedsEveryRole(t *testing.T) {
	if _, err := Want(map[string][]string{"dev": {"implement"}}); err == nil {
		t.Fatal("want an error for missing roles")
	}
}
