package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/result"
)

// fakeAK records each call as "AK_HOME<TAB>args" in $FAKE_AK_LOG. The lane
// it plays is named by submit's -title: "asks" asks a question until it is
// answered, "flaky" does too but its first answer fails, "slow" and any
// "slow..." never end, "blocked" parks blocked, "flicker" fails its first
// lane and finishes the rest, and the rest finish. "sized", "limit" and
// "nochecks" ask the kernel's diff-size, review-limit and no-checks question
// until it gets the one answer of its options that lets the lane go on, as
// ak does, and "gated" asks a kernel question whose options the runner
// doesn't know, so every answer is refused. FAKE_AK_BROKEN=pin fails
// skills pin, and FAKE_AK_BROKEN=supervise makes the supervisor exit.
//
// With FAKE_HC_DIR set, the supervisor starts a core of the home's hc session
// and gives it a state dir under the XDG_STATE_HOME that AK_HC_ENV, or else
// the environment, names. FAKE_AK_SLOW_START keeps the supervisor from ever
// saying it is up, FAKE_AK_STUBBORN makes it ignore SIGTERM, and
// FAKE_AK_PIN_WAIT holds each skills pin until $FAKE_AK_LOG.go exists, and
// FAKE_AK_STATUS_HANG makes status hang on a child once a lane is submitted.
// Each touches $FAKE_AK_LOG.starting or .pinning when it waits, and the hang
// writes its child's pid in $FAKE_AK_LOG.hanging.
const fakeAK = `#!/bin/sh
printf '%s\t%s\n' "$AK_HOME" "$*" >> "$FAKE_AK_LOG"
title=$(cat "$AK_HOME/title" 2>/dev/null)
case "$1" in
supervise)
	[ "$FAKE_AK_BROKEN" = supervise ] && { echo "ak: database is locked" >&2; exit 1; }
	if [ -n "$FAKE_HC_DIR" ]; then
		echo $$ > "$FAKE_HC_DIR/supervise.$$.pid"
		# A core of the home's hc session that daemonizes, as herdr-core does,
		# in the state dir FAKE_HC_STATE names in AK_HC_ENV.
		tag=ak-$(printf %s "$AK_HOME" | sha256sum | cut -c1-8)
		state=$(printf %s "$AK_HC_ENV" | tr ',' '\n' | sed -n 's/^ *FAKE_HC_STATE=//p')
		p="$FAKE_HC_DIR/$state/$tag.pid"
		mkdir -p "$FAKE_HC_DIR/$state"
		setsid sh -c "echo \$\$ > '$p.tmp' && mv '$p.tmp' '$p'; exec sleep 300" </dev/null >/dev/null 2>&1 &
		i=0
		while [ ! -f "$p" ] && [ $i -lt 200 ]; do sleep 0.01; i=$((i+1)); done
		[ -f "$p" ] && echo "start $tag" >> "$FAKE_HC_DIR/cores.log"
		xdg=$(printf %s "$AK_HC_ENV" | tr ',' '\n' | sed -n 's/^ *XDG_STATE_HOME=//p')
		xdg=${xdg:-$XDG_STATE_HOME}
		[ -n "$xdg" ] && mkdir -p "$xdg/herdr-core/$tag" && : > "$xdg/herdr-core/$tag/core.json"
	fi
	trap 'exit 0' TERM INT
	[ -n "$FAKE_AK_STUBBORN" ] && trap '' TERM INT
	if [ -n "$FAKE_AK_SLOW_START" ]; then
		touch "$FAKE_AK_LOG.starting"
		while :; do sleep 0.05; done
	fi
	echo "ak: supervising $AK_HOME (tmux -L x), up to 2 live lanes" >&2
	while :; do sleep 0.05; done ;;
skills)
	[ "$FAKE_AK_BROKEN" = pin ] && { echo "ak: no such tag" >&2; exit 1; }
	if [ -n "$FAKE_AK_PIN_WAIT" ]; then
		touch "$FAKE_AK_LOG.pinning"
		while [ ! -f "$FAKE_AK_LOG.go" ]; do sleep 0.02; done
	fi
	echo "skills: pinned $4" ;;
submit)
	prev=""
	for a in "$@"; do [ "$prev" = "-title" ] && title=$a; prev=$a; done
	echo "$title" > "$AK_HOME/title"
	echo "lane-$title"
	echo "accepted" ;;
status)
	if [ -n "$FAKE_AK_STATUS_HANG" ] && [ -n "$title" ]; then
		sleep 300 &
		echo $! > "$FAKE_AK_LOG.hanging"
		wait
	fi
	state=done q='[]' why=''
	case "$title" in
	slow*) state=running ;;
	flicker) [ -f "$FAKE_AK_LOG.flickered" ] || { touch "$FAKE_AK_LOG.flickered"; state=failed; } ;;
	blocked) state=parked why=blocked ;;
	asks|flaky) [ -f "$AK_HOME/answered" ] || { state=parked why=decision q='[{"ID":7,"Question":"which one?","Status":"open"}]'; } ;;
	sized|limit|nochecks|gated)
		case "$title" in
		sized) opts='"deliver anyway","split"' ;;
		limit) opts='"ship anyway","give it N more rounds","fail"' ;;
		nochecks) opts='"verify again","deliver without checks"' ;;
		gated) opts='"wait"' ;;
		esac
		[ -f "$AK_HOME/answered" ] || { state=parked why=decision q='[{"ID":9,"Question":"over the limit?","Status":"open","Asker":"kernel","Options":['"$opts"']}]'; } ;;
	esac
	printf '[{"ID":"rev-1","Pack":"review","State":"done","Questions":null},{"ID":"lane-%s","Pack":"dev","State":"%s","ParkedReason":"%s","Questions":%s}]\n' "$title" "$state" "$why" "$q" ;;
answer)
	case "$title:$3" in
	sized:"deliver anyway"|limit:"ship anyway"|nochecks:"deliver without checks") ;;
	sized:*|limit:*|nochecks:*|gated:*) echo "ak: answer the $title question with one of its options" >&2; exit 1 ;;
	esac
	if [ "$title" = flaky ] && [ ! -f "$AK_HOME/failed-once" ]; then
		touch "$AK_HOME/failed-once"; echo "ak: supervisor busy" >&2; exit 1
	fi
	touch "$AK_HOME/answered"; echo answered ;;
cancel) echo cancelled ;;
scorecard)
	case "$title" in
	asks) echo '{"since":0,"rows":[{"skills":"eval@abc","lanes":1,"checked":1,"first_pass":0,"rulings":1}],
		"failures":[{"lane":"lane-asks","first_check":"fail","blocking":["a.go: wrong"],"questions":["which one?"]}]}' ;;
	slow|blocked) echo '{"since":0,"rows":[{"skills":"eval@abc","lanes":1,"checked":0,"first_pass":0,"rulings":0}]}' ;;
	*) echo '{"since":0,"rows":[{"skills":"eval@abc","lanes":1,"checked":1,"first_pass":1,"rulings":0}]}' ;;
	esac ;;
*) echo "fake ak: unexpected $*" >&2; exit 1 ;;
esac
`

