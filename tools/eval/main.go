// Command eval gives each eval task to a real worker through agent-kernel and
// scores what the workers did.
//
//	go run ./tools/eval -pack . -harness copilot|claude|both
//
// Each task runs in a throwaway kernel home under -work, with the pack's
// committed HEAD pinned, and the result goes to evals/results/<label>.json.
// With -check it only validates the tasks.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	pack := flag.String("pack", ".", "a checkout of the skills repo; its committed HEAD is the pack that runs")
	harness := flag.String("harness", "copilot", "copilot, claude or both")
	only := flag.String("only", "", "comma-separated task ids to run (default: all)")
	ak := flag.String("ak", "ak", "the ak binary")
	work := flag.String("work", "", "where the throwaway kernel homes go (default <pack>/evals/.work)")
	out := flag.String("out", "", "the result file (default <pack>/evals/results/<label>.json)")
	label := flag.String("label", "", "the result's version (default the commit's first 12 characters)")
	parallel := flag.Int("parallel", 2, "tasks at once, each with a supervisor of its own")
	poll := flag.Duration("poll", 10*time.Second, "how often to read each lane's status")
	keep := flag.Bool("keep", false, "keep each task's kernel home and checkout")
	noReview := flag.Bool("no-review", false, "submit every task without a review (reviews run on Claude Code, so a run with no Claude login needs this)")
	check := flag.Bool("check", false, "only validate the tasks")
	flag.Parse()

	if *check {
		tasks, err := LoadTasks(*pack)
		if err != nil {
			fail(err)
		}
		fmt.Printf("eval: %d tasks ok\n", len(tasks))
		return
	}
	var hs []string
	switch *harness {
	case "copilot", "claude":
		hs = []string{*harness}
	case "both":
		hs = []string{"copilot", "claude"}
	default:
		fail(fmt.Errorf("-harness %q: want copilot, claude or both", *harness))
	}
	if *work == "" {
		*work = filepath.Join(*pack, "evals", ".work")
	}
	var ids []string
	if *only != "" {
		ids = strings.Split(*only, ",")
	}
	res, err := Run(Config{Pack: *pack, Harnesses: hs, Only: ids, AK: *ak, Work: *work, Out: *out, Label: *label,
		Parallel: *parallel, Poll: *poll, Minute: time.Minute, Keep: *keep, NoReview: *noReview, Log: os.Stderr})
	if res != nil {
		for _, h := range hs {
			s := res.Harness[h]
			fmt.Printf("%s: %d tasks, %d lanes, first pass %s, blocking/lane %s, questions/lane %s, %d rulings, failed %v, infrastructure %v\n",
				h, s.Tasks, s.Lanes, ratio(s.FirstPass), ratio(s.BlockingPerLane), ratio(s.QuestionsPerLane), s.Rulings, s.Failed, s.Infra)
			for _, t := range sortedKeys(s.Runs) {
				fmt.Printf("  %s ran %d times: %s\n", t, len(s.Runs[t]), strings.Join(s.Runs[t], "; "))
			}
		}
	}
	if err != nil {
		fail(err)
	}
}

func ratio(f *float64) string {
	if f == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f", *f)
}

func sortedKeys(m map[string][]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "eval:", err)
	os.Exit(1)
}
