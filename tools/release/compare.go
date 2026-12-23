package main

import (
	"errors"
	"fmt"
	"sort"

	"github.com/venkatsowrirajan/software-factory-skills/tools/internal/result"
)

const eps = 1e-9

// Compare checks head against base, harness by harness. A metric regresses
// when it got worse by more than one task's worth: 1/checked for first pass,
// 1/lanes for the per-lane ratios, and 1 for rulings and failed tasks, using
// the smaller of the two runs. base is nil for a first release. It returns
// a line per metric for the log and a line per regression.
func Compare(base, head *result.Result) (report, regressions []string, err error) {
	if head == nil {
		return nil, nil, errors.New("no eval result for HEAD's pack")
	}
	if base == nil {
		for _, name := range names(head.Harness) {
			report = append(report, fmt.Sprintf("%s: no baseline, first pass %s, %d failed", name,
				ratio(head.Harness[name].FirstPass), len(head.Harness[name].Failed)))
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
		for _, m := range []struct {
			name         string
			b, h         *float64
			tol          float64
			higherBetter bool
		}{
			{"first_pass", b.FirstPass, h.FirstPass, one(b.Checked, h.Checked), true},
			{"blocking_per_lane", b.BlockingPerLane, h.BlockingPerLane, one(b.Lanes, h.Lanes), false},
			{"questions_per_lane", b.QuestionsPerLane, h.QuestionsPerLane, one(b.Lanes, h.Lanes), false},
			{"rulings", num(b.Rulings), num(h.Rulings), 1, true},
			{"failed", num(len(b.Failed)), num(len(h.Failed)), 1, false},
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

// one is one task's worth of a ratio over n, for the smaller of two runs.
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