// fakeHC stops the core of the hc session it is routed to, HC_SOCKET first
// as in hc, by killing the pid in $FAKE_HC_DIR/$FAKE_HC_STATE/<session>.pid.
// It logs "stop <session>" in $FAKE_HC_DIR/cores.log and keeps the pid file
// as <session>.stopped. With FAKE_HC_SLOW it first touches
// $FAKE_HC_DIR/stopping.<pid> and takes a second. With FAKE_HC_FAIL it
// fails and stops nothing.
const fakeHC = `#!/bin/sh
[ "$1 $2 $3" = "server stop --json" ] || { echo "fake hc: unexpected $*" >&2; exit 1; }
[ -n "$FAKE_HC_FAIL" ] && { echo "fake hc: cannot reach the core" >&2; exit 1; }
if [ -n "$FAKE_HC_SLOW" ]; then
	touch "$FAKE_HC_DIR/stopping.$$"
	sleep 1
fi
s=${HC_SOCKET:+$(basename "$HC_SOCKET" .sock)}
s=${s:-$HC_SESSION}
p="$FAKE_HC_DIR/$FAKE_HC_STATE/$s.pid"
if [ -n "$FAKE_HC_DIR" ] && [ -f "$p" ] && kill "$(cat "$p")"; then
	mv "$p" "${p%.pid}.stopped"
	echo "stop $s" >> "$FAKE_HC_DIR/cores.log"
	echo '{"stopped":true}'
	exit 0
fi
echo '{"stopped":false}'
`

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t",
		"GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// packRepo is a committed skills repo with one worker skill, a fixture
