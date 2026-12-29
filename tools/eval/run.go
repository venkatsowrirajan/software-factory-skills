package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/result"
)

// answer is what the runner tells a worker that asks a question. Evals have
// no human, so a call the brief left open should end as a ruling.
const answer = "Decide yourself and record a ruling."

// gateAnswers are the runner's answers to the kernel's own questions, which
// refuse free text. ak status marks such a question with Asker "kernel" and
// lists the answers it takes in Options, so the runner picks whichever of
// these the question offers: past the diff size limit, past the review round
// limit, or with no checks to run.
var gateAnswers = []string{"deliver anyway", "ship anyway", "deliver without checks"}

// answerTries is how many times a question's answer may fail before the
// runner gives up on the lane, so an answer ak refuses isn't sent again
// until the task times out.
const answerTries = 5

// runsPerTask is how many times a task runs before it counts as failed.
const runsPerTask = 3

// harnessArg is ak submit's -harness for each harness the runner takes.
var harnessArg = map[string]string{"copilot": "copilot", "claude": "claude-code"}

// Config is one eval run.
type Config struct {
	Pack      string   // a checkout of the skills repo; its committed HEAD is what runs
	Harnesses []string // copilot, claude
	Only      []string // task ids, or all of them
	AK        string   // the ak binary
	Work      string   // where the throwaway kernel homes go
	Out       string   // the result file (default <pack>/evals/results/<label>.json)
	Label     string   // the result's version (default the commit's first 12 characters)
	Parallel  int      // tasks at once
	Poll      time.Duration
	Minute    time.Duration // how long a task's timeout_min minute is; tests shorten it
	Keep      bool          // keep each task's kernel home and checkout
	NoReview  bool          // submit every task without a review, whatever the task says
	Log       io.Writer

	live *liveSet // the tasks with a supervisor up, for main's fast cleanup
}

// Run gives every task to a worker on each harness, each in a kernel home
// of its own with the pack pinned, and writes the result.
func Run(cfg Config) (*result.Result, error) {
	return RunContext(context.Background(), cfg)
}

