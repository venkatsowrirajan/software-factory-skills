// Command release tags a new version of the skills pack, but only when the
// eval result for HEAD is no worse than the last tag's.
//
//	go run ./tools/release -tag v0.2.0
//
// It wants a clean worktree, a new vX.Y.Z tag, every plugin.json at version
// X.Y.Z, skillcheck passing, and a committed result in evals/results for
// the pack at HEAD, made by tools/eval locally or downloaded from the eval
// workflow. It compares that against the result for the latest v* tag's
// pack and tags HEAD only when no task that finished there failed every run
// at HEAD and no metric got worse by more than its tolerance: one lane's
// worth, or for blocking findings a band sized from their run-to-run noise.
//
//	go run ./tools/release -plugins
//
// writes the marketplace plugins' skill links from registry.json's roles
// instead, and tags nothing.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/market"
	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/result"
)

type config struct {
	Dir        string // the skills repo
	Tag        string
	Results    string // relative to Dir
	NoBaseline bool
	Push       bool
	Remote     string
	Skillcheck bool
	Out        io.Writer
}

var tagRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

func main() {
	c := config{Out: os.Stdout, Skillcheck: true}
	flag.StringVar(&c.Dir, "C", ".", "the skills repo")
	flag.StringVar(&c.Tag, "tag", "", "the version to tag, vX.Y.Z")
	flag.StringVar(&c.Results, "results", "evals/results", "where the eval results are")
	flag.BoolVar(&c.NoBaseline, "no-baseline", false, "tag even though the last tag has no eval result")
	flag.BoolVar(&c.Push, "push", true, "push the tag")
	flag.StringVar(&c.Remote, "remote", "origin", "where to push the tag")
	showPack := flag.Bool("pack", false, "print the pack key HEAD's eval results carry, and tag nothing")
	plugins := flag.Bool("plugins", false, "write plugins/*/skills links from registry.json's roles, and tag nothing")
	flag.Parse()
	if *plugins {
		if err := writePlugins(c.Dir); err != nil {
			fmt.Fprintln(os.Stderr, "release:", err)
			os.Exit(1)
		}
		return
	}
	if *showPack {
		p, err := result.PackAt(c.Dir, "HEAD")
		if err != nil {
			fmt.Fprintln(os.Stderr, "release:", err)
			os.Exit(1)
		}
		fmt.Println(p)
		return
	}
	if err := release(c); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

// writePlugins writes the marketplace plugins for the repo at dir.
func writePlugins(dir string) error {
	roles, err := market.ReadRoles(dir)
	if err != nil {
		return err
	}
	want, err := market.Want(roles)
	if err != nil {
		return err
	}
	return market.Write(dir, want)
}

func release(c config) error {
	if !tagRe.MatchString(c.Tag) {
		return fmt.Errorf("-tag %q: want vX.Y.Z", c.Tag)
	}
	prev, err := latestTag(c.Dir, c.Remote, c.Tag)
	if err != nil {
		return err
	}
	if st, err := git(c.Dir, "status", "--porcelain"); err != nil {
		return err
	} else if st != "" {
		return errors.New("the worktree has changes, commit them (and the eval result) first")
	}
	if err := checkVersions(c.Dir, strings.TrimPrefix(c.Tag, "v")); err != nil {
		return err
	}
	if c.Skillcheck {
		cmd := exec.Command("go", "run", "./tools/skillcheck")
		cmd.Dir, cmd.Stdout, cmd.Stderr = c.Dir, c.Out, c.Out
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("skillcheck: %w", err)
		}
	}
	pack, err := result.PackAt(c.Dir, "HEAD")
	if err != nil {
		return err
	}
	headTasks, err := result.DefsAt(c.Dir, "HEAD")
	if err != nil {
		return err
	}
	results, err := resultsAt(c.Dir, "HEAD", c.Results)
	if err != nil {
		return err
	}
	head := result.ForPack(results, pack, headTasks)
	if head == nil {
		for _, r := range results {
			if why := r.Eligible(); pack.Matches(r.Pack) && !r.Partial && why != nil && result.SameDefs(r.Defs, headTasks) {
				return fmt.Errorf("no eval result a release can count for HEAD's pack %s: %v. Run the eval again", short(pack), why)
			}
		}
		return fmt.Errorf("no complete eval result in %s for HEAD's pack %s and its %d tasks as they are now: run go run ./tools/eval with no -only, or download the eval workflow's result, and commit it", c.Results, short(pack), len(headTasks))
	}

	var base *result.Result
	compare := true
	if prev != "" {
		basePack, err := result.PackAt(c.Dir, prev)
		if err != nil {
			return err
		}
		// The baseline is what the tag shipped with, from its own tree, so a
		// later commit can't swap it out.
		tagResults, err := resultsAt(c.Dir, prev, c.Results)
		if err != nil {
			return err
		}
		baseTasks, err := result.DefsAt(c.Dir, prev)
		if err != nil {
			return err
		}
		base = result.ForPack(tagResults, basePack, baseTasks)
		switch {
		case c.NoBaseline:
			fmt.Fprintf(c.Out, "-no-baseline: tagging without comparing with %s\n", prev)
			base, compare = nil, false
		case len(tagResults) == 0:
			return fmt.Errorf("%s predates the evals (no %s in its tree): pass -no-baseline to tag the first release that has them", prev, c.Results)
		case basePack.Same(pack):
			fmt.Fprintf(c.Out, "same pack as %s, the worker skills didn't change, so there is nothing to compare\n", prev)
			base, compare = nil, false
		case !result.SameDefs(baseTasks, headTasks):
			return fmt.Errorf("the eval tasks changed since %s (added, removed, or a brief, check or fixture edited), so its result doesn't compare with HEAD's: pass -no-baseline to tag anyway", prev)
		case base == nil:
			return fmt.Errorf("%s has no complete eval result for its pack %s in its tree, so there is nothing to compare with: pass -no-baseline to tag anyway", prev, short(basePack))
		default:
			fmt.Fprintf(c.Out, "comparing %s (%s) with HEAD (%s)\n", prev, base.Version, head.Version)
		}
	}
	var report, regressions []string
	if compare {
		report, regressions, err = Compare(base, head)
	}
	for _, l := range report {
		fmt.Fprintln(c.Out, " ", l)
	}
	if err != nil {
		return err
	}
	if len(regressions) > 0 {
		for _, r := range regressions {
			fmt.Fprintln(c.Out, "regression:", r)
		}
		noun := "regressions"
		if len(regressions) == 1 {
			noun = "regression"
		}
		return fmt.Errorf("%d %s, not tagging %s", len(regressions), noun, c.Tag)
	}

	msg := c.Tag + "\n\neval " + head.Version + "\n" + strings.Join(report, "\n") + "\n"
	if _, err := git(c.Dir, "tag", "-a", c.Tag, "-m", msg); err != nil {
		return err
	}
	fmt.Fprintln(c.Out, "tagged", c.Tag)
	if c.Push {
		if _, err := git(c.Dir, "push", c.Remote, "refs/tags/"+c.Tag); err != nil {
			return fmt.Errorf("tagged %s but the push failed: %w", c.Tag, err)
		}
		fmt.Fprintln(c.Out, "pushed", c.Tag, "to", c.Remote)
	}
	return nil
}