// bundle and a task per title.
func packRepo(t *testing.T, titles ...string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "pack")
	fx := filepath.Join(t.TempDir(), "fx")
	write(t, filepath.Join(fx, "README"), "fixture\n")
	git(t, fx, "init", "-q", "-b", "main")
	git(t, fx, "add", "-A")
	git(t, fx, "commit", "-qm", "fixture")
	write(t, filepath.Join(root, "plugins", "factory-worker", "skills", "implement", "SKILL.md"), "---\nname: implement\ndescription: d\n---\n")
	write(t, filepath.Join(root, "registry.json"), `{"schema": 1, "skills": [{"name": "implement", "plugin": "factory-worker"}], "roles": {"dev": {"skills": ["implement"]}}}`+"\n")
	write(t, filepath.Join(root, ".gitignore"), "evals/.work/\n")
	os.MkdirAll(filepath.Join(root, "evals", "fixtures"), 0o755)
	git(t, fx, "bundle", "create", filepath.Join(root, "evals", "fixtures", "fx.bundle"), "--all")
	for _, id := range titles {
		write(t, filepath.Join(root, "evals", "tasks", id, "task.json"), `{"id":"`+id+`","lang":"go","kind":"feature",
			"fixture":"evals/fixtures/fx.bundle","base":"main","task":"do `+id+`","checks":["go test ./...","go vet ./..."],
			"review":true,"timeout_min":1}`)
	}
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "pack")
	return root
}

func fakePath(t *testing.T) (log string) {
	t.Helper()
	bin := t.TempDir()
	write(t, filepath.Join(bin, "ak"), fakeAK)
	write(t, filepath.Join(bin, "hc"), fakeHC)
	log = filepath.Join(t.TempDir(), "ak.log")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_AK_LOG", log)
	t.Setenv("AK_HOME", "/must/not/be/used")
	t.Setenv("AK_TOKEN", "worker-token")
	t.Setenv("AK_HC", "hc")
	// The runner removes a home's hc state dir under XDG_STATE_HOME, so
	// keep it off the real ~/.local/state.
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, k := range []string{"AK_HC_SESSION", "AK_HC_SOCKET", "AK_HC_ENV", "AK_SESSION_BACKEND", "FAKE_HC_DIR", "FAKE_HC_STATE",
		"FAKE_HC_SLOW", "FAKE_HC_FAIL", "FAKE_AK_SLOW_START", "FAKE_AK_STUBBORN", "FAKE_AK_PIN_WAIT", "FAKE_AK_STATUS_HANG"} {
		t.Setenv(k, "")
	}
	return log
}

type call struct{ home, args string }

func calls(t *testing.T, log string) []call {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var out []call
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		h, a, _ := strings.Cut(l, "\t")
		out = append(out, call{h, a})
	}
	return out
}

func testConfig(root string) Config {
	return Config{Pack: root, Harnesses: []string{"copilot"}, AK: "ak", Work: filepath.Join(root, "evals", ".work"),
		Parallel: 1, Poll: 20 * time.Millisecond, Minute: 400 * time.Millisecond, Label: "test"}
}

