package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain runs the eval command itself when EVAL_TEST_MAIN is set, so a
// test can run the runner as a process of its own and signal it.
func TestMain(m *testing.M) {
	if os.Getenv("EVAL_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// sessionAK wraps the fake ak. Its supervisor also starts a tmux server that
// outlives it: a process in a session of its own, with its pid in
// $FAKE_SESSIONS/<home tag>.server.
const sessionAK = `#!/bin/sh
if [ "$1" = supervise ]; then
	tag=ak-$(printf %s "$AK_HOME" | sha256sum | cut -c1-8)
	setsid sh -c 'echo $$ > "$0.tmp" && mv "$0.tmp" "$0"; exec sleep 300' "$FAKE_SESSIONS/$tag.server" </dev/null >/dev/null 2>&1 &
fi
exec "$(dirname "$0")/fake-ak" "$@"
`

// sessionTmux kills the tmux server of the socket it is given, and logs
// each call in $FAKE_SESSIONS/tmux.log. With FAKE_TMUX_EXIT it only exits
// with that status.
const sessionTmux = `#!/bin/sh
echo "$*" >> "$FAKE_SESSIONS/tmux.log"
[ "$1 $3" = "-L kill-server" ] || { echo "fake tmux: unexpected $*" >&2; exit 1; }
[ -n "$FAKE_TMUX_EXIT" ] && { echo "fake tmux: broken" >&2; exit "$FAKE_TMUX_EXIT"; }
p="$FAKE_SESSIONS/$2.server"
[ -f "$p" ] || { echo "no server running" >&2; exit 1; }
kill "$(cat "$p")"
`

// sessions puts the fake ak, tmux and hc on PATH, with hc as the session
// backend and its cores and state dirs in temp dirs. It returns the ak log,
// the dir of tmux servers and supervisor pids, and the hc state home. Every
// process they start is killed when the test ends.
func sessions(t *testing.T) (log, dir, xdg string) {
	t.Helper()
	log = fakePath(t)
	cores := fakeCores(t)
	bin, dir := t.TempDir(), t.TempDir()
	write(t, filepath.Join(bin, "fake-ak"), fakeAK)
	write(t, filepath.Join(bin, "ak"), sessionAK)
	write(t, filepath.Join(bin, "tmux"), sessionTmux)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_SESSIONS", dir)
	t.Setenv("AK_SESSION_BACKEND", "hc")
	xdg = filepath.Join(t.TempDir(), "xdg-state")
	t.Setenv("AK_HC_ENV", "FAKE_HC_STATE=xdg,XDG_STATE_HOME="+xdg)
	// A state dir of the user's own kernel, named like an ak home's.
	write(t, filepath.Join(xdg, "herdr-core", "ak-00000000", "core.json"), "{}")
	t.Cleanup(func() {
		for _, pid := range spawned(dir, cores) {
			syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return log, dir, xdg
}

// spawned is every fake supervisor, tmux server and hc core the tests
// started, running or not.
func spawned(dir, cores string) []int {
	var out []int
	for _, g := range []string{filepath.Join(dir, "*.server"), filepath.Join(cores, "supervise.*.pid"),
		filepath.Join(cores, "xdg", "*.pid"), filepath.Join(cores, "xdg", "*.stopped")} {
		files, _ := filepath.Glob(g)
		for _, f := range files {
			b, _ := os.ReadFile(f)
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				out = append(out, pid)
			}
		}
	}
	return out
}

// procAlive says whether pid is a running process, not counting a zombie.
func procAlive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	_, rest, _ := strings.Cut(string(b), ") ")
	return !strings.HasPrefix(rest, "Z")
}

// waitFor polls until ok, or fails the test after d.
func waitFor(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(d); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// count is how many ak calls so far start with prefix.
func count(t *testing.T, log, prefix string) int {
	t.Helper()
	b, _ := os.ReadFile(log)
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		if _, args, ok := strings.Cut(l, "\t"); ok && strings.HasPrefix(args, prefix) {
			n++
		}
	}
	return n
}

// assertAllStopped checks that every supervisor, tmux server and hc core the
// run started is gone, and every hc state dir it made, and nothing else.
func assertAllStopped(t *testing.T, dir, xdg string) {
	t.Helper()
	cores := os.Getenv("FAKE_HC_DIR")
	pids := spawned(dir, cores)
	if len(pids) == 0 {
		t.Fatal("the run started no processes")
	}
	deadline := time.Now().Add(5 * time.Second)
	for _, pid := range pids {
		for procAlive(pid) && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if procAlive(pid) {
			b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
			t.Errorf("process %d (%s) still runs", pid, strings.ReplaceAll(string(b), "\x00", " "))
		}
	}
	left, _ := filepath.Glob(filepath.Join(xdg, "herdr-core", "*"))
	if len(left) != 1 || filepath.Base(left[0]) != "ak-00000000" {
		t.Errorf("want only the user's hc state dir left, got %v", left)
	}
}

// startRunner starts the eval command as a process in a group of its own, as a
// shell would, and returns it with its output and a channel of its exit.
func startRunner(t *testing.T, root string, args ...string) (*exec.Cmd, *strings.Builder, chan error) {
	t.Helper()
	out := &strings.Builder{}
	c, exited := launch(t, root, out, args...)
	return c, out, exited
}

// launch starts the eval command with its stdout and stderr on out.
func launch(t *testing.T, root string, out io.Writer, args ...string) (*exec.Cmd, chan error) {
	t.Helper()
	work := filepath.Join(root, "evals", ".work")
	c := exec.Command(os.Args[0], append([]string{"-pack", root, "-ak", "ak", "-work", work, "-label", "test", "-poll", "20ms"}, args...)...)
	c.Env = append(os.Environ(), "EVAL_TEST_MAIN=1")
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Stdout, c.Stderr = out, out
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- c.Wait() }()
	t.Cleanup(func() { syscall.Kill(-c.Process.Pid, syscall.SIGKILL) })
	return c, exited
}

func waitExit(t *testing.T, exited chan error, out *strings.Builder, within time.Duration, code int) {
	t.Helper()
	select {
	case err := <-exited:
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != code {
			t.Fatalf("want exit status %d, got %v\n%s", code, err, out.String())
		}
	case <-time.After(within):
		t.Fatalf("the runner didn't exit within %s:\n%s", within, out.String())
	}
}

func assertNoResult(t *testing.T, root string) {
	t.Helper()
	for _, g := range []string{filepath.Join(root, "evals", "results", "*"), filepath.Join(root, "evals", ".work", "*.json")} {
		if res, _ := filepath.Glob(g); len(res) != 0 {
			t.Errorf("an interrupted run wrote a result: %v", res)
		}
	}
}

// liveTasks waits until n tasks each have a supervisor, a tmux server, an hc
// core and a lane the runner polls.
func liveTasks(t *testing.T, log, dir string, n int, exited chan error, out *strings.Builder) {
	t.Helper()
	cores := os.Getenv("FAKE_HC_DIR")
	waitFor(t, 30*time.Second, fmt.Sprintf("%d live tasks", n), func() bool {
		select {
		case err := <-exited:
			t.Fatalf("the runner exited early: %v\n%s", err, out.String())
		default:
		}
		servers, _ := filepath.Glob(filepath.Join(dir, "*.server"))
		sups, _ := filepath.Glob(filepath.Join(cores, "supervise.*.pid"))
		cs, _ := filepath.Glob(filepath.Join(cores, "xdg", "*.pid"))
		b, _ := os.ReadFile(log)
		return len(servers) == n && len(sups) == n && len(cs) == n && count(t, log, "submit ") == n &&
			strings.Count(string(b), "status -json") >= 2*n
	})
}

func TestSignalStopsEveryLiveTask(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sig   syscall.Signal
		group bool // to the runner's process group, as a Ctrl-C at the terminal
		code  int
	}{
		{"SIGINT to the group", syscall.SIGINT, true, 130},
		{"SIGTERM", syscall.SIGTERM, false, 143},
		{"SIGHUP", syscall.SIGHUP, false, 129},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log, dir, xdg := sessions(t)
			root := packRepo(t, "slow-a", "slow-b", "slow-c")
			c, out, exited := startRunner(t, root, "-parallel", "2")
			liveTasks(t, log, dir, 2, exited, out)
			pid := c.Process.Pid
			if tc.group {
				pid = -pid
			}
			if err := syscall.Kill(pid, tc.sig); err != nil {
				t.Fatal(err)
			}
			waitExit(t, exited, out, 60*time.Second, tc.code)
			assertAllStopped(t, dir, xdg)
			if cancels, submits := count(t, log, "cancel lane-slow-"), count(t, log, "submit "); cancels != 2 || submits != 2 {
				t.Errorf("want both live lanes cancelled and no third task: %d cancels, %d submits", cancels, submits)
			}
			assertNoResult(t, root)
		})
	}
}