// checkVersions wants every plugin's manifest to carry the version being
// tagged. Claude Code updates an installed plugin only when that version
// changes, so a tag without the bump never reaches installs.
func checkVersions(dir, want string) error {
	manifests, err := filepath.Glob(filepath.Join(dir, "plugins", "*", ".claude-plugin", "plugin.json"))
	if err != nil {
		return err
	}
	var wrong []string
	for _, m := range manifests {
		b, err := os.ReadFile(m)
		if err != nil {
			return err
		}
		var pj struct {
			Version string `json:"version"`
		}
		rel, _ := filepath.Rel(dir, m)
		if err := json.Unmarshal(b, &pj); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if pj.Version != want {
			wrong = append(wrong, fmt.Sprintf("%s has %q", filepath.ToSlash(rel), pj.Version))
		}
	}
	if len(wrong) > 0 {
		return fmt.Errorf("plugin versions must be %s to tag v%s, so installs pick up the release: %s. Bump them in a commit first", want, want, strings.Join(wrong, ", "))
	}
	return nil
}

// short is the first 12 characters of the key p's results carry.
func short(p result.Pack) string {
	return p.String()[:12]
}

// resultsAt reads the results committed under dir in ref's tree.
func resultsAt(repo, ref, dir string) ([]*result.Result, error) {
	out, err := git(repo, "ls-tree", "--name-only", ref, strings.TrimSuffix(dir, "/")+"/")
	if err != nil {
		return nil, err
	}
	var rs []*result.Result
	for _, p := range strings.Fields(out) {
		if !strings.HasSuffix(p, ".json") {
			continue
		}
		b, err := git(repo, "show", ref+":"+p)
		if err != nil {
			return nil, err
		}
		r, err := result.Parse(ref+":"+p, []byte(b))
		if err != nil {
			return nil, err
		}
		rs = append(rs, r)
	}
	return rs, nil
}

