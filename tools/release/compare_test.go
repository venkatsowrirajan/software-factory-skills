package main

import (
	"strings"
	"testing"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/result"
)

// score is ten lanes: 8 first passes of 10 checked, 3 blocking findings, 1
// question, 4 rulings and one failed task.
func score() *result.Score {
	s := &result.Score{Tasks: 10, Lanes: 10, Checked: 10, FirstPasses: 8, Blocking: 3, Questions: 1, Rulings: 4,
		Failed: []string{"a"}}
	s.Fill()
	return s
}

func res(scores map[string]*result.Score) *result.Result {
	return &result.Result{Pack: "p", Harness: scores}
}

func TestComparePassesWithinOneLane(t *testing.T) {
	c := score()
	c.FirstPasses, c.Blocking, c.Questions, c.Rulings = 7, 4, 2, 3
	c.Fill()
	report, regs, err := Compare(res(map[string]*result.Score{"copilot": score()}), res(map[string]*result.Score{"copilot": c}))
	if err != nil || len(regs) != 0 {
		t.Fatalf("one lane's worth on every metric must pass: %v %v\n%s", err, regs, strings.Join(report, "\n"))
	}
}

func TestCompareFlagsEveryNewlyFailedTask(t *testing.T) {
	// One new failure is enough, even with another task fixed so the count
	// stays the same.
	c := score()
	c.Failed = []string{"b"}
	c.Fill()
	report, regs, err := Compare(res(map[string]*result.Score{"copilot": score()}), res(map[string]*result.Score{"copilot": c}))
	if err != nil || len(regs) != 1 || regs[0] != "copilot b: finished in the baseline, failed its only run at HEAD" {
		t.Fatalf("want one regression for b, got %v %v", regs, err)
	}
	if !strings.Contains(strings.Join(report, "\n"), "copilot failed: a -> b") {
		t.Errorf("report:\n%s", strings.Join(report, "\n"))
	}
}

func TestCompareAbsorbsATaskThatPassesOnARerun(t *testing.T) {
	c := score()
	c.Runs = map[string][]string{"b": {"timed out after 20 min", "passed"}}
	c.Fill()
	report, regs, err := Compare(res(map[string]*result.Score{"copilot": score()}), res(map[string]*result.Score{"copilot": c}))
	if err != nil || len(regs) != 0 {
		t.Fatalf("a task that passed on a rerun must pass: %v %v", regs, err)
	}
	want := "copilot b: rerun, passed on a rerun (timed out after 20 min; passed)"
	if !strings.Contains(strings.Join(report, "\n"), want) {
		t.Errorf("report has no %q:\n%s", want, strings.Join(report, "\n"))
	}
}

func TestCompareFlagsATaskThatFailsEveryRun(t *testing.T) {
	c := score()
	c.Failed = []string{"a", "b"}
	c.Runs = map[string][]string{"b": {"lane failed", "lane failed", "lane parked blocked"}}
	c.Fill()
	report, regs, err := Compare(res(map[string]*result.Score{"copilot": score()}), res(map[string]*result.Score{"copilot": c}))
	if err != nil || len(regs) != 1 || regs[0] != "copilot b: finished in the baseline, failed all 3 runs at HEAD" {
		t.Fatalf("want one regression for b, got %v %v", regs, err)
	}
	if !strings.Contains(strings.Join(report, "\n"), "copilot b: rerun, failed all 3 runs (lane failed; lane failed; lane parked blocked)") {
		t.Errorf("report:\n%s", strings.Join(report, "\n"))
	}
}

func TestCompareFlagsEachMetric(t *testing.T) {
	for metric, worse := range map[string]func(s *result.Score){
		"first_pass":         func(s *result.Score) { s.FirstPasses = 6 },
		"blocking_per_lane":  func(s *result.Score) { s.Blocking = 12 },
		"questions_per_lane": func(s *result.Score) { s.Questions = 3 },
		"rulings":            func(s *result.Score) { s.Rulings = 2 },
	} {
		c := score()
		worse(c)
		c.Fill()
		_, regs, err := Compare(res(map[string]*result.Score{"copilot": score()}), res(map[string]*result.Score{"copilot": c}))
		if err != nil || len(regs) != 1 || !strings.Contains(regs[0], "copilot "+metric) {
			t.Errorf("%s: want one regression on it, got %v %v", metric, regs, err)
		}
	}
}