// A Ctrl-C that also ends the reader of the runner's piped output, as with
// "eval ... 2>&1 | tee run.log", still stops every live task.
func TestCtrlCWithABrokenOutputPipe(t *testing.T) {
	log, dir, xdg := sessions(t)
	root := packRepo(t, "slow-a", "slow-b")
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c, exited := launch(t, root, pw, "-parallel", "2")
	pw.Close()
	go io.Copy(io.Discard, pr)
	var out strings.Builder
	liveTasks(t, log, dir, 2, exited, &out)
	pr.Close()
	syscall.Kill(-c.Process.Pid, syscall.SIGINT)
	waitExit(t, exited, &out, 60*time.Second, 130)
	assertAllStopped(t, dir, xdg)
	if n := count(t, log, "cancel lane-slow-"); n != 2 {
		t.Errorf("want both live lanes cancelled, got %d", n)
	}
	assertNoResult(t, root)
}

// A second signal cleans up fast, even when a supervisor ignores SIGTERM and
// its own stop would wait 30 seconds before it kills it.
func TestSecondSignalCleansUpAndExits(t *testing.T) {
	log, dir, xdg := sessions(t)
	t.Setenv("FAKE_AK_STUBBORN", "1")
	root := packRepo(t, "slow-a", "slow-b")
	c, out, exited := startRunner(t, root, "-parallel", "2")
	liveTasks(t, log, dir, 2, exited, out)
	syscall.Kill(-c.Process.Pid, syscall.SIGINT)
	waitFor(t, 10*time.Second, "both lanes cancelled", func() bool { return count(t, log, "cancel lane-slow-") == 2 })
	start := time.Now()
	syscall.Kill(-c.Process.Pid, syscall.SIGINT)
	waitExit(t, exited, out, 15*time.Second, 130)
	if took := time.Since(start); took > 12*time.Second {
		t.Errorf("the fast cleanup took %s", took)
	}
	assertAllStopped(t, dir, xdg)
	assertNoResult(t, root)
}