func TestRunIssuesTheSequenceAndWritesTheResult(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "asks", "quick", "slow")
	cfg := testConfig(root)
	res, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	head := git(t, root, "rev-parse", "HEAD")
	tag := "eval-" + head[:12]

	byHome := map[string][]string{}
	var homes []string
	for _, c := range calls(t, log) {
		if !strings.HasPrefix(c.home, cfg.Work) {
			t.Fatalf("ak ran with AK_HOME %q, outside the work dir %s", c.home, cfg.Work)
		}
		if byHome[c.home] == nil {
			homes = append(homes, c.home)
		}
		byHome[c.home] = append(byHome[c.home], c.args)
	}
	if len(homes) != 5 {
		t.Fatalf("want a home per run, three for slow and one for each of the others, got %d: %v", len(homes), homes)
	}
	for _, h := range homes {
		args := byHome[h]
		title := ""
		for _, a := range args {
			if strings.HasPrefix(a, "submit ") {
				f := strings.Fields(a)
				title = f[len(f)-3]
			}
		}
		repo := filepath.Join(filepath.Dir(h), "repo")
		want := []string{
			"skills pin -repo " + filepath.Join(filepath.Dir(filepath.Dir(h)), "pack") + " " + tag,
			"supervise -max-live 2",
			"submit -repo " + repo + " -base main -deliver local -harness copilot -review -check go test ./... -check go vet ./... -title " + title + " do " + title,
		}
		if len(args) < len(want) || !reflect.DeepEqual(args[:len(want)], want) {
			t.Fatalf("%s: calls start\n%q\nwant\n%q", title, args, want)
		}
		rest := strings.Join(args[len(want):], "\n")
		answers := strings.Count(rest, "answer lane-asks Decide yourself and record a ruling.")
		if (title == "asks") != (answers == 1) {
			t.Errorf("%s: %d answers:\n%s", title, answers, rest)
		}
		if (title == "slow") != strings.Contains(rest, "cancel lane-slow") {
			t.Errorf("%s: cancel calls:\n%s", title, rest)
		}
		if !strings.HasSuffix(rest, "scorecard -json -failures") || strings.Contains(rest, "merge") {
			t.Errorf("%s: calls after submit:\n%s", title, rest)
		}
		if _, err := os.Stat(filepath.Dir(h)); !os.IsNotExist(err) {
			t.Errorf("%s: the task dir is still there", title)
		}
	}

	got, err := result.Load(filepath.Join(root, "evals", "results", "test.json"))
	if err != nil {
		t.Fatal(err)
	}
	pack, err := result.SkillSetAt(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	s := got.Harness["copilot"]
	if got.Version != "test" || got.Commit != head || got.Pack != pack || !reflect.DeepEqual(got.Tasks, []string{"asks", "quick", "slow"}) ||
		s == nil || len(got.Harness) != 1 {
		t.Fatalf("result %+v", got)
	}
	if s.Tasks != 3 || s.Lanes != 3 || s.Checked != 2 || s.FirstPasses != 1 || s.Blocking != 1 || s.Questions != 1 || s.Rulings != 1 ||
		!reflect.DeepEqual(s.Failed, []string{"slow"}) || *s.FirstPass != 0.5 || *s.BlockingPerLane != 1.0/3 || *s.QuestionsPerLane != 1.0/3 {
		t.Fatalf("copilot score %+v", s)
	}
	timedOut := "timed out after 1 min"
	if !reflect.DeepEqual(s.Runs, map[string][]string{"slow": {timedOut, timedOut, timedOut}}) {
		t.Fatalf("runs %v", s.Runs)
	}
	if res.Harness["copilot"].Lanes != 3 {
		t.Fatalf("returned %+v", res.Harness["copilot"])
	}
}

func TestRunRerunsAFailedTaskAndCountsItsLastRun(t *testing.T) {
	fakePath(t)
	root := packRepo(t, "flicker", "quick")
	res, err := Run(testConfig(root))
	if err != nil {
		t.Fatal(err)
	}
	s := res.Harness["copilot"]
	if len(s.Failed) != 0 || s.Lanes != 2 || !reflect.DeepEqual(s.Runs, map[string][]string{"flicker": {"lane failed", "passed"}}) {
		t.Fatalf("want flicker to pass on its second run: %+v", s)
	}
}

func TestRunBothHarnessesAndBlockedLane(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "blocked")
	cfg := testConfig(root)
	cfg.Harnesses = []string{"copilot", "claude"}
	cfg.Parallel = 2
	res, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"copilot", "claude"} {
		if s := res.Harness[h]; s == nil || !reflect.DeepEqual(s.Failed, []string{"blocked"}) {
			t.Fatalf("%s: %+v", h, s)
		}
	}
	var harnesses []string
	for _, c := range calls(t, log) {
		if strings.HasPrefix(c.args, "submit ") {
			f := strings.Fields(c.args)
			for i := range f {
				if f[i] == "-harness" {
					harnesses = append(harnesses, f[i+1])
				}
			}
		}
		if strings.HasPrefix(c.args, "cancel ") {
			t.Errorf("a blocked lane ends at once, with no cancel: %s", c.args)
		}
	}
	// blocked fails, so it runs three times on each harness.
	if len(harnesses) != 6 || strings.Count(strings.Join(harnesses, " "), "claude-code") != 3 {
		t.Fatalf("harnesses %v", harnesses)
	}
}

