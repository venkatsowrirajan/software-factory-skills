package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/result"
)

const eps = 1e-9

// Compare checks head against base, harness by harness. Any task that
// finished in base and failed at HEAD is a regression. The eval reruns a
// failed task, so a failure at HEAD means it failed every run. A metric
// regresses when it got worse by more than one lane's worth: 1/checked for
// first pass, 1/lanes for the per-lane ratios, and 1 for rulings, using the
// smaller of the two runs. Blocking findings are noisier than that, so their
// tolerance is the wider of one lane and blockingTol. base is nil for a first release. It returns a
// line per metric and per rerun task for the log, and a line per regression.
func Compare(base, head *result.Result) (report, regressions []string, err error) {
	if head == nil {
		return nil, nil, errors.New("no eval result for HEAD's pack")
	}
	if base == nil {
		for _, name := range names(head.Harness) {
			report = append(report, fmt.Sprintf("%s: no baseline, first pass %s, %d failed", name,
				ratio(head.Harness[name].FirstPass), len(head.Harness[name].Failed)))
			report = append(report, reruns(name, head.Harness[name])...)
		}
		return report, nil, nil
	}
	common := 0
	for _, name := range names(base.Harness, head.Harness) {
		b, h := base.Harness[name], head.Harness[name]
		switch {
		case h == nil:
			report = append(report, name+": no result for HEAD, not compared")
			continue
		case b == nil:
			report = append(report, name+": no baseline, not compared")
			continue
		}
		common++
		report = append(report, fmt.Sprintf("%s failed: %s -> %s", name, list(b.Failed), list(h.Failed)))
		report = append(report, reruns(name, h)...)
		failedBefore := map[string]bool{}
		for _, t := range b.Failed {
			failedBefore[t] = true
		}
		for _, t := range h.Failed {
			if !failedBefore[t] {
				regressions = append(regressions, fmt.Sprintf("%s %s: finished in the baseline, failed %s at HEAD", name, t, runsOf(h, t)))
			}
		}
		for _, m := range []struct {
			name         string
			b, h         *float64
			tol          float64
			higherBetter bool
		}{
			{"first_pass", b.FirstPass, h.FirstPass, one(b.Checked, h.Checked), true},
			{"blocking_per_lane", b.BlockingPerLane, h.BlockingPerLane, blockingTol(b, h), false},
			{"questions_per_lane", b.QuestionsPerLane, h.QuestionsPerLane, one(b.Lanes, h.Lanes), false},
			{"rulings", num(b.Rulings), num(h.Rulings), 1, true},
		} {
			if m.name == "blocking_per_lane" && b.NoReview != h.NoReview {
				report = append(report, name+" blocking_per_lane: not compared, only one run had review on")
				continue
			}
			line := fmt.Sprintf("%s %s: %s -> %s", name, m.name, ratio(m.b), ratio(m.h))
			report = append(report, line)
			if m.b == nil {
				continue
			}
			worse := m.h == nil
			if !worse {
				d := *m.h - *m.b
				if m.higherBetter {
					d = -d
				}
				worse = d > m.tol+eps
			}
			if worse {
				regressions = append(regressions, fmt.Sprintf("%s (more than %s worse)", line, ratio(&m.tol)))
			}
		}
	}
	if common == 0 {
		return report, nil, errors.New("no harness ran in both the baseline and HEAD")
	}
	return report, regressions, nil
}

// reruns is a report line per task of s that ran more than once.
func reruns(harness string, s *result.Score) []string {
	var ts []string
	for t := range s.Runs {
		ts = append(ts, t)
	}
	sort.Strings(ts)
	var out []string
	for _, t := range ts {
		verdict := "passed on a rerun"
		if slices.Contains(s.Failed, t) {
			verdict = "failed " + runsOf(s, t)
		}
		out = append(out, fmt.Sprintf("%s %s: rerun, %s (%s)", harness, t, verdict, strings.Join(s.Runs[t], "; ")))
	}
	return out
}

// runsOf says how many runs of a failed task failed.
func runsOf(s *result.Score, task string) string {
	if n := len(s.Runs[task]); n > 1 {
		return fmt.Sprintf("all %d runs", n)
	}
	return "its only run"
}

func list(ts []string) string {
	if len(ts) == 0 {
		return "none"
	}
	return strings.Join(ts, ", ")
}

// one is one lane's worth of a ratio over n, for the smaller of two runs.
func one(a, b int) float64 {
	n := min(a, b)
	if n == 0 {
		n = max(a, b)
	}
	if n == 0 {
		return 1
	}
	return 1 / float64(n)
}

// blockingTol is two standard deviations of the change in blocking per lane
// between two runs of the same pack, or one lane's worth if that is wider.
// It treats each run's blocking count as Poisson, so its variance is the
// count itself. Runs of one pack have varied by that much: 9, 5 and 9 over
// 11 lanes for 0.4.1.
func blockingTol(b, h *result.Score) float64 {
	tol := one(b.Lanes, h.Lanes)
	if b.Lanes == 0 || h.Lanes == 0 {
		return tol
	}
	lb, lh := float64(b.Lanes), float64(h.Lanes)
	return max(tol, 2*math.Sqrt(float64(b.Blocking)/(lb*lb)+float64(h.Blocking)/(lh*lh)))
}

func num(n int) *float64 {
	f := float64(n)
	return &f
}

func ratio(f *float64) string {
	if f == nil {
		return "none"
	}
	return fmt.Sprintf("%.2f", *f)
}

func names(ms ...map[string]*result.Score) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range ms {
		for k := range m {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}