// latestTag is the highest vX.Y.Z tag, or "" when there is none. It goes
// by the remote's tags and fails closed: when the remote can't be listed,
// when its latest tag is missing here or points elsewhere, or when a higher
// tag exists only here. It also checks that tag is new and comes after it.
func latestTag(dir, remote, tag string) (string, error) {
	out, err := git(dir, "ls-remote", "--tags", remote)
	if err != nil {
		return "", fmt.Errorf("can't list the tags on %s, so the last release is unknown: %w", remote, err)
	}
	remoteTags := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) == 2 && strings.HasPrefix(f[1], "refs/tags/") && !strings.HasSuffix(f[1], "^{}") {
			remoteTags[strings.TrimPrefix(f[1], "refs/tags/")] = f[0]
		}
	}
	out, err = git(dir, "tag", "-l", "v*")
	if err != nil {
		return "", err
	}
	localTags := map[string]bool{}
	for _, t := range strings.Fields(out) {
		localTags[t] = true
	}
	if remoteTags[tag] != "" || localTags[tag] {
		return "", fmt.Errorf("tag %s already exists", tag)
	}
	latest := ""
	for t := range remoteTags {
		if tagRe.MatchString(t) && (latest == "" || newer(t, latest)) {
			latest = t
		}
	}
	for t := range localTags {
		if tagRe.MatchString(t) && remoteTags[t] == "" && (latest == "" || newer(t, latest)) {
			return "", fmt.Errorf("tag %s is local only and newer than %s's latest: push it or delete it first", t, remote)
		}
	}
	if latest == "" {
		return "", nil
	}
	if !localTags[latest] {
		return "", fmt.Errorf("%s's latest tag %s isn't here: fetch tags (git fetch --tags %s) first", remote, latest, remote)
	}
	if here, err := git(dir, "rev-parse", "refs/tags/"+latest); err != nil {
		return "", err
	} else if here != remoteTags[latest] {
		return "", fmt.Errorf("tag %s here differs from %s's: fetch it (git fetch --tags --force %s) first", latest, remote, remote)
	}
	if !newer(tag, latest) {
		return "", fmt.Errorf("-tag %s must come after the latest tag %s", tag, latest)
	}
	return latest, nil
}

// newer says whether vX.Y.Z tag a comes after b.
func newer(a, b string) bool {
	pa, pb := version(a), version(b)
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func version(t string) [3]int {
	var v [3]int
	fmt.Sscanf(t, "v%d.%d.%d", &v[0], &v[1], &v[2])
	return v
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