func TestRunRefusesUncommittedSkills(t *testing.T) {
	fakePath(t)
	for _, path := range []string{"plugins/factory-worker/skills/implement/SKILL.md", "registry.json", "skills/implement/SKILL.md"} {
		root := packRepo(t, "quick")
		write(t, filepath.Join(root, path), "changed\n")
		if _, err := Run(testConfig(root)); err == nil || !strings.Contains(err.Error(), "commit") {
			t.Fatalf("%s: want a refusal to run uncommitted skills, got %v", path, err)
		}
	}
}

func TestRunKeepsOtherHarnessInResult(t *testing.T) {
	fakePath(t)
	root := packRepo(t, "quick")
	cfg := testConfig(root)
	cfg.Harnesses = []string{"claude"}
	if _, err := Run(cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Harnesses = []string{"copilot"}
	if _, err := Run(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := result.Load(filepath.Join(root, "evals", "results", "test.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Harness["claude"] == nil || got.Harness["copilot"] == nil {
		t.Fatalf("want both harnesses kept, got %+v", got.Harness)
	}
}

func TestRunNoReviewOverridesTheTasks(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "quick")
	cfg := testConfig(root)
	cfg.NoReview = true
	res, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range calls(t, log) {
		if strings.HasPrefix(c.args, "submit ") && (!strings.Contains(c.args, " -no-review ") || strings.Contains(c.args, " -review ")) {
			t.Errorf("submit with -no-review: %s", c.args)
		}
	}
	if s := res.Harness["copilot"]; s == nil || !s.NoReview {
		t.Fatalf("the score doesn't say review was off: %+v", s)
	}
}

func TestRunRetriesAFailedAnswer(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "flaky")
	res, err := Run(testConfig(root))
	if err != nil {
		t.Fatal(err)
	}
	answers := 0
	for _, c := range calls(t, log) {
		if strings.HasPrefix(c.args, "answer ") {
			answers++
		}
	}
	if s := res.Harness["copilot"]; answers != 2 || len(s.Failed) != 0 {
		t.Fatalf("want the answer retried once and the lane done: %d answers, failed %v", answers, s.Failed)
	}
}

func TestRunAnswersKernelGates(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "asks", "sized", "nochecks")
	res, err := Run(testConfig(root))
	if err != nil {
		t.Fatal(err)
	}
	var answers []string
	for _, c := range calls(t, log) {
		if strings.HasPrefix(c.args, "answer ") {
			answers = append(answers, c.args)
		}
	}
	want := []string{"answer lane-asks Decide yourself and record a ruling.",
		"answer lane-nochecks deliver without checks", "answer lane-sized deliver anyway"}
	if !reflect.DeepEqual(answers, want) {
		t.Fatalf("answers\n%q\nwant\n%q", answers, want)
	}
	s := res.Harness["copilot"]
	if len(s.Failed) != 0 || len(s.Infra) != 0 {
		t.Fatalf("failed %v, infra %v", s.Failed, s.Infra)
	}
	wantGates := map[string][]string{"sized": {"question 9: deliver anyway"}, "nochecks": {"question 9: deliver without checks"}}
	if !reflect.DeepEqual(s.Gates, wantGates) {
		t.Fatalf("gates %v, want %v", s.Gates, wantGates)
	}
}

// A lane that finishes only because the runner shipped it past the review
// round limit counts as a failed run, not a pass and not infra.
func TestRunCountsShipAnywayAsFailed(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "limit")
	res, err := Run(testConfig(root))
	if err != nil {
		t.Fatal(err)
	}
	answers := 0
	for _, c := range calls(t, log) {
		answers += strings.Count(c.args, "answer lane-limit ship anyway")
	}
	s := res.Harness["copilot"]
	failed := "done only after ship anyway at the review round limit"
	if answers != runsPerTask || !reflect.DeepEqual(s.Failed, []string{"limit"}) || len(s.Infra) != 0 ||
		!reflect.DeepEqual(s.Runs["limit"], []string{failed, failed, failed}) ||
		!reflect.DeepEqual(s.Gates, map[string][]string{"limit": {"question 9: ship anyway"}}) {
		t.Fatalf("want every run answered ship anyway and failed: %d answers, score %+v", answers, s)
	}
}