// RunContext is Run until ctx ends. Then it cancels each live task's lane,
// stops its supervisor and session server, starts no more tasks and returns
// an error without writing a result.
func RunContext(ctx context.Context, cfg Config) (*result.Result, error) {
	if cfg.Log == nil {
		cfg.Log = io.Discard
	}
	root, err := filepath.Abs(cfg.Pack)
	if err != nil {
		return nil, err
	}
	if out, err := gitOut(root, "status", "--porcelain", "--", "registry.json", "plugins", "skills", "evals/tasks", "evals/fixtures"); err != nil {
		return nil, err
	} else if out != "" {
		return nil, fmt.Errorf("commit or stash these first, since a result is keyed to the committed pack:\n%s", out)
	}
	commit, err := gitOut(root, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	pack, err := result.SkillSetAt(root, "HEAD")
	if err != nil {
		return nil, err
	}
	tasks, err := LoadTasks(root)
	if err != nil {
		return nil, err
	}
	if tasks, err = pick(tasks, cfg.Only); err != nil {
		return nil, err
	}
	for _, h := range cfg.Harnesses {
		if harnessArg[h] == "" {
			return nil, fmt.Errorf("unknown harness %q: want copilot or claude", h)
		}
	}
	if cfg.Label == "" {
		cfg.Label = commit[:12]
	}
	all, err := LoadTasks(root)
	if err != nil {
		return nil, err
	}
	partial := len(tasks) < len(all)
	out := cfg.Out
	if out == "" {
		// A partial run stays out of evals/results, so it can't be
		// committed as the result a release reads.
		out = filepath.Join(root, "evals", "results", cfg.Label+".json")
		if partial {
			out = filepath.Join(cfg.Work, cfg.Label+"-partial.json")
		}
	}
	if cfg.Parallel < 1 {
		cfg.Parallel = 1
	}
	if err := os.MkdirAll(cfg.Work, 0o755); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(cfg.Work, "run-")
	if err != nil {
		return nil, err
	}
	if work, err = filepath.Abs(work); err != nil {
		return nil, err
	}
	if !cfg.Keep {
		defer os.RemoveAll(work)
	}
	// ak skills pin takes a tag, so the runner tags HEAD in a clone of its own
	// and leaves the checkout's tags alone.
	clone, tag := filepath.Join(work, "pack"), "eval-"+commit[:12]
	if _, err := gitOut(work, "clone", "-q", root, clone); err != nil {
		return nil, err
	}
	if _, err := gitOut(clone, "-c", "advice.detachedHead=false", "checkout", "-q", commit); err != nil {
		return nil, err
	}
	if _, err := gitOut(clone, "tag", tag, commit); err != nil {
		return nil, err
	}

	res := &result.Result{Version: cfg.Label, Commit: commit, Pack: pack, Date: time.Now().UTC().Format(time.RFC3339),
		Partial: partial, Harness: map[string]*result.Score{}}
	defs, err := result.DefsAt(root, "HEAD")
	if err != nil {
		return nil, err
	}
	res.Defs = map[string]result.Def{}
	for _, t := range tasks {
		res.Tasks = append(res.Tasks, t.ID)
		res.Defs[t.ID] = defs[t.ID]
	}
	if err := result.CheckWrite(out, res); err != nil {
		return nil, err
	}
	type job struct {
		harness string
		task    Task
	}
	// Every job is queued up front, so a worker that sees the run
	// interrupted only has to stop taking them.
	jobs := make(chan job, len(cfg.Harnesses)*len(tasks))
	for _, h := range cfg.Harnesses {
		for _, t := range tasks {
			jobs <- job{h, t}
		}
	}
	close(jobs)
	var mu sync.Mutex
	outcomes := map[string][]outcome{}
	var wg sync.WaitGroup
	for range cfg.Parallel {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				var o outcome
				var runs []string
				// A failed task runs again, up to runsPerTask in all, so one
				// flicker of the model doesn't count as a failure. A run
				// that broke on infrastructure isn't rerun: no release
				// counts the result anyway.
				for n := 1; n <= runsPerTask; n++ {
					// Once interrupted, no task or rerun starts.
					if ctx.Err() != nil {
						return
					}
					dir := filepath.Join(work, j.harness+"-"+j.task.ID)
					if n > 1 {
						dir += fmt.Sprintf("-run%d", n)
					}
					r := &runner{cfg: cfg, root: root, pack: clone, tag: tag, harness: j.harness, dir: dir}
					o = r.run(ctx, j.task)
					if o.failed == "" {
						runs = append(runs, "passed")
						break
					}
					runs = append(runs, o.failed)
					if o.infra {
						break
					}
					if n < runsPerTask {
						r.say("rerunning, run %d of %d", n+1, runsPerTask)
					}
				}
				if len(runs) > 1 {
					o.runs = runs
				}
				mu.Lock()
				outcomes[j.harness] = append(outcomes[j.harness], o)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, errors.New("interrupted: stopped every live task and wrote no result")
	}
	for _, h := range cfg.Harnesses {
		res.Harness[h] = tally(outcomes[h])
		res.Harness[h].NoReview = cfg.NoReview
	}
	broken := res.Eligible() != nil && !partial
	if broken && cfg.Out == "" {
		// Like a partial run, a broken one stays out of evals/results.
		out = filepath.Join(cfg.Work, cfg.Label+"-infra.json")
	}
	if err := result.Write(out, res); err != nil {
		return nil, err
	}
	if broken {
		return res, fmt.Errorf("%v: wrote %s, which no release will count", res.Eligible(), out)
	}
	return res, nil
}

func pick(tasks []Task, only []string) ([]Task, error) {
	if len(only) == 0 {
		return tasks, nil
	}
	byID := map[string]Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	var out []Task
	seen := map[string]bool{}
	for _, id := range only {
		t, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("no task %q", id)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// outcome is how one task went on its last run: the kernel's scorecard of
// its home, and why it failed, if it did.
type outcome struct {
	task   string
	score  akScore
	failed string
	infra  bool     // failed before the worker got a fair go: setup, the supervisor or ak broke
	runs   []string // every run, when there was more than one: "passed" or why it failed
	gates  []string // the kernel questions the last run answered, as "question <id>: <answer>"
}

// akScore is the part of ak scorecard -json -failures the runner reads.
type akScore struct {
	Rows []struct {
		Lanes     int `json:"lanes"`
		Checked   int `json:"checked"`
		FirstPass int `json:"first_pass"`
		Rulings   int `json:"rulings"`
	} `json:"rows"`
	Failures []struct {
		Blocking  []string `json:"blocking"`
		Questions []string `json:"questions"`
	} `json:"failures"`
}

// laneView is the part of a lane in ak status -json the runner reads.
type laneView struct {
	ID           string
	Pack         string
	State        string
	ParkedReason string
	Questions    []struct {
		ID       int64
		Question string
		Status   string
		Asker    string   // "kernel" for the kernel's own questions, else "worker"
		Options  []string // the answers a kernel question takes
	}
}

// answerFor is the runner's answer to a question, and whether it is a
// kernel-gate answer. A kernel question that offers none of gateAnswers gets
// the worker answer, which ak may refuse.
func answerFor(asker string, options []string) (string, bool) {
	if asker == "kernel" {
		for _, a := range gateAnswers {
			for _, o := range options {
				if o == a {
					return a, true
				}
			}
		}
	}
	return answer, false
}

// tally adds up the tasks of one harness, each by its last run. Blocking findings and questions
// come from -failures, since the scorecard's own counts take only lanes
// that reached a PR, and an eval lane delivers locally.
func tally(outs []outcome) *result.Score {
	s := &result.Score{Tasks: len(outs)}
	for _, o := range outs {
		for _, r := range o.score.Rows {
			s.Lanes += r.Lanes
			s.Checked += r.Checked
			s.FirstPasses += r.FirstPass
			s.Rulings += r.Rulings
		}
		for _, f := range o.score.Failures {
			s.Blocking += len(f.Blocking)
			s.Questions += len(f.Questions)
		}
		if len(o.runs) > 0 {
			if s.Runs == nil {
				s.Runs = map[string][]string{}
			}
			s.Runs[o.task] = o.runs
		}
		if len(o.gates) > 0 {
			if s.Gates == nil {
				s.Gates = map[string][]string{}
			}
			s.Gates[o.task] = o.gates
		}
		switch {
		case o.infra:
			s.Infra = append(s.Infra, o.task)
		case o.failed != "":
			s.Failed = append(s.Failed, o.task)
		}
	}
	s.Fill()
	return s
}

type runner struct {
	cfg               Config
	root, pack, tag   string
	harness, dir      string
	task              string
	home, repo, svLog string
}

func (r *runner) say(format string, a ...any) {
	fmt.Fprintf(r.cfg.Log, "%s %s: %s\n", r.harness, r.task, fmt.Sprintf(format, a...))
}

func (r *runner) run(ctx context.Context, t Task) outcome {
	r.task = t.ID
	o := outcome{task: t.ID}
	start := time.Now()
	if !r.cfg.Keep {
		defer os.RemoveAll(r.dir)
	}
	if err := r.setup(t); err != nil {
		o.failed, o.infra = "setup: "+err.Error(), true
		r.say("failed: %s", o.failed)
		return o
	}
	// Setup doesn't watch ctx, so an interrupt during it lands here, before
	// a supervisor starts.
	if ctx.Err() != nil {
		return o
	}
	stop, err := r.supervise(ctx)
	if err != nil {
		o.failed, o.infra = "supervisor: "+err.Error(), true
		r.say("failed: %s", o.failed)
		return o
	}
	o.failed, o.infra, o.gates = r.lane(ctx, t)
	if ctx.Err() != nil {
		stop()
		r.say("interrupted, stopped the lane and its supervisor")
		return o
	}
	// Without the scorecard there is nothing to count, whatever the lane did.
	if out, err := r.ak(ctx, "scorecard", "-json", "-failures"); err != nil {
		o.failed, o.infra = "scorecard: "+err.Error(), true
	} else if err := json.Unmarshal([]byte(out), &o.score); err != nil {
		o.failed, o.infra = "scorecard: "+err.Error(), true
	}
	stop()
	took := time.Since(start).Round(time.Second)
	if o.infra {
		r.say("infrastructure failure after %s: %s", took, o.failed)
	} else if o.failed != "" {
		r.say("failed after %s: %s", took, o.failed)
	} else {
		r.say("done in %s", took)
	}
	return o
}

// setup clones the fixture behind a bare origin, as a local lane counts its
// commits against origin/<base>, and pins the pack in a fresh home.
func (r *runner) setup(t Task) error {
	r.home, r.repo = filepath.Join(r.dir, "home"), filepath.Join(r.dir, "repo")
	r.svLog = filepath.Join(r.dir, "supervise.log")
	if err := os.MkdirAll(r.home, 0o700); err != nil {
		return err
	}
	origin := filepath.Join(r.dir, "origin.git")
	if _, err := gitOut(r.dir, "clone", "-q", "--bare", filepath.Join(r.root, t.Fixture), origin); err != nil {
		return err
	}
	if _, err := gitOut(r.dir, "clone", "-q", "-b", t.Base, origin, r.repo); err != nil {
		return err
	}
	for _, kv := range [][2]string{{"user.name", "factory eval"}, {"user.email", "eval@example.invalid"}} {
		if _, err := gitOut(r.repo, "config", kv[0], kv[1]); err != nil {
			return err
		}
	}
	// The pin is quick and local, so it runs to the end even when the run
	// is interrupted.
	_, err := r.ak(context.Background(), "skills", "pin", "-repo", r.pack, r.tag)
	return err
}

// supervise starts a supervisor for the home and returns what stops it. If
// ctx ends before the supervisor is up, it stops it and returns an error.
func (r *runner) supervise(ctx context.Context) (func(), error) {
	logf, err := os.Create(r.svLog)
	if err != nil {
		return nil, err
	}
	c := exec.Command(r.cfg.AK, "supervise", "-max-live", "2")
	c.Env, c.Stdout, c.Stderr = r.env(), logf, logf
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := c.Start(); err != nil {
		logf.Close()
		return nil, err
	}
	r.cfg.live.add(r, c.Process.Pid)
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	stop := func() {
		syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
			<-done
		}
		logf.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		r.stopSessions(ctx)
		r.cfg.live.remove(r)
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(r.svLog)
		if bytes.Contains(b, []byte("supervising")) {
			return stop, nil
		}
		select {
		case <-done:
			logf.Close()
			r.cfg.live.remove(r)
			return nil, fmt.Errorf("exited: %s", strings.TrimSpace(string(b)))
		case <-ctx.Done():
			stop()
			return nil, fmt.Errorf("interrupted while starting")
		default:
		}
		if time.Now().After(deadline) {
			stop()
			return nil, fmt.Errorf("didn't start in 30s: %s", strings.TrimSpace(string(b)))
		}
	}
}

// stopSessions stops the session servers the home's supervisor started. Both
// outlive it with any worker still on them: its tmux server, and its hc core,
// which daemonizes. A home's core is the hc session ak names after it, unless
// AK_HC_SESSION or AK_HC_SOCKET puts it on a shared core, which stays up.
// Each command runs in a process group of its own, so a Ctrl-C at the
// terminal doesn't kill a stop halfway.
func (r *runner) stopSessions(ctx context.Context) {
	tag := homeTag(r.home)
	if tmux, err := exec.LookPath("tmux"); err == nil {
		c := groupCommand(ctx, tmux, "-L", tag, "kill-server")
		var stderr bytes.Buffer
		c.Stderr = &stderr
		// tmux exits 1 when the home has no server, which is fine.
		var ee *exec.ExitError
		if err := c.Run(); err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1) {
			r.say("tmux -L %s kill-server: %v: %s", tag, err, strings.TrimSpace(stderr.String()))
		}
	}
	if os.Getenv("AK_HC_SESSION") != "" || os.Getenv("AK_HC_SOCKET") != "" {
		return
	}
	bin := os.Getenv("AK_HC")
	if bin == "" {
		bin = "hc"
	}
	hc, err := exec.LookPath(bin)
	if err != nil {
		return
	}
	// hc routes by HC_SOCKET before HC_SESSION, and one set by the user's own
	// core must not reach this call. AK_HC_ENV carries what ak gave hc when it
	// started the core, such as XDG dirs that move its socket.
	var env []string
	for _, kv := range r.env() {
		if !strings.HasPrefix(kv, "HC_") {
			env = append(env, kv)
		}
	}
	for _, kv := range strings.FieldsFunc(os.Getenv("AK_HC_ENV"), func(c rune) bool { return c == ',' || c == '\n' }) {
		if kv = strings.TrimSpace(kv); strings.Contains(kv, "=") && !strings.HasPrefix(kv, "HC_") {
			env = append(env, kv)
		}
	}
	// Stopping a session with no core running is a no-op and starts none.
	c := groupCommand(ctx, hc, "server", "stop", "--json")
	c.Env = append(env, "HC_SESSION="+tag)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		r.say("hc server stop for %s: %v: %s", tag, err, strings.TrimSpace(stderr.String()))
		return
	}
	// With the hc backend the supervisor started a core, so one that wasn't
	// stopped may still be running.
	var res struct{ Stopped bool }
	if os.Getenv("AK_SESSION_BACKEND") == "hc" && (json.Unmarshal(out, &res) != nil || !res.Stopped) {
		r.say("hc server stop for %s stopped no core: %s", tag, strings.TrimSpace(string(out)))
	}
	// hc leaves the session's state dir behind after a stop. Only this
	// home's own session dir goes: the user's kernel names its sessions
	// ak-<hash> too.
	if dir := hcStateDir(env); dir != "" {
		if err := os.RemoveAll(filepath.Join(dir, "herdr-core", tag)); err != nil {
			r.say("removing the hc state of %s: %v", tag, err)
		}
	}
}

