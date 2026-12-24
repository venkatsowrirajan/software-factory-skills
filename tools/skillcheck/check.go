package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// The kernel delivers for both lane plugins. A local rebase is fine:
// conflict rounds ask for one.
var lanePlugins = []string{"factory-worker", "factory-reviewer"}

// opts matches a command's global options, like git -C dir, gh --repo o/r or
// gh -Ro/r. A value is any run of plain and quoted segments.
const (
	optVal = `(?:"[^"]*"|'[^']*'|[^\s"']+)+`
	opts   = `(?:\s+(?:-C|-c|-R|--repo|--git-dir|--work-tree)\s+` + optVal + `|\s+-[A-Za-z]` + optVal + `|\s+--?[\w-]+(?:=` + optVal + `)?)*`
)

var (
	deliveryRe     = regexp.MustCompile(`\bgit` + opts + `\s+(?:push|worktree)\b|\bgh` + opts + `\s+(?:pr|api|repo)\b`)
	shaRe          = regexp.MustCompile(`^[0-9a-f]{40}$`)
	voiceRulesRe   = regexp.MustCompile(`(?:~/|\$HOME/|\$\{HOME\}/)write-like-me\.md\b|\bWRITE_LIKE_ME_RULES\b`)
	voiceProfileRe = regexp.MustCompile(`\bWRITE_LIKE_ME_PROFILE\b|\bwrite-like-me/profile\.md\b`)
	voiceInvokeRe  = regexp.MustCompile("(?i)\\binvoke\\b[^.`]{0,40}`(?:factory-reviewer:)?write-like-me`")
	voiceNegatedRe = regexp.MustCompile("(?i)(?:\\bnot|\\bnever|n't)\\s+$")
	mdRefRe        = regexp.MustCompile("[(`]([\\w./-]+\\.md)[)`]")
	homeDotDirRe   = regexp.MustCompile(`(?:~|\$HOME|\$\{HOME\})/\.([\w-]+)`)
	creditLikeRe   = regexp.MustCompile(`(?i)^skills?\b`)
	noticeHeadRe   = regexp.MustCompile(`^\S.* \(https://github\.com/([\w.-]+/[\w.-]+)\)$`)
	creditRe       = regexp.MustCompile(`^Skill ([\w-]+): repo ([\w.-]+/[\w.-]+), path (\S+), commit (\S+), license (\S+)$`)
)

// sharedHomeDirs are the hidden home dirs a shared skill may name: XDG
// defaults and the host's own config. Any other one is a personal default.
var sharedHomeDirs = map[string]bool{"config": true, "local": true, "cache": true, "claude": true}

type registry struct {
	Skills []entry `json:"skills"`
}

type entry struct {
	Name    string   `json:"name"`
	Plugin  string   `json:"plugin"`
	Mirrors []string `json:"mirrors,omitempty"`
	Job     string   `json:"job"`
	Load    string   `json:"load"`
	// Source must be present and null: a copied skill is a fork we own.
	Source json.RawMessage `json:"source"`
	// Forked marks a skill copied from upstream. NOTICE must credit it once.
	Forked bool `json:"forked,omitempty"`
	// Modified is gone with upstream tracking. Decoded only to reject it.
	Modified json.RawMessage `json:"modified"`
	// WritesProse marks a skill that drafts text for people, so it must invoke write-like-me.
	WritesProse bool `json:"writes_prose,omitempty"`
}

type marketplace struct {
	Plugins []struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	} `json:"plugins"`
}

type skillMeta struct {
	Name                   string `yaml:"name"`
	Description            string `yaml:"description"`
	DisableModelInvocation bool   `yaml:"disable-model-invocation"`
	UserInvocable          *bool  `yaml:"user-invocable"`
}

