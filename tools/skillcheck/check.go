package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/market"
)

// The kernel delivers for the lanes these roles load, so their skills must
// not. A local rebase is fine: conflict rounds ask for one. The captain role
// may deliver.
var deliveryRoles = []string{"dev", "review"}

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
	voiceInvokeRe  = regexp.MustCompile("(?i)\\binvoke\\b[^.`]{0,40}`write-like-me`")
	voiceNegatedRe = regexp.MustCompile("(?i)(?:\\bnot|\\bnever|n't)\\s+$")
	mdRefRe        = regexp.MustCompile("[(`]([\\w./-]+\\.md)[)`]")
	homeDotDirRe   = regexp.MustCompile(`(?:~|\$HOME|\$\{HOME\})/\.([\w-]+)`)
	creditLikeRe   = regexp.MustCompile(`(?i)^skills?\b`)
	noticeHeadRe   = regexp.MustCompile(`^\S.* \(https://github\.com/([\w.-]+/[\w.-]+)\)$`)
	creditRe       = regexp.MustCompile(`^Skill ([\w-]+): repo ([\w.-]+/[\w.-]+), path (\S+), commit (\S+), license (\S+)$`)
	// siblingRefRe matches a path with a ../ segment anywhere in it. The path
	// starts after any character that can't be in a path, as in **../x** or
	// --dir=../x. It may begin with a placeholder like ${DIR}/ or <dir>/, or
	// with a bare / after an expression, as in "$DIR"/../x or $(dirname "$0")/../x.
	siblingRefRe = regexp.MustCompile(`(?:^|[^\w./-])((?:(?:\$\{[^}\s]*\}|\$\w+|\{[^}\s]*\}|<[^>\s]*>)?/)?(?:[\w.-]+/)*?\.\./[\w./-]*)`)
	// placeholderRe matches the leading placeholder segment of such a path,
	// such as $DIR/, ${CLAUDE_SKILL_DIR}/, {skill}/, <skill-dir>/ or a bare /.
	placeholderRe = regexp.MustCompile(`^(?:\$\{[^}]*\}|\$\w+|\{[^}]*\}|<[^>]*>)?/`)
)

// knownSchemas are the registry.json schema versions this checker understands.
var knownSchemas = map[int]bool{1: true}

// knownContracts are the agent-kernel skills pack contract versions this pack
// is written against. `ak skills contract` prints the kernel's version.
var knownContracts = map[int]bool{1: true}

// sharedHomeDirs are the hidden home dirs a shared skill may name: XDG
// defaults and the host's own config. Any other one is a personal default.
var sharedHomeDirs = map[string]bool{"config": true, "local": true, "cache": true, "claude": true}

type registry struct {
	Schema *int            `json:"schema"`
	Skills []entry         `json:"skills"`
	Roles  json.RawMessage `json:"roles"`
	// Graph holds the skill graph's version and the default cap on a loop
	// move. checkGraph decodes it.
	Graph json.RawMessage `json:"graph"`
	// Contract is the version of agent-kernel's skills pack contract the
	// registry declares.
	Contract *int `json:"contract"`
}

// role is one skill set agent-kernel can assemble for a lane or session: the
// skills it carries.
type role struct {
	Skills []string `json:"skills"`
}

