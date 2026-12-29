// Package result is the eval result file that tools/eval writes and
// tools/release reads.
package result

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Result is one eval run, saved as evals/results/<label>.json. Pack is the
// hash of the dev role's skill set the run loaded (see SkillSetAt), which is
// what a release matches it on. Results from before that hash carry the git
// tree of plugins/factory-worker instead, and Pack.Matches takes both.
type Result struct {
	Version string            `json:"version"`
	Commit  string            `json:"commit"`
	Pack    string            `json:"pack"`
	Date    string            `json:"date"` // RFC 3339, UTC
	Tasks   []string          `json:"tasks"`
	Defs    map[string]Def    `json:"defs"`              // what each task was when it ran
	Partial bool              `json:"partial,omitempty"` // ran only some of the tasks, so no release counts it
	Harness map[string]*Score `json:"harness"`
}

// Def is the git hashes of one task as it ran: its evals/tasks/<id> tree
// (the brief and checks) and its fixture bundle's blob. A task edited in
// place keeps its id but gets a new Def, so old results stop matching it.
type Def struct {
	Task    string `json:"task"`
	Fixture string `json:"fixture"`
}

// SameDefs says whether a and b are the same tasks, each as it was.
func SameDefs(a, b map[string]Def) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for id, d := range a {
		if e, ok := b[id]; !ok || e != d {
			return false
		}
	}
	return true
}