func TestRunGivesUpOnARefusedAnswer(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "gated")
	cfg := testConfig(root)
	// A deadline the refused answers can't reach even on a loaded host, so
	// only the retry cap can end the lane.
	cfg.Minute = 5 * time.Minute
	var out strings.Builder
	cfg.Log = &out
	res, err := Run(cfg)
	if err == nil || !strings.Contains(err.Error(), "infrastructure failures") {
		t.Fatalf("want an infrastructure failure, got %v", err)
	}
	answers, cancelled := 0, false
	for _, c := range calls(t, log) {
		answers += strings.Count(c.args, "answer lane-gated "+answer)
		cancelled = cancelled || c.args == "cancel lane-gated"
	}
	s := res.Harness["copilot"]
	if answers != answerTries || !cancelled || !reflect.DeepEqual(s.Infra, []string{"gated"}) || len(s.Runs) != 0 || s.Gates != nil {
		t.Fatalf("want %d refused answers, the lane cancelled and one infra run: %d answers, cancelled %v, score %+v",
			answerTries, answers, cancelled, s)
	}
	if !strings.Contains(out.String(), "answering question 9 failed 5 times") {
		t.Fatalf("the run didn't end on the retry cap:\n%s", out.String())
	}
}

func TestRunOnlyWritesAPartialResultOutsideResults(t *testing.T) {
	fakePath(t)
	root := packRepo(t, "quick", "asks")
	cfg := testConfig(root)
	cfg.Only = []string{"quick"}
	res, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Partial {
		t.Fatal("a -only run isn't marked partial")
	}
	if _, err := os.Stat(filepath.Join(root, "evals", "results", "test.json")); !os.IsNotExist(err) {
		t.Fatalf("a partial run wrote to evals/results: %v", err)
	}
	if got, err := result.Load(filepath.Join(cfg.Work, "test-partial.json")); err != nil || !got.Partial {
		t.Fatalf("partial result: %+v %v", got, err)
	}

	// Naming every task is a complete run.
	cfg.Only = []string{"asks", "quick"}
	if res, err := Run(cfg); err != nil || res.Partial {
		t.Fatalf("all tasks by name: %+v %v", res, err)
	}
	// And a partial run can't replace it, even when pointed at it.
	cfg.Only, cfg.Out = []string{"quick"}, filepath.Join(root, "evals", "results", "test.json")
	if _, err := Run(cfg); err == nil || !strings.Contains(err.Error(), "partial") {
		t.Fatalf("partial over complete: %v", err)
	}
}

func TestRunFailsOnInfrastructureAndKeepsTheResultOutOfReleases(t *testing.T) {
	for _, broken := range []string{"pin", "supervise"} {
		t.Run(broken, func(t *testing.T) {
			fakePath(t)
			t.Setenv("FAKE_AK_BROKEN", broken)
			root := packRepo(t, "quick")
			cfg := testConfig(root)
			res, err := Run(cfg)
			if err == nil || !strings.Contains(err.Error(), "infrastructure") {
				t.Fatalf("want an infrastructure error, got %v", err)
			}
			if res == nil || !reflect.DeepEqual(res.Harness["copilot"].Infra, []string{"quick"}) || len(res.Harness["copilot"].Failed) != 0 {
				t.Fatalf("result %+v", res)
			}
			if res.Eligible() == nil {
				t.Fatal("a result with an infrastructure failure is eligible for release")
			}
			if _, err := os.Stat(filepath.Join(root, "evals", "results", "test.json")); !os.IsNotExist(err) {
				t.Fatalf("an infrastructure failure wrote to evals/results: %v", err)
			}
			if got, err := result.Load(filepath.Join(cfg.Work, "test-infra.json")); err != nil || len(got.Harness["copilot"].Infra) != 1 {
				t.Fatalf("infra result: %+v %v", got, err)
			}
		})
	}
}

func TestRunRecordsTheTaskAndFixtureHashes(t *testing.T) {
	fakePath(t)
	root := packRepo(t, "quick", "asks")
	cfg := testConfig(root)
	cfg.Only = []string{"quick"}
	res, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]result.Def{"quick": {Task: git(t, root, "rev-parse", "HEAD:evals/tasks/quick"),
		Fixture: git(t, root, "rev-parse", "HEAD:evals/fixtures/fx.bundle")}}
	if !reflect.DeepEqual(res.Defs, want) {
		t.Fatalf("defs %+v, want %+v", res.Defs, want)
	}
}

// alive reports whether the process in a pid file runs.
func alive(t *testing.T, pidFile string) bool {
	t.Helper()
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	return syscall.Kill(pid, 0) == nil
}