// Check returns every rule the repo at root breaks.
func Check(root string) []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	var reg registry
	if err := readJSON(filepath.Join(root, "registry.json"), &reg); err != nil {
		return []error{err}
	}
	var mkt marketplace
	if err := readJSON(filepath.Join(root, ".claude-plugin", "marketplace.json"), &mkt); err != nil {
		return []error{err}
	}
	plugins := map[string]bool{}
	for _, p := range mkt.Plugins {
		plugins[p.Name] = true
		if want := "./plugins/" + p.Name; p.Source != want {
			bad("marketplace plugin %s: source is %q, want %q", p.Name, p.Source, want)
		}
		manifest := filepath.ToSlash(filepath.Join("plugins", p.Name, ".claude-plugin", "plugin.json"))
		var pj struct {
			Name string `json:"name"`
		}
		if err := readJSON(filepath.Join(root, manifest), &pj); err != nil {
			bad("%v", err)
		} else if pj.Name != p.Name {
			bad("%s: name is %q, want %q", manifest, pj.Name, p.Name)
		}
	}

	jobs := map[string]string{}
	registered := map[string]bool{}
	for _, e := range reg.Skills {
		if e.Name == "" {
			bad("registry entry with no name")
			continue
		}
		dir := filepath.ToSlash(filepath.Join("plugins", e.Plugin, "skills", e.Name))
		if registered[dir] {
			bad("%s: listed twice", e.Name)
		}
		registered[dir] = true
		if !plugins[e.Plugin] {
			bad("%s: plugin %q is not in marketplace.json", e.Name, e.Plugin)
		}
		if e.Job == "" {
			bad("%s: no job", e.Name)
		} else if other, ok := jobs[e.Job]; ok {
			bad("job %q is claimed by %s and %s", e.Job, other, e.Name)
		} else {
			jobs[e.Job] = e.Name
		}
		if e.Load != "auto" && e.Load != "typed" && e.Load != "internal" {
			bad("%s: load must be auto, typed or internal, not %q", e.Name, e.Load)
		}
		if e.Source == nil {
			bad("%s: no source key, set it to null", e.Name)
		} else if string(e.Source) != "null" {
			bad("%s: source must be null, credit the upstream in NOTICE instead", e.Name)
		}
		if e.Modified != nil {
			bad("%s: drop modified, forks are not tracked against upstream", e.Name)
		}
		checkSkillFile(root, dir, e, bad)
		if e.WritesProse {
			checkVoiceInvocation(root, dir, e, bad)
		}
		for _, plugin := range e.Mirrors {
			mirrorDir := filepath.ToSlash(filepath.Join("plugins", plugin, "skills", e.Name))
			if registered[mirrorDir] {
				bad("%s: listed twice", mirrorDir)
			}
			registered[mirrorDir] = true
			if !plugins[plugin] {
				bad("%s: mirror plugin %q is not in marketplace.json", e.Name, plugin)
			}
			checkSkillFile(root, mirrorDir, e, bad)
			checkMirror(root, dir, mirrorDir, bad)
		}
	}

	dirs, _ := filepath.Glob(filepath.Join(root, "plugins", "*", "skills", "*"))
	for _, d := range dirs {
		rel, _ := filepath.Rel(root, d)
		if rel = filepath.ToSlash(rel); !registered[rel] {
			bad("%s has no registry entry", rel)
		}
	}

	checkNotice(root, reg, bad)

	for _, plugin := range lanePlugins {
		errs = append(errs, checkDelivery(root, plugin)...)
	}
	errs = append(errs, checkVoiceRules(root)...)
	errs = append(errs, checkHomePaths(root)...)
	return errs
}

// licenseTexts holds the start of each license text NOTICE must carry for
// the credits that name it.
var licenseTexts = map[string]string{
	"MIT": "MIT License\n\nPermission is hereby granted, free of charge",
}