// A Ctrl-C that lands while a task's stop runs doesn't kill that stop.
func TestCtrlCDuringAStopLetsItFinish(t *testing.T) {
	log, dir, xdg := sessions(t)
	t.Setenv("FAKE_HC_SLOW", "1")
	root := packRepo(t, "quick", "slow-a")
	c, out, exited := startRunner(t, root, "-parallel", "2")
	cores := os.Getenv("FAKE_HC_DIR")
	waitFor(t, 30*time.Second, "quick's stop with slow-a live", func() bool {
		m, _ := filepath.Glob(filepath.Join(cores, "stopping.*"))
		return len(m) > 0 && count(t, log, "submit ") == 2
	})
	syscall.Kill(-c.Process.Pid, syscall.SIGINT)
	waitExit(t, exited, out, 60*time.Second, 130)
	assertAllStopped(t, dir, xdg)
	if n := count(t, log, "cancel lane-slow-a"); n != 1 {
		t.Errorf("want slow-a cancelled once, got %d", n)
	}
	assertNoResult(t, root)
}

// runInterrupted runs root's tasks in this process and cancels the run once
// ready says so, then lets go of the fake ak.
func runInterrupted(t *testing.T, cfg Config, log string, ready func() bool) (error, time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type ret struct {
		err error
		end time.Time
	}
	done := make(chan ret, 1)
	go func() {
		_, err := RunContext(ctx, cfg)
		done <- ret{err, time.Now()}
	}()
	waitFor(t, 30*time.Second, "the moment to interrupt", ready)
	// Time the stop from the interrupt, so slow setup on a loaded machine
	// doesn't count against it.
	start := time.Now()
	cancel()
	os.WriteFile(log+".go", nil, 0o644)
	select {
	case r := <-done:
		return r.err, r.end.Sub(start)
	case <-time.After(60 * time.Second):
		t.Fatal("the run didn't end after the interrupt")
	}
	return nil, 0
}

func exists(p string) func() bool {
	return func() bool { _, err := os.Stat(p); return err == nil }
}

// An interrupt during setup starts no supervisor, so there are no sessions
// to stop either.
func TestInterruptDuringSetupStartsNoSupervisor(t *testing.T) {
	log, dir, _ := sessions(t)
	t.Setenv("FAKE_AK_PIN_WAIT", "1")
	root := packRepo(t, "quick")
	err, _ := runInterrupted(t, testConfig(root), log, exists(log+".pinning"))
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("want an interrupted run, got %v", err)
	}
	if n := count(t, log, "supervise"); n != 0 {
		t.Errorf("an interrupted setup went on to start %d supervisors", n)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "tmux.log")); err == nil {
		t.Errorf("an interrupted setup started a supervisor and stopped its sessions:\n%s", b)
	}
}

// An interrupt starts no queued task and no rerun.
func TestInterruptStartsNoMoreTasks(t *testing.T) {
	log := fakePath(t)
	root := packRepo(t, "slow-a", "slow-b")
	cfg := testConfig(root)
	var out strings.Builder
	cfg.Log = &out
	err, _ := runInterrupted(t, cfg, log, func() bool { return count(t, log, "status -json") >= 2 })
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("want an interrupted run, got %v", err)
	}
	if pins, cancels := count(t, log, "skills pin"), count(t, log, "cancel lane-slow-a"); pins != 1 || cancels != 1 {
		t.Errorf("want only slow-a run and cancelled: %d pins, %d cancels\n%s", pins, cancels, out.String())
	}
}

