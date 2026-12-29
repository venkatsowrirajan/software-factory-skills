package result

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// Pack names the worker skills a run loaded, in the two ways a result may
// be keyed on.
type Pack struct {
	// Skills is SkillSetAt's hash of the dev role's skills. Results key on
	// it from now on. It's empty at a ref whose registry has no dev role.
	Skills string
	// Tree is the git tree of plugins/factory-worker, which results keyed
	// on before the skill set hash. It's empty once the skills leave that
	// dir.
	Tree string
}

// String is the key a new result records: the skill set hash, or the
// worker tree at a ref that predates the dev role.
func (p Pack) String() string {
	if p.Skills != "" {
		return p.Skills
	}
	return p.Tree
}

// Matches says whether a result keyed on key ran this pack.
func (p Pack) Matches(key string) bool {
	return key != "" && (key == p.Skills || key == p.Tree)
}

// Same says whether p and q are the same worker skills. It compares the
// skill set hashes when both refs have one, since the worker tree also
// changes with a plugin version bump or a move to the flat layout.
func (p Pack) Same(q Pack) bool {
	if p.Skills != "" && q.Skills != "" {
		return p.Skills == q.Skills
	}
	return p.Tree != "" && p.Tree == q.Tree
}

var errNoDevRole = errors.New("registry.json has no dev role")

// PackAt reads the Pack at ref of the repo at dir. It fails when the dev
// role names a skill that isn't there, or when ref has neither a dev role
// nor a plugins/factory-worker tree.
func PackAt(dir, ref string) (Pack, error) {
	var p Pack
	s, err := SkillSetAt(dir, ref)
	if err != nil && !errors.Is(err, errNoDevRole) {
		return p, err
	}
	p.Skills = s
	if has(dir, ref, "plugins/factory-worker") {
		if p.Tree, err = git(dir, "rev-parse", ref+":plugins/factory-worker"); err != nil {
			return p, err
		}
	}
	if p.Skills == "" && p.Tree == "" {
		return p, fmt.Errorf("%s has no dev role in registry.json and no plugins/factory-worker, so it has no worker pack", ref)
	}
	return p, nil
}

// SkillSetAt hashes the dev role's skills at ref: the sha256 of one
// "<name> <tree>" line per skill, sorted by name, where tree is the git
// tree of the skill's dir. A skill's dir is plugins/<plugin>/skills/<name>
// when its registry entry names a plugin that has it, else skills/<name>,
// the same way agent-kernel finds a role's skills. So moving the skill
// dirs from one layout to the other keeps the hash, and so does any
// change outside them.
func SkillSetAt(dir, ref string) (string, error) {
	if !has(dir, ref, "registry.json") {
		return "", fmt.Errorf("%s: %w", ref, errNoDevRole)
	}
	b, err := git(dir, "show", ref+":registry.json")
	if err != nil {
		return "", err
	}
	var reg struct {
		Skills []struct {
			Name   string `json:"name"`
			Plugin string `json:"plugin"`
		} `json:"skills"`
		Roles map[string]struct {
			Skills []string `json:"skills"`
		} `json:"roles"`
	}
	if err := json.Unmarshal([]byte(b), &reg); err != nil {
		return "", fmt.Errorf("%s:registry.json: %w", ref, err)
	}
	dev, ok := reg.Roles["dev"]
	if !ok || len(dev.Skills) == 0 {
		return "", fmt.Errorf("%s: %w", ref, errNoDevRole)
	}
	plugin := map[string]string{}
	for _, s := range reg.Skills {
		plugin[s.Name] = s.Plugin
	}
	names := append([]string(nil), dev.Skills...)
	sort.Strings(names)
	var lines strings.Builder
	for i, name := range names {
		if i > 0 && name == names[i-1] {
			continue
		}
		path := "skills/" + name
		if p := plugin[name]; p != "" && has(dir, ref, "plugins/"+p+"/skills/"+name) {
			path = "plugins/" + p + "/skills/" + name
		}
		if !has(dir, ref, path) {
			return "", fmt.Errorf("%s: the dev role's skill %s isn't in the tree", ref, name)
		}
		tree, err := git(dir, "rev-parse", ref+":"+path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&lines, "%s %s\n", name, tree)
	}
	sum := sha256.Sum256([]byte(lines.String()))
	return hex.EncodeToString(sum[:]), nil
}

// has says whether path is in ref's tree.
func has(dir, ref, path string) bool {
	cmd := exec.Command("git", "cat-file", "-e", ref+":"+path)
	cmd.Dir = dir
	return cmd.Run() == nil
}