// hcStateDir is the XDG state dir hc sees in env, where the last
// XDG_STATE_HOME wins, or else ~/.local/state.
func hcStateDir(env []string) string {
	dir := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "XDG_STATE_HOME="); ok {
			dir = v
		}
	}
	if dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state")
}

// liveSet is the tasks whose supervisor is up, with its process group.
// Its methods do nothing on a nil set.
type liveSet struct {
	mu sync.Mutex
	m  map[*runner]int
}

func newLiveSet() *liveSet { return &liveSet{m: map[*runner]int{}} }

func (l *liveSet) add(r *runner, pgid int) {
	if l != nil {
		l.mu.Lock()
		l.m[r] = pgid
		l.mu.Unlock()
	}
}

func (l *liveSet) remove(r *runner) {
	if l != nil {
		l.mu.Lock()
		delete(l.m, r)
		l.mu.Unlock()
	}
}

// kill is the fast cleanup for a second signal. It kills each live
// supervisor's process group at once and stops its session servers, all
// within d.
func (l *liveSet) kill(d time.Duration) {
	if l == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	l.mu.Lock()
	var wg sync.WaitGroup
	for r, pgid := range l.m {
		syscall.Kill(-pgid, syscall.SIGKILL)
		wg.Add(1)
		go func() { defer wg.Done(); r.stopSessions(ctx) }()
	}
	l.mu.Unlock()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// lane submits the task and waits for its lane, answering its questions. It
// returns why the lane failed, or "" when it finished done, whether ak
// broke rather than the worker, and the kernel-gate answers it gave. If ctx
// ends, it cancels the lane and returns.
func (r *runner) lane(ctx context.Context, t Task) (failed string, infra bool, gates []string) {
	args := []string{"submit", "-repo", r.repo, "-base", t.Base, "-deliver", "local", "-harness", harnessArg[r.harness]}
	if t.Review && !r.cfg.NoReview {
		args = append(args, "-review")
	} else {
		args = append(args, "-no-review")
	}
	for _, c := range t.Checks {
		args = append(args, "-check", c)
	}
	args = append(args, "-title", t.ID, t.Task)
	if ctx.Err() != nil {
		return "interrupted", true, gates
	}
	// Submit runs to the end even when the run is interrupted, so a lane it
	// made is always there for the loop below to cancel.
	out, err := r.ak(context.Background(), args...)
	if err != nil {
		return "submit: " + err.Error(), true, gates
	}
	f := strings.Fields(out)
	if len(f) == 0 {
		return "submit printed no lane", true, gates
	}
	id := f[0]
	answered := map[int64]bool{}
	tries := map[int64]int{} // failed answers to each question
	shipped := false         // whether the runner answered ship anyway
	seen := false            // whether ak status ever showed the lane
	deadline := time.Now().Add(time.Duration(t.TimeoutMin) * r.cfg.Minute)
	for ; ; sleep(ctx, r.cfg.Poll) {
		if ctx.Err() != nil {
			cctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			r.ak(cctx, "cancel", id)
			cancel()
			return "interrupted", true, gates
		}
		if time.Now().After(deadline) {
			r.ak(ctx, "cancel", id)
			if !seen {
				return fmt.Sprintf("ak status never showed %s in %d min", id, t.TimeoutMin), true, gates
			}
			return fmt.Sprintf("timed out after %d min", t.TimeoutMin), false, gates
		}
		out, err := r.ak(ctx, "status", "-json")
		if err != nil {
			continue
		}
		var views []laneView
		if err := json.Unmarshal([]byte(out), &views); err != nil {
			continue
		}
		var l *laneView
		for i := range views {
			if views[i].ID == id {
				l = &views[i]
			}
		}
		if l == nil {
			continue
		}
		seen = true
		// A question counts as answered once ak answer succeeds. Until then
		// it's tried again on every poll while the lane still shows it open.
		for _, q := range l.Questions {
			if answered[q.ID] || (q.Status != "" && q.Status != "open") {
				continue
			}
			a, gate := answerFor(q.Asker, q.Options)
			if _, err := r.ak(ctx, "answer", id, a); err == nil {
				answered[q.ID] = true
				if gate {
					gates = append(gates, fmt.Sprintf("question %d: %s", q.ID, a))
				}
				shipped = shipped || a == "ship anyway"
			} else if tries[q.ID]++; tries[q.ID] >= answerTries {
				r.ak(ctx, "cancel", id)
				return fmt.Sprintf("answering question %d failed %d times: %v", q.ID, tries[q.ID], err), true, gates
			} else {
				r.say("answering question %d failed, trying again: %v", q.ID, err)
			}
		}
		switch {
		case l.State == "done" && shipped:
			// Shipping past the review round limit isn't a pass: the
			// release gate has to see that review never came back clean.
			return "done only after ship anyway at the review round limit", false, gates
		case l.State == "done":
			return "", false, gates
		case l.State == "failed" || l.State == "cancelled" || l.State == "closed":
			return "lane " + l.State, false, gates
		case l.State == "parked" && l.ParkedReason == "blocked":
			return "lane parked blocked", false, gates
		}
	}
}

// sleep waits for d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// groupCommand is a command in a process group of its own, so a Ctrl-C at
// the terminal doesn't reach it and only the runner decides when it stops.
// When ctx ends, the whole group is killed.
func groupCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 5 * time.Second
	return c
}

// ak runs one ak command against the task's home, for up to 2 minutes or
// until ctx ends.
func (r *runner) ak(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	c := groupCommand(ctx, r.cfg.AK, args...)
	c.Env = r.env()
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		return string(out), fmt.Errorf("ak %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// env is this process's environment with the task's home, and without what
// would tie ak to a worker run or the user's own kernel.
func (r *runner) env() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "AK_HOME", "AK_LANE", "AK_RUN_DIR", "AK_TOKEN", "AK_BIN", "AK_NOTIFY_CMD":
			continue
		}
		out = append(out, kv)
	}
	return append(out, "AK_HOME="+r.home)
}

// homeTag is ak's name for a home's tmux socket.
func homeTag(home string) string {
	sum := sha256.Sum256([]byte(home))
	return "ak-" + hex.EncodeToString(sum[:4])
}

func gitOut(dir string, args ...string) (string, error) {
	c := exec.Command("git", args...)
	c.Dir = dir
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(stderr.String()))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