func TestCompareTakesTheSmallerRunsTolerance(t *testing.T) {
	// With 5 lanes a task is worth 0.2, so 0.8 to 0.6 is within it, and 0.8
	// to 0.4 isn't.
	b := &result.Score{Lanes: 5, Checked: 5, FirstPasses: 4}
	b.Fill()
	for passes, want := range map[int]int{3: 0, 2: 1} {
		c := &result.Score{Lanes: 5, Checked: 5, FirstPasses: passes}
		c.Fill()
		_, regs, _ := Compare(res(map[string]*result.Score{"copilot": b}), res(map[string]*result.Score{"copilot": c}))
		if len(regs) != want {
			t.Errorf("%d of 5: regressions %v, want %d", passes, regs, want)
		}
	}
}

func TestCompareFlagsAMetricThatStoppedBeingMeasured(t *testing.T) {
	c := &result.Score{Tasks: 10, Lanes: 10, Rulings: 4, Failed: []string{"a"}}
	c.Fill()
	_, regs, err := Compare(res(map[string]*result.Score{"copilot": score()}), res(map[string]*result.Score{"copilot": c}))
	if err != nil || len(regs) != 1 || !strings.Contains(regs[0], "first_pass") {
		t.Fatalf("no checks ran at HEAD: want a first_pass regression, got %v %v", regs, err)
	}
}

func TestCompareFirstRelease(t *testing.T) {
	report, regs, err := Compare(nil, res(map[string]*result.Score{"copilot": score()}))
	if err != nil || len(regs) != 0 || !strings.Contains(strings.Join(report, "\n"), "no baseline") {
		t.Fatalf("first release: %v %v %v", report, regs, err)
	}
}

func TestCompareNeedsAResultAndACommonHarness(t *testing.T) {
	if _, _, err := Compare(res(map[string]*result.Score{"copilot": score()}), nil); err == nil {
		t.Error("no result for HEAD: want an error")
	}
	_, _, err := Compare(res(map[string]*result.Score{"claude": score()}), res(map[string]*result.Score{"copilot": score()}))
	if err == nil || !strings.Contains(err.Error(), "no harness") {
		t.Errorf("no harness in common: want an error, got %v", err)
	}
}

func TestCompareSkipsAHarnessOnlyOneSideRan(t *testing.T) {
	report, regs, err := Compare(res(map[string]*result.Score{"copilot": score(), "claude": score()}),
		res(map[string]*result.Score{"copilot": score()}))
	if err != nil || len(regs) != 0 || !strings.Contains(strings.Join(report, "\n"), "claude: no result for HEAD, not compared") {
		t.Fatalf("%v %v\n%s", regs, err, strings.Join(report, "\n"))
	}
}

func TestCompareSkipsBlockingWhenOnlyOneSideReviewed(t *testing.T) {
	b := score()
	b.Blocking, b.NoReview = 0, true
	b.Fill()
	h := score()
	h.Blocking, h.FirstPasses = 5, 2
	h.Fill()
	report, regs, err := Compare(res(map[string]*result.Score{"copilot": b}), res(map[string]*result.Score{"copilot": h}))
	if err != nil || len(regs) != 1 || !strings.Contains(regs[0], "first_pass") {
		t.Fatalf("want only the first_pass regression, got %v %v", regs, err)
	}
	if !strings.Contains(strings.Join(report, "\n"), "copilot blocking_per_lane: not compared, only one run had review on") {
		t.Errorf("report:\n%s", strings.Join(report, "\n"))
	}
}

func TestCompareBlockingToleratesRunToRunNoise(t *testing.T) {
	// Runs of the v0.4.0 pack had 5, 7 and 7 blocking findings over 11 lanes
	// and runs of the 0.4.1 pack had 9, 5 and 9, so any pair of them is
	// noise. A jump far past that spread is a regression.
	for _, c := range []struct {
		base, head int
		refuse     bool
	}{
		{5, 9, false}, {5, 5, false}, {7, 9, false}, {7, 5, false},
		{0, 1, false},
		{5, 16, true}, {7, 20, true}, {0, 6, true},
	} {
		b := &result.Score{Lanes: 11, Blocking: c.base}
		b.Fill()
		h := &result.Score{Lanes: 11, Blocking: c.head}
		h.Fill()
		_, regs, err := Compare(res(map[string]*result.Score{"copilot": b}), res(map[string]*result.Score{"copilot": h}))
		if err != nil || (len(regs) != 0) != c.refuse {
			t.Errorf("%d -> %d of 11 lanes: regressions %v %v, want refuse=%v", c.base, c.head, regs, err, c.refuse)
		}
	}
}