type entry struct {
	Name string `json:"name"`
	Job  string `json:"job"`
	Load string `json:"load"`
	// Source must be present and null: a copied skill is a fork we own.
	Source json.RawMessage `json:"source"`
	// Forked marks a skill copied from upstream. NOTICE must credit it once.
	Forked bool `json:"forked,omitempty"`
	// Modified is gone with upstream tracking. Decoded only to reject it.
	Modified json.RawMessage `json:"modified"`
	// WritesProse marks a skill that drafts text for people, so it must invoke write-like-me.
	WritesProse bool `json:"writes_prose,omitempty"`
	// Unshipped marks a registered skill that no role carries yet.
	Unshipped bool `json:"unshipped,omitempty"`
	// Entry marks a skill the captain may start a flow at, on the triggers
	// it lists.
	Entry *entryPoint `json:"entry,omitempty"`
	// Calls lists the skills this one runs inside its own session, in order.
	Calls []string `json:"calls,omitempty"`
	// Next lists the moves after this skill ends. checkGraph decodes them.
	Next []json.RawMessage `json:"next,omitempty"`
	// Outcomes lists the words this skill can end on, the on words of its
	// next moves.
	Outcomes []string `json:"outcomes,omitempty"`
	// Utility marks a skill callable from anywhere, outside the flow.
	Utility bool `json:"utility,omitempty"`
	// Lenses lists optional passes in this skill's own references that run
	// only when asked for.
	Lenses []lens `json:"lenses,omitempty"`
}

// entryPoint lists the kinds of work that start a flow at a skill.
type entryPoint struct {
	On []string `json:"on"`
}

// lens is an optional pass a skill runs from one of its own files.
type lens struct {
	Name string `json:"name"`
	Ref  string `json:"ref"`
	When string `json:"when"`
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
	versions := map[string][]string{}
	for _, p := range mkt.Plugins {
		if want := "./plugins/" + p.Name; p.Source != want {
			bad("marketplace plugin %s: source is %q, want %q", p.Name, p.Source, want)
		}
		manifest := filepath.ToSlash(filepath.Join("plugins", p.Name, ".claude-plugin", "plugin.json"))
		var pj struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := readJSON(filepath.Join(root, manifest), &pj); err != nil {
			bad("%v", err)
			continue
		}
		if pj.Name != p.Name {
			bad("%s: name is %q, want %q", manifest, pj.Name, p.Name)
		}
		if pj.Version == "" {
			bad("%s: no version", manifest)
		} else {
			versions[pj.Version] = append(versions[pj.Version], p.Name)
		}
	}
	// Every tag ships all the plugins, so they share its version.
	if len(versions) > 1 {
		var vs []string
		for v, names := range versions {
			vs = append(vs, fmt.Sprintf("%s %s", strings.Join(names, ", "), v))
		}
		sort.Strings(vs)
		bad("plugin versions differ (%s): set every plugin.json to the release version", strings.Join(vs, "; "))
	}

	jobs := map[string]string{}
	registered := map[string]bool{}
	for _, e := range reg.Skills {
		if e.Name == "" {
			bad("registry entry with no name")
			continue
		}
		dir := "skills/" + e.Name
		if registered[dir] {
			bad("%s: listed twice", e.Name)
		}
		registered[dir] = true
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
	}

	dirs, _ := filepath.Glob(filepath.Join(root, "skills", "*"))
	for _, d := range dirs {
		rel, _ := filepath.Rel(root, d)
		if rel = filepath.ToSlash(rel); !registered[rel] {
			bad("%s has no registry entry", rel)
		}
	}

	checkNotice(root, reg, bad)

	roles := decodeRoles(reg)
	errs = append(errs, checkDelivery(root, roles)...)
	checkPlugins(root, mkt, roles, bad)
	switch {
	case reg.Schema == nil:
		bad("registry.json: no schema; set \"schema\": 1")
	case !knownSchemas[*reg.Schema]:
		bad("registry.json: schema %d is not a known value", *reg.Schema)
	}
	switch {
	case reg.Contract == nil:
		bad("registry.json: no contract; set \"contract\": 1")
	case !knownContracts[*reg.Contract]:
		bad("registry.json: contract %d is not a version this checker knows", *reg.Contract)
	}
	if err := checkDuplicateKeys(filepath.Join(root, "registry.json")); err != nil {
		bad("%v", err)
	}
	checkSkillKeys(filepath.Join(root, "registry.json"), bad)
	roles = checkRoles(root, reg, bad)
	before := len(errs)
	checkGraph(root, reg, roles, bad)
	checkContract(root, reg, roles, len(errs) == before, bad)
	checkSkillText(root, reg, bad)

	errs = append(errs, checkVoiceRules(root)...)
	errs = append(errs, checkPluginText(root, mkt)...)
	errs = append(errs, checkLinks(root)...)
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

// checkRoles wants every role's skills and entries registered and in the
// role, every shipped skill in some role, and every ../ reference in a role's
// skills to stay inside it, so a skill set built from one role is complete.
// It returns the decoded roles.
func checkRoles(root string, reg registry, bad func(string, ...any)) map[string]*role {
	var roles map[string]*role
	if len(reg.Roles) > 0 {
		dec := json.NewDecoder(bytes.NewReader(reg.Roles))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&roles); err != nil {
			bad("registry.json: roles: %v", err)
			return nil
		}
	}
	if len(roles) == 0 {
		bad("registry.json: no roles")
	}
	// A skill in several roles is walked once per role. Report each problem once.
	seen := map[string]bool{}
	outer := bad
	bad = func(format string, a ...any) {
		if msg := fmt.Sprintf(format, a...); !seen[msg] {
			seen[msg] = true
			outer("%s", msg)
		}
	}
	byName := map[string]entry{}
	for _, e := range reg.Skills {
		if _, ok := byName[e.Name]; ok && e.Name != "" {
			bad("%s: name is in two registry entries", e.Name)
		}
		byName[e.Name] = e
	}
	names := make([]string, 0, len(roles))
	for name := range roles {
		names = append(names, name)
	}
	sort.Strings(names)
	folded := map[string]string{}
	inSomeRole := map[string]bool{}
	for _, name := range names {
		if other, ok := folded[strings.ToLower(name)]; ok {
			bad("roles %s and %s differ only by case", other, name)
		}
		folded[strings.ToLower(name)] = name
		r := roles[name]
		if r == nil || len(r.Skills) == 0 {
			bad("role %s: no skills", name)
			continue
		}
		in := map[string]bool{}
		for _, s := range r.Skills {
			if in[s] {
				bad("role %s: skill %s listed twice", name, s)
			}
			in[s] = true
			inSomeRole[s] = true
			if e, ok := byName[s]; !ok {
				bad("role %s: skill %s is not in the registry", name, s)
			} else if e.Unshipped {
				bad("role %s: skill %s is marked unshipped", name, s)
			}
		}
		for _, s := range r.Skills {
			if e, ok := byName[s]; ok {
				if e.WritesProse && !in["write-like-me"] {
					bad("role %s: %s writes prose but the role lacks write-like-me", name, s)
				}
				checkSiblingRefs(root, name, e, in, byName, bad)
			}
		}
	}
	for _, e := range reg.Skills {
		if !e.Unshipped && !inSomeRole[e.Name] {
			bad("%s: in no role; add it to one or mark it unshipped", e.Name)
		}
	}
	return roles
}