// checkNotice wants NOTICE to credit every forked skill exactly once, with
// its upstream repo, path, full commit sha and license, under the heading of
// that repo, and to carry the text of every license it names.
func checkNotice(root string, reg registry, bad func(string, ...any)) {
	body, err := os.ReadFile(filepath.Join(root, "NOTICE"))
	if err != nil {
		bad("%v", err)
		return
	}
	forked := map[string]bool{}
	for _, e := range reg.Skills {
		forked[e.Name] = e.Forked
	}
	credited := map[string]bool{}
	licenses := map[string]bool{}
	heading := ""
	for i, raw := range strings.Split(string(body), "\n") {
		if m := noticeHeadRe.FindStringSubmatch(raw); m != nil {
			heading = m[1]
			continue
		}
		line := strings.TrimSpace(raw)
		if !creditLikeRe.MatchString(line) {
			continue
		}
		m := creditRe.FindStringSubmatch(line)
		if m == nil {
			bad("NOTICE:%d: credit must read \"Skill <name>: repo <owner/repo>, path <path>, commit <sha>, license <license>\"", i+1)
			continue
		}
		name, repo, commit, license := m[1], m[2], m[4], m[5]
		if isForked, ok := forked[name]; !ok {
			bad("NOTICE:%d: credits %s, which has no registry entry", i+1, name)
		} else if !isForked {
			bad("NOTICE:%d: credits %s, which is not marked forked in registry.json", i+1, name)
		}
		if credited[name] {
			bad("NOTICE:%d: credits %s twice", i+1, name)
		}
		credited[name] = true
		if repo != heading {
			bad("NOTICE:%d: %s credits repo %s under the heading for %q", i+1, name, repo, heading)
		}
		if !shaRe.MatchString(commit) {
			bad("NOTICE:%d: %s commit must be a full 40-character sha, not %q", i+1, name, commit)
		}
		licenses[license] = true
	}
	for _, e := range reg.Skills {
		if e.Forked && !credited[e.Name] {
			bad("%s: forked but NOTICE has no Skill credit for it", e.Name)
		}
	}
	for license := range licenses {
		if text, ok := licenseTexts[license]; !ok || !strings.Contains(string(body), text) {
			bad("NOTICE: credits name license %s but NOTICE does not carry its text", license)
		}
	}
}

// checkVoiceInvocation wants the skill's SKILL.md, or a .md file it names
// inside the plugin's skills, to invoke write-like-me by catalog name.
func checkVoiceInvocation(root, dir string, e entry, bad func(string, ...any)) {
	skills := filepath.Join(root, "plugins", e.Plugin, "skills") + string(filepath.Separator)
	body, err := os.ReadFile(filepath.Join(root, dir, "SKILL.md"))
	if err != nil {
		return
	}
	texts := [][]byte{body}
	for _, m := range mdRefRe.FindAllSubmatch(body, -1) {
		ref := filepath.Join(root, dir, string(m[1]))
		if !strings.HasPrefix(ref, skills) {
			continue
		}
		if b, err := os.ReadFile(ref); err == nil {
			texts = append(texts, b)
		}
	}
	for _, t := range texts {
		if invokesVoice(t) {
			return
		}
	}
	bad("%s: writes prose but never invokes write-like-me by catalog name in SKILL.md or a reference it loads", e.Name)
}

// invokesVoice reports whether text invokes write-like-me, ignoring
// exemptions like "do not invoke `write-like-me`".
func invokesVoice(text []byte) bool {
	for _, m := range voiceInvokeRe.FindAllIndex(text, -1) {
		if !voiceNegatedRe.Match(text[max(0, m[0]-16):m[0]]) {
			return true
		}
	}
	return false
}