// fakeCores is where the fake hc keeps its cores' pid files. It kills the
// cores and fake supervisors a failed test leaves running.
func fakeCores(t *testing.T) string {
	t.Helper()
	cores := t.TempDir()
	t.Setenv("FAKE_HC_DIR", cores)
	t.Cleanup(func() {
		filepath.WalkDir(cores, func(p string, d os.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(p, ".pid") {
				return nil
			}
			b, _ := os.ReadFile(p)
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				syscall.Kill(pid, syscall.SIGTERM)
			}
			return nil
		})
	})
	return cores
}

func TestRunStopsEachHomesHcCoreAndNoOther(t *testing.T) {
	fakePath(t)
	cores := fakeCores(t)
	t.Setenv("AK_SESSION_BACKEND", "hc")
	// The cores live in a state dir only AK_HC_ENV tells hc about, and so
	// does the XDG_STATE_HOME that holds their state dirs.
	xdg := filepath.Join(t.TempDir(), "xdg-state")
	t.Setenv("AK_HC_ENV", "FAKE_HC_STATE=xdg, XDG_STATE_HOME="+xdg)
	state := filepath.Join(cores, "xdg")
	// The user's own sessions, one named like an ak home's.
	for _, s := range []string{"default", "ak-00000000"} {
		write(t, filepath.Join(xdg, "herdr-core", s, "core.json"), "{}")
	}
	// The user's own core, which an HC_SOCKET from their terminal routes to.
	user := exec.Command("sleep", "300")
	if err := user.Start(); err != nil {
		t.Fatal(err)
	}
	defer user.Process.Kill()
	write(t, filepath.Join(state, "default.pid"), strconv.Itoa(user.Process.Pid))
	t.Setenv("HC_SOCKET", filepath.Join(t.TempDir(), "default.sock"))
	t.Setenv("HC_SESSION", "default")

	root := packRepo(t, "quick", "slow")
	cfg := testConfig(root)
	var out strings.Builder
	cfg.Log = &out
	if _, err := Run(cfg); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(cores, "cores.log"))
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	started, stopped := map[string]bool{}, map[string]bool{}
	for _, l := range lines {
		verb, tag, _ := strings.Cut(l, " ")
		switch {
		case verb == "start" && !started[tag]:
			started[tag] = true
		case verb == "stop" && started[tag] && !stopped[tag]:
			stopped[tag] = true
		default:
			t.Errorf("cores.log: unexpected %q in\n%s", l, b)
		}
	}
	// One run of quick and three of slow, each in a home of its own.
	if len(started) != 4 {
		t.Fatalf("want a core started for each of 4 runs, got %d:\n%s", len(started), b)
	}
	for tag := range started {
		if !stopped[tag] {
			t.Errorf("%s: the home's core was never stopped", tag)
		}
		if alive(t, filepath.Join(state, tag+".stopped")) {
			t.Errorf("%s: the home's core outlived its run", tag)
		}
		if _, err := os.Stat(filepath.Join(xdg, "herdr-core", tag)); !os.IsNotExist(err) {
			t.Errorf("%s: the home's hc state dir outlived its run: %v", tag, err)
		}
	}
	for _, s := range []string{"default", "ak-00000000"} {
		if _, err := os.Stat(filepath.Join(xdg, "herdr-core", s, "core.json")); err != nil {
			t.Errorf("the user's hc state dir %s was touched: %v", s, err)
		}
	}
	if !alive(t, filepath.Join(state, "default.pid")) {
		t.Error("the user's own core was stopped")
	}
	if strings.Contains(out.String(), "hc server stop") {
		t.Errorf("the runner reported a failed stop:\n%s", out.String())
	}
}

func TestRunLeavesASharedHcCoreUp(t *testing.T) {
	fakePath(t)
	cores := fakeCores(t)
	t.Setenv("AK_HC_SESSION", "shared")
	root := packRepo(t, "quick")
	if _, err := Run(testConfig(root)); err != nil {
		t.Fatal(err)
	}
	pids, _ := filepath.Glob(filepath.Join(cores, "ak-*.pid"))
	if len(pids) != 1 || !alive(t, pids[0]) {
		t.Fatalf("with AK_HC_SESSION the core isn't the home's to stop, got %v", pids)
	}
	if dirs, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_STATE_HOME"), "herdr-core", "ak-*")); len(dirs) != 1 {
		t.Fatalf("with AK_HC_SESSION the state dir isn't the home's to remove, got %v", dirs)
	}
}