// checkSiblingRefs wants every relative path in skill e that names a
// registered skill to name one in the same role, and no path to leave the
// skills dir.
func checkSiblingRefs(root, roleName string, e entry, in map[string]bool, byName map[string]entry, bad func(string, ...any)) {
	skills := filepath.Join(root, "skills")
	_ = filepath.WalkDir(filepath.Join(skills, e.Name), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			bad("%s: %v", e.Name, err)
			return nil
		}
		if d.IsDir() {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			bad("%s: %v", e.Name, err)
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		relDir, _ := filepath.Rel(skills, filepath.Dir(path))
		for i, line := range strings.Split(string(body), "\n") {
			for _, m := range siblingRefRe.FindAllStringSubmatch(line, -1) {
				ref := trimSentenceEnd(m[1])
				// A placeholder, or the expression before a bare /, stands for
				// the skill's own dir, wherever the file that names it sits.
				from, rest := relDir, ref
				if p := placeholderRe.FindString(ref); p != "" {
					from, rest = e.Name, ref[len(p):]
				}
				target, _, _ := strings.Cut(filepath.ToSlash(filepath.Join(from, rest)), "/")
				switch {
				case target == "..":
					bad("%s:%d: %s escapes the skills dir", rel, i+1, ref)
				case !registered(byName, target):
					// Not a skill, such as ../upstream-repo for a checkout
					// beside the repo. Only skill refs must stay in the role.
				case !in[target]:
					bad("%s:%d: %s points at skill %s, which is not in role %s", rel, i+1, ref, target, roleName)
				}
			}
		}
		return nil
	})
}