func checkVoiceRules(root string) []error {
	var errs []error
	base := filepath.Join(root, "plugins")
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 3 || parts[1] != "skills" {
			return nil
		}
		if d.IsDir() {
			if len(parts) == 3 && parts[2] == "write-like-me" {
				return filepath.SkipDir
			}
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		profileBuilder := parts[0] == "factory-captain" && parts[2] == "build-write-like-me"
		for i, line := range strings.Split(string(body), "\n") {
			if voiceRulesRe.MatchString(line) || (!profileBuilder && voiceProfileRe.MatchString(line)) {
				errs = append(errs, fmt.Errorf("plugins/%s:%d: invoke write-like-me instead of referencing its rules or profile files directly", filepath.ToSlash(rel), i+1))
			}
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return errs
}

// checkHomePaths rejects personal hidden home dirs like ~/.relay in plugin
// files. Shared skills take such locations from an env var with an XDG default.
func checkHomePaths(root string) []error {
	var errs []error
	err := filepath.WalkDir(filepath.Join(root, "plugins"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if d.IsDir() {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		for i, line := range strings.Split(string(body), "\n") {
			for _, m := range homeDotDirRe.FindAllStringSubmatch(line, -1) {
				if !sharedHomeDirs[m[1]] {
					errs = append(errs, fmt.Errorf("%s:%d: personal home path %q; use an env var with an XDG default", filepath.ToSlash(rel), i+1, m[0]))
				}
			}
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return errs
}

func checkMirror(root, canonical, mirror string, bad func(string, ...any)) {
	files := map[string][]byte{}
	for i, dir := range []string{canonical, mirror} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(filepath.Join(root, dir), path)
			if err != nil {
				return err
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if i == 0 {
				files[rel] = body
			} else {
				want, ok := files[rel]
				if !ok || !bytes.Equal(body, want) {
					bad("%s/%s differs from canonical %s", mirror, filepath.ToSlash(rel), canonical)
				}
				delete(files, rel)
			}
			return nil
		})
		if err != nil {
			bad("%s: %v", dir, err)
		}
	}
	for rel := range files {
		bad("%s/%s is missing from mirror of %s", mirror, filepath.ToSlash(rel), canonical)
	}
}

func checkSkillFile(root, dir string, e entry, bad func(string, ...any)) {
	path := dir + "/SKILL.md"
	body, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		bad("%s: %s is missing", e.Name, path)
		return
	}
	fm, err := frontmatter(string(body))
	if err != nil {
		bad("%s: SKILL.md %v", e.Name, err)
		return
	}
	if fm.Name != e.Name {
		bad("%s: SKILL.md name is %q", e.Name, fm.Name)
	}
	if strings.TrimSpace(fm.Description) == "" {
		bad("%s: SKILL.md has no description", e.Name)
	}
	switch {
	case e.Load == "internal" && (!fm.DisableModelInvocation || fm.UserInvocable == nil || *fm.UserInvocable):
		bad("%s: load is internal but SKILL.md needs disable-model-invocation: true and user-invocable: false", e.Name)
	case e.Load == "typed" && !fm.DisableModelInvocation:
		bad("%s: load is typed but SKILL.md lacks disable-model-invocation: true", e.Name)
	case e.Load == "auto" && fm.DisableModelInvocation:
		bad("%s: SKILL.md has disable-model-invocation: true but load is auto", e.Name)
	}
}

// frontmatter decodes the YAML between the opening and closing "---" lines.
func frontmatter(body string) (skillMeta, error) {
	var m skillMeta
	lines := strings.Split(body, "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return m, fmt.Errorf("does not start with ---")
	}
	for i, l := range lines[1:] {
		if strings.TrimRight(l, " \r") == "---" {
			if err := yaml.Unmarshal([]byte(strings.Join(lines[1:i+1], "\n")), &m); err != nil {
				return m, fmt.Errorf("frontmatter: %w", err)
			}
			return m, nil
		}
	}
	return m, fmt.Errorf("frontmatter has no closing ---")
}

func checkDelivery(root, plugin string) []error {
	var errs []error
	base := filepath.Join(root, "plugins", plugin)
	walkErr := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if d.IsDir() {
			return nil
		}
		body, err := os.ReadFile(p)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		lines := strings.Split(string(body), "\n")
		for n := 0; n < len(lines); n++ {
			// A shell line ending in a backslash continues on the next one.
			start, cmd := n, strings.TrimRight(lines[n], "\r")
			for strings.HasSuffix(cmd, `\`) && n+1 < len(lines) {
				n++
				cmd = strings.TrimSuffix(cmd, `\`) + " " + strings.TrimRight(lines[n], "\r")
			}
			if m := deliveryRe.FindString(cmd); m != "" {
				errs = append(errs, fmt.Errorf("%s:%d: %s skills must not deliver (%q)", filepath.ToSlash(rel), start+1, strings.TrimPrefix(plugin, "factory-"), m))
			}
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errs
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
