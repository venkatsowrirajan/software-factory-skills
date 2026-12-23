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

func TestComparePassesWithinOneTask(t *testing.T) {
	c := score()
	c.FirstPasses, c.Blocking, c.Questions, c.Rulings, c.Failed = 7, 4, 2, 3, []string{"a", "b"}
	c.Fill()
	report, regs, err := Compare(res(map[string]*result.Score{"copilot": score()}), res(map[string]*result.Score{"copilot": c}))
	if err != nil || len(regs) != 0 {
		t.Fatalf("one task's worth on every metric must pass: %v %v\n%s", err, regs, strings.Join(report, "\n"))
	}
}

func TestCompareFlagsEachMetric(t *testing.T) {
	for metric, worse := range map[string]func(s *result.Score){
		"first_pass":         func(s *result.Score) { s.FirstPasses = 6 },
		"blocking_per_lane":  func(s *result.Score) { s.Blocking = 5 },
		"questions_per_lane": func(s *result.Score) { s.Questions = 3 },
		"rulings":            func(s *result.Score) { s.Rulings = 2 },
		"failed":             func(s *result.Score) { s.Failed = []string{"a", "b", "c"} },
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