// trimSentenceEnd drops one trailing punctuation mark, as in "see ../x/SKILL.md.",
// but keeps a path that ends in "..", like "cd ../..".
func trimSentenceEnd(ref string) string {
	if ref == ".." || strings.HasSuffix(ref, "/..") {
		return ref
	}
	if n := len(ref); n > 0 && strings.ContainsRune(".,:;!?", rune(ref[n-1])) {
		return ref[:n-1]
	}
	return ref
}

func registered(byName map[string]entry, name string) bool {
	_, ok := byName[name]
	return ok
}

// checkSkillKeys reports a skill entry key the checker doesn't know, such as
// a misspelled "next", which plain json.Unmarshal drops without a word.
func checkSkillKeys(path string, bad func(string, ...any)) {
	var raw struct {
		Skills []json.RawMessage `json:"skills"`
	}
	if err := readJSON(path, &raw); err != nil {
		return // Check already reported it.
	}
	for i, s := range raw.Skills {
		var e entry
		dec := json.NewDecoder(bytes.NewReader(s))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil {
			bad("registry.json: skills[%d]: %v", i, err)
		}
	}
}

// checkDuplicateKeys reports the first object key that appears twice in one
// JSON object in the file at path. encoding/json keeps the last one silently.
func checkDuplicateKeys(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	type frame struct {
		object bool
		// fold is set for objects decoded into structs, where encoding/json
		// matches keys case-insensitively. The roles map keeps keys as is.
		fold bool
		keys []string
		key  bool   // the next token in this object is a key
		last string // the last key read, which names the next value
	}
	var stack []*frame
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if k, ok := tok.(string); ok && top != nil && top.object && top.key {
			for _, prev := range top.keys {
				if prev == k {
					return fmt.Errorf("%s: duplicate key %q", filepath.Base(path), k)
				}
				if top.fold && strings.EqualFold(prev, k) {
					return fmt.Errorf("%s: keys %q and %q match case-insensitively, and encoding/json reads them as one", filepath.Base(path), prev, k)
				}
			}
			top.keys = append(top.keys, k)
			top.key, top.last = false, k
			continue
		}
		switch tok {
		case json.Delim('{'):
			// Only one object decodes into a map: the one under the top-level
			// roles key (depth 1). encoding/json matches the name roles
			// case-insensitively.
			isMap := top != nil && top.object && len(stack) == 1 && strings.EqualFold(top.last, "roles")
			stack = append(stack, &frame{object: true, fold: !isMap, key: true})
			continue
		case json.Delim('['):
			stack = append(stack, &frame{})
			continue
		case json.Delim('}'), json.Delim(']'):
			stack = stack[:len(stack)-1]
		}
		// A value ended: the parent object expects a key next.
		if len(stack) > 0 && stack[len(stack)-1].object {
			stack[len(stack)-1].key = true
		}
	}
}