// An interrupt while a supervisor starts stops it at once, not after the
// 30 seconds the runner gives it to come up.
func TestInterruptWhileTheSupervisorStarts(t *testing.T) {
	log := fakePath(t)
	cores := fakeCores(t)
	t.Setenv("AK_SESSION_BACKEND", "hc")
	t.Setenv("FAKE_AK_SLOW_START", "1")
	root := packRepo(t, "quick")
	err, took := runInterrupted(t, testConfig(root), log, exists(log+".starting"))
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("want an interrupted run, got %v", err)
	}
	if took > 10*time.Second {
		t.Errorf("the run took %s to stop a starting supervisor", took)
	}
	if n := count(t, log, "submit "); n != 0 {
		t.Errorf("%d submits after the interrupt", n)
	}
	sups, _ := filepath.Glob(filepath.Join(cores, "supervise.*.pid"))
	cs, _ := filepath.Glob(filepath.Join(cores, "ak-*.pid"))
	if len(sups) != 1 || alive(t, sups[0]) || len(cs) != 0 {
		t.Errorf("want the supervisor gone and its core stopped: supervisors %v, cores %v", sups, cs)
	}
	if dirs, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_STATE_HOME"), "herdr-core", "*")); len(dirs) != 0 {
		t.Errorf("hc state dirs left: %v", dirs)
	}
}

// An interrupt ends an ak call that hangs, not after its 2-minute timeout.
func TestInterruptEndsAHungAkCall(t *testing.T) {
	log := fakePath(t)
	t.Setenv("FAKE_AK_STATUS_HANG", "1")
	root := packRepo(t, "slow-a")
	err, took := runInterrupted(t, testConfig(root), log, func() bool {
		b, _ := os.ReadFile(log + ".hanging")
		return len(b) > 0
	})
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("want an interrupted run, got %v", err)
	}
	if took > 20*time.Second {
		t.Errorf("the run took %s to end a hung ak status", took)
	}
	if n := count(t, log, "cancel lane-slow-a"); n != 1 {
		t.Errorf("want slow-a cancelled once, got %d", n)
	}
	b, _ := os.ReadFile(log + ".hanging")
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Kill(pid, syscall.SIGKILL)
	waitFor(t, 5*time.Second, "the hung call's child to go", func() bool { return !procAlive(pid) })
}

// When hc server stop fails, the core may still run, so its state dir stays.
func TestFailedHcStopKeepsTheStateDir(t *testing.T) {
	fakePath(t)
	fakeCores(t)
	t.Setenv("AK_SESSION_BACKEND", "hc")
	t.Setenv("FAKE_HC_FAIL", "1")
	root := packRepo(t, "quick")
	cfg := testConfig(root)
	var out strings.Builder
	cfg.Log = &out
	if _, err := Run(cfg); err != nil {
		t.Fatal(err)
	}
	if dirs, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_STATE_HOME"), "herdr-core", "ak-*")); len(dirs) != 1 {
		t.Errorf("want the home's state dir kept after a failed stop, got %v", dirs)
	}
	if !strings.Contains(out.String(), "fake hc: cannot reach the core") {
		t.Errorf("the failed stop went unreported:\n%s", out.String())
	}
}

func TestStopReportsAFailedTmuxKill(t *testing.T) {
	fakePath(t)
	bin := t.TempDir()
	write(t, filepath.Join(bin, "tmux"), sessionTmux)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_SESSIONS", t.TempDir())
	t.Setenv("FAKE_TMUX_EXIT", "2")
	root := packRepo(t, "quick")
	cfg := testConfig(root)
	var out strings.Builder
	cfg.Log = &out
	if _, err := Run(cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "kill-server: exit status 2: fake tmux: broken") {
		t.Errorf("a failed tmux kill-server went unreported:\n%s", out.String())
	}
}

func TestHcStateDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct {
		env  []string
		want string
	}{
		{[]string{"A=1"}, filepath.Join(home, ".local", "state")},
		{[]string{"XDG_STATE_HOME=/env"}, "/env"},
		{[]string{"XDG_STATE_HOME=/env", "XDG_STATE_HOME=/ak-hc-env"}, "/ak-hc-env"},
	} {
		if got := hcStateDir(tc.env); got != tc.want {
			t.Errorf("%v: got %q, want %q", tc.env, got, tc.want)
		}
	}
}
