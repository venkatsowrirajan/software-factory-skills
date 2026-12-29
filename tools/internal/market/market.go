// Package market builds the Claude Code and Copilot CLI marketplace plugins
// from registry.json's roles. Each skill lives once at skills/<name>, and
// each plugin dir holds one symlink per skill its role carries, pointing at
// that dir. Both harnesses copy a symlinked skill as real files when they
// install a plugin, and agent-kernel reads skills/<name> and never the links.
//
// The generated plugins keep `<plugin>@software-factory-skills` installs
// updating for one release, until captains get their skills from the kernel.
package market

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// Roles maps each marketplace plugin to the registry role it carries.
var Roles = map[string]string{
	"factory-worker":   "dev",
	"factory-reviewer": "review",
	"factory-captain":  "captain",
}

var nameRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// ValidName reports whether name can be a skill dir: [a-z0-9-] only, as
// agent-kernel requires.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// target is where a link at plugins/<plugin>/skills/<name> points, relative
// to its own dir.
func target(name string) string { return "../../../skills/" + name }

// ReadRoles reads the skills each role carries from root's registry.json.
func ReadRoles(root string) (map[string][]string, error) {
	b, err := os.ReadFile(filepath.Join(root, "registry.json"))
	if err != nil {
		return nil, err
	}
	var reg struct {
		Roles map[string]struct {
			Skills []string `json:"skills"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(b, &reg); err != nil {
		return nil, fmt.Errorf("registry.json: %w", err)
	}
	roles := map[string][]string{}
	for name, r := range reg.Roles {
		roles[name] = r.Skills
	}
	return roles, nil
}

// Want lists the skills each plugin should link, sorted, from the skills
// each role carries.
func Want(roles map[string][]string) (map[string][]string, error) {
	want := map[string][]string{}
	for plugin, role := range Roles {
		skills, ok := roles[role]
		if !ok {
			return nil, fmt.Errorf("plugin %s: registry.json has no role %s", plugin, role)
		}
		want[plugin] = append([]string(nil), skills...)
		sort.Strings(want[plugin])
	}
	return want, nil
}

// Check returns every way plugins/*/skills under root differs from want: a
// missing or extra link, a link to the wrong place, or anything that isn't a
// link, such as a skill dir copied into a plugin.
func Check(root string, want map[string][]string) []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	fix := "; run go run ./tools/release -plugins"
	dirs, _ := filepath.Glob(filepath.Join(root, "plugins", "*"))
	for _, d := range dirs {
		if _, ok := want[filepath.Base(d)]; !ok {
			if _, err := os.Lstat(filepath.Join(d, "skills")); err == nil {
				bad("plugins/%s/skills: %s is not a marketplace plugin", filepath.Base(d), filepath.Base(d))
			}
		}
	}
	plugins := make([]string, 0, len(want))
	for p := range want {
		plugins = append(plugins, p)
	}
	sort.Strings(plugins)
	for _, plugin := range plugins {
		dir := filepath.Join(root, "plugins", plugin, "skills")
		rel := "plugins/" + plugin + "/skills"
		if info, err := os.Lstat(dir); err != nil {
			bad("%s: %v%s", rel, err, fix)
			continue
		} else if !info.IsDir() {
			bad("%s is not a dir%s", rel, fix)
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			bad("%s: %v", rel, err)
			continue
		}
		wanted := map[string]bool{}
		for _, s := range want[plugin] {
			wanted[s] = true
		}
		for _, e := range entries {
			p := rel + "/" + e.Name()
			if e.Type()&fs.ModeSymlink == 0 {
				bad("%s is not a symlink: skills live in skills/<name>%s", p, fix)
				continue
			}
			if !wanted[e.Name()] {
				bad("%s: role %s doesn't carry %s%s", p, Roles[plugin], e.Name(), fix)
				continue
			}
			delete(wanted, e.Name())
			if t, err := os.Readlink(filepath.Join(dir, e.Name())); err != nil {
				bad("%s: %v", p, err)
			} else if t != target(e.Name()) {
				bad("%s points at %s, want %s%s", p, t, target(e.Name()), fix)
			}
		}
		var missing []string
		for s := range wanted {
			missing = append(missing, s)
		}
		sort.Strings(missing)
		for _, s := range missing {
			bad("%s/%s is missing: role %s carries it%s", rel, s, Roles[plugin], fix)
		}
	}
	return errs
}

// Write replaces plugins/<plugin>/skills under root with want's links. It
// refuses to remove anything there but symlinks, so it never deletes a skill.
func Write(root string, want map[string][]string) error {
	for plugin, skills := range want {
		dir := filepath.Join(root, "plugins", plugin, "skills")
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, e := range entries {
			if e.Type()&fs.ModeSymlink == 0 {
				return fmt.Errorf("plugins/%s/skills/%s is not a symlink; move it to skills/%s first", plugin, e.Name(), e.Name())
			}
		}
		for _, e := range entries {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		for _, s := range skills {
			if !ValidName(s) {
				return fmt.Errorf("role %s: skill name %q isn't [a-z0-9-]", Roles[plugin], s)
			}
			if err := os.Symlink(target(s), filepath.Join(dir, s)); err != nil {
				return err
			}
		}
	}
	return nil
}