// checkVoiceInvocation wants the skill's SKILL.md, or a .md file it names
// inside skills/, to invoke write-like-me by bare name.
func checkVoiceInvocation(root, dir string, e entry, bad func(string, ...any)) {
	skills := filepath.Join(root, "skills") + string(filepath.Separator)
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
	bad("%s: writes prose but never invokes write-like-me by bare name in SKILL.md or a reference it loads", e.Name)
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
	base := filepath.Join(root, "skills")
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
		if d.IsDir() {
			if len(parts) == 1 && parts[0] == "write-like-me" {
				return filepath.SkipDir
			}
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		profileBuilder := parts[0] == "build-write-like-me"
		for i, line := range strings.Split(string(body), "\n") {
			if voiceRulesRe.MatchString(line) || (!profileBuilder && voiceProfileRe.MatchString(line)) {
				errs = append(errs, fmt.Errorf("skills/%s:%d: invoke write-like-me instead of referencing its rules or profile files directly", filepath.ToSlash(rel), i+1))
			}
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return errs
}

// checkPluginText rejects personal hidden home dirs like ~/.relay in skill and
// plugin files, since shared skills take such locations from an env var with an XDG
// default. It also rejects plugin-qualified skill names like
// factory-reviewer:write-like-me, since a skill may load from any plugin dir.
func checkPluginText(root string, mkt marketplace) []error {
	var errs []error
	var names []string
	for _, p := range mkt.Plugins {
		names = append(names, regexp.QuoteMeta(p.Name))
	}
	var qualifiedRe *regexp.Regexp
	if len(names) > 0 {
		qualifiedRe = regexp.MustCompile(`\b(?:` + strings.Join(names, "|") + `):([\w-]+)`)
	}
	walk := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if !d.Type().IsRegular() {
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
			if qualifiedRe == nil {
				continue
			}
			for _, m := range qualifiedRe.FindAllStringSubmatch(line, -1) {
				errs = append(errs, fmt.Errorf("%s:%d: plugin-qualified skill name %q; use the bare name %q", filepath.ToSlash(rel), i+1, m[0], m[1]))
			}
		}
		return nil
	}
	for _, dir := range []string{"skills", "plugins"} {
		if err := filepath.WalkDir(filepath.Join(root, dir), walk); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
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
	if strings.TrimRight(lines[0], "\r") != "---" {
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

// decodeRoles reads the registry's roles without reporting anything, since
// checkRoles reports their problems. A registry whose roles don't decode has
// none here.
func decodeRoles(reg registry) map[string]*role {
	var roles map[string]*role
	_ = json.Unmarshal(reg.Roles, &roles)
	return roles
}

// checkDelivery wants no skill in a delivery role to push, open a worktree
// or call gh pr, api or repo. A skill in several such roles is walked once,
// under the first role that carries it.
func checkDelivery(root string, roles map[string]*role) []error {
	var errs []error
	seen := map[string]bool{}
	for _, roleName := range deliveryRoles {
		r := roles[roleName]
		if r == nil {
			continue
		}
		for _, skill := range r.Skills {
			if seen[skill] || !market.ValidName(skill) {
				continue
			}
			seen[skill] = true
			errs = append(errs, checkSkillDelivery(root, roleName, skill)...)
		}
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errs
}

func checkSkillDelivery(root, roleName, skill string) []error {
	var errs []error
	base := filepath.Join(root, "skills", skill)
	if _, err := os.Lstat(base); os.IsNotExist(err) {
		return nil // Check already reported the missing SKILL.md.
	}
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
				errs = append(errs, fmt.Errorf("%s:%d: %s role skills must not deliver (%q)", filepath.ToSlash(rel), start+1, roleName, m))
			}
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	return errs
}

// checkPlugins wants every marketplace plugin to carry a role, and its
// plugins/<plugin>/skills to hold exactly that role's links.
func checkPlugins(root string, mkt marketplace, roles map[string]*role, bad func(string, ...any)) {
	skills := map[string][]string{}
	for name, r := range roles {
		if r != nil {
			skills[name] = r.Skills
		}
	}
	for _, p := range mkt.Plugins {
		if _, ok := market.Roles[p.Name]; !ok {
			bad("marketplace plugin %s carries no role", p.Name)
		}
	}
	want, err := market.Want(skills)
	if err != nil {
		bad("%v", err)
		return
	}
	for _, err := range market.Check(root, want) {
		bad("%v", err)
	}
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