// DefsAt reads the Def of every task in ref's tree of the repo at dir.
func DefsAt(dir, ref string) (map[string]Def, error) {
	out, err := git(dir, "ls-tree", ref, "evals/tasks/")
	if err != nil {
		return nil, err
	}
	defs := map[string]Def{}
	for _, l := range strings.Split(out, "\n") {
		meta, path, ok := strings.Cut(l, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 || f[1] != "tree" {
			continue
		}
		b, err := git(dir, "show", ref+":"+path+"/task.json")
		if err != nil {
			return nil, err
		}
		var t struct {
			Fixture string `json:"fixture"`
		}
		if err := json.Unmarshal([]byte(b), &t); err != nil {
			return nil, fmt.Errorf("%s:%s/task.json: %w", ref, path, err)
		}
		d := Def{Task: f[2]}
		if t.Fixture != "" {
			if d.Fixture, err = git(dir, "rev-parse", ref+":"+t.Fixture); err != nil {
				return nil, err
			}
		}
		defs[filepath.Base(path)] = d
	}
	return defs, nil
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// SameTasks says whether a and b name the same tasks, in any order.
func SameTasks(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// Eligible says why no release may count r, or nil when one may.
func (r *Result) Eligible() error {
	if r.Partial {
		return fmt.Errorf("%s is a partial run of only some of the tasks", r.Version)
	}
	var broken []string
	for _, name := range sortedNames(r.Harness) {
		for _, t := range r.Harness[name].Infra {
			broken = append(broken, name+" "+t)
		}
	}
	if len(broken) > 0 {
		return fmt.Errorf("%s had infrastructure failures (%s), so it measured the setup and not the skills", r.Version, strings.Join(broken, ", "))
	}
	return nil
}

func sortedNames(m map[string]*Score) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Score is how one harness did on the tasks. The ratios are nil when there
// is nothing to divide by.
type Score struct {
	Tasks       int      `json:"tasks"`
	Lanes       int      `json:"lanes"`
	Checked     int      `json:"checked"`      // lanes whose checks ran
	FirstPasses int      `json:"first_passes"` // of those, lanes that passed the first time
	Blocking    int      `json:"blocking"`     // blocking review findings
	Questions   int      `json:"questions"`
	Rulings     int      `json:"rulings"`
	Failed      []string `json:"failed"`              // tasks whose lane didn't finish done on any run
	Infra       []string `json:"infra,omitempty"`     // tasks that never got a fair run: setup, the supervisor or ak broke
	NoReview    bool     `json:"no_review,omitempty"` // submitted without a review, so blocking is always 0
	// Runs is every run of each task that ran more than once, in order:
	// "passed" or why it failed. A task in Runs but not in Failed flickered:
	// it failed and then passed on a rerun.
	Runs map[string][]string `json:"runs,omitempty"`
	// Gates is the kernel questions each task's last run answered for the
	// user, as "question <id>: <answer>": deliver anyway, ship anyway or
	// deliver without checks.
	Gates map[string][]string `json:"gates,omitempty"`

	FirstPass        *float64 `json:"first_pass"`
	BlockingPerLane  *float64 `json:"blocking_per_lane"`
	QuestionsPerLane *float64 `json:"questions_per_lane"`
	Date             string   `json:"date,omitempty"` // when this harness ran, if not the result's date
}

// Fill works out the ratios from the counts.
func (s *Score) Fill() {
	s.FirstPass = per(s.FirstPasses, s.Checked)
	s.BlockingPerLane = per(s.Blocking, s.Lanes)
	s.QuestionsPerLane = per(s.Questions, s.Lanes)
	if s.Failed == nil {
		s.Failed = []string{}
	}
	sort.Strings(s.Failed)
	sort.Strings(s.Infra)
}

func per(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	f := float64(n) / float64(d)
	return &f
}

// Load reads one result file.
func Load(path string) (*Result, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, b)
}

// Parse reads one result from b, naming it name in errors.
func Parse(path string, b []byte) (*Result, error) {
	var r Result
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if r.Pack == "" || len(r.Harness) == 0 {
		return nil, fmt.Errorf("%s: not an eval result (no pack or no harness)", path)
	}
	for name, s := range r.Harness {
		if s == nil {
			return nil, fmt.Errorf("%s: harness %s has no score", path, name)
		}
		if s.Date == "" {
			s.Date = r.Date
		}
	}
	return &r, nil
}

// LoadDir reads every *.json in dir.
func LoadDir(dir string) ([]*Result, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var out []*Result
	for _, p := range paths {
		r, err := Load(p)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// ForPack merges the complete runs of the tasks in defs on pack into one,
// taking the newest run of each harness. Runs that aren't Eligible and runs
// of other tasks, or of these tasks as they were before an edit, don't
// count. It returns nil when none fits.
func ForPack(rs []*Result, pack Pack, defs map[string]Def) *Result {
	var out *Result
	for _, r := range rs {
		if !pack.Matches(r.Pack) || r.Eligible() != nil || !SameDefs(r.Defs, defs) {
			continue
		}
		if out == nil {
			out = &Result{Version: r.Version, Commit: r.Commit, Pack: r.Pack, Date: r.Date, Tasks: r.Tasks, Defs: r.Defs,
				Harness: map[string]*Score{}}
		}
		for name, s := range r.Harness {
			if old := out.Harness[name]; old == nil || s.Date > old.Date {
				out.Harness[name] = s
			}
		}
		if r.Date > out.Date {
			out.Version, out.Commit, out.Pack, out.Date, out.Tasks = r.Version, r.Commit, r.Pack, r.Date, r.Tasks
		}
	}
	return out
}

// CheckWrite says whether Write may save r at path: a run no release may
// count never replaces one it may.
func CheckWrite(path string, r *Result) error {
	old, err := Load(path)
	if err != nil {
		return nil
	}
	if why := r.Eligible(); why != nil && old.Eligible() == nil {
		return fmt.Errorf("%s holds a run a release can count, and this one can't (%v): write it somewhere else", path, why)
	}
	return nil
}

// Write saves r at path, keeping the other harnesses of a result already
// there for the same pack and the same tasks, each as it was. It refuses what CheckWrite refuses.
func Write(path string, r *Result) error {
	if err := CheckWrite(path, r); err != nil {
		return err
	}
	if old, err := Load(path); err == nil && old.Pack == r.Pack && old.Partial == r.Partial && SameDefs(old.Defs, r.Defs) {
		for name, s := range old.Harness {
			if r.Harness[name] == nil && len(s.Infra) == 0 {
				r.Harness[name] = s
			}
		}
	}
	for _, s := range r.Harness {
		if s.Date == r.Date {
			s.Date = ""
		}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
