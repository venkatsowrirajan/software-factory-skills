package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// The skill graph says which skills may run after which. Each registry entry
// is an entry point the captain may start a flow at, a utility callable from
// anywhere, or a node reached through another skill's calls or next. Nothing
// enforces the graph. docs/registry.md says what each field means.

// edge is one move after a skill ends: to a skill or a terminal, on an
// outcome. The registry's round_limit caps every move that can repeat, such as
// review back to pr-fix. A move may override it with its own limit and
// on_limit.
type edge struct {
	To      string `json:"to"`
	On      string `json:"on"`
	Default bool   `json:"default"`
	Carries string `json:"carries"`
	Limit   *int   `json:"limit"`
	OnLimit string `json:"on_limit"`
	index   int    // position in the skill's next list, for messages
}

// roundLimit is the registry's cap on how many times a move that can repeat
// runs, and what happens when it's hit.
type roundLimit struct {
	Rounds  int    `json:"rounds"`
	OnLimit string `json:"on_limit"`
}

// outcomes are the words a move's "on" may use. An empty "on" means done.
var outcomes = map[string]bool{"done": true, "approve": true, "changes": true, "split": true, "fail": true, "ask_user": true}

// triggers are the kinds of work an entry's "on" may name. Each one starts a
// flow at exactly one entry.
var triggers = map[string]bool{
	"feature_request": true, "idea": true, "requirements": true, "multi_pr_plan": true,
	"clear_change": true, "cleanup": true, "bug": true, "question": true, "main_ci_failure": true,
	"pr_ci_failure": true, "pr_conflict": true, "pr_review_comments": true, "pr_review": true,
	"voice_profile": true,
}

// limitActions are the words on_limit may use: what happens when a capped
// move has run limit times.
var limitActions = map[string]bool{"ask_user": true}

// lensWhens are the words a lens's "when" may use.
var lensWhens = map[string]bool{"requested": true}

// artifacts are the words a move's "carries" may use. It's for display only.
var artifacts = map[string]bool{"requirements": true, "plan": true, "tickets": true, "diff": true, "verdict": true, "report": true}

const endNode = "end"

// terminals end a flow: end when the work is done, user when the decision
// goes back to the user.
var terminals = map[string]bool{endNode: true, "user": true}

const voiceSkillName = "write-like-me"

// checkGraph wants every calls and next name registered, every entry trigger,
// next outcome, artifact, on_limit and lens word known, each trigger on one
// entry, one default per skill and outcome, every move going to a terminal or
// a skill with next of its own, a path to a terminal from every skill with
// next, every lens ref inside its skill, every prose skill calling the voice
// skill, every called skill in each role that carries its caller, and every
// shipped skill reachable from an entry or a utility.
func checkGraph(root string, reg registry, roles map[string]*role, bad func(string, ...any)) {
	byName := map[string]entry{}
	for _, e := range reg.Skills {
		byName[e.Name] = e
	}
	next := map[string][]edge{}
	broken := map[string]bool{}
	startedBy := map[string]string{}
	for _, e := range reg.Skills {
		if e.Utility && (e.Entry != nil || len(e.Calls) > 0 || len(e.Next) > 0 || len(e.Lenses) > 0) {
			bad("%s: a utility can't set entry, calls, next or lenses", e.Name)
		}
		checkEntry(e, startedBy, bad)
		checkLenses(root, e, bad)
		checkCalls(e, byName, bad)
		var ok bool
		next[e.Name], ok = decodeNext(e, byName, bad)
		broken[e.Name] = !ok
	}
	checkCallRoles(reg, byName, roles, bad)
	checkRoundLimits(reg, next, bad)
	checkReachesEnd(reg, next, broken, bad)
	checkReachable(reg, next, bad)
}

// checkEntry wants an entry's triggers known, listed once and claimed by no
// other entry. startedBy maps each trigger seen so far to its entry.
func checkEntry(e entry, startedBy map[string]string, bad func(string, ...any)) {
	if e.Entry == nil {
		return
	}
	if len(e.Entry.On) == 0 {
		bad("%s: entry has no trigger in on", e.Name)
	}
	seen := map[string]bool{}
	for _, t := range e.Entry.On {
		switch {
		case seen[t]:
			bad("%s: entry lists trigger %s twice", e.Name, t)
		case !triggers[t]:
			bad("%s: entry trigger %q is not one of %s", e.Name, t, words(triggers))
		case startedBy[t] != "":
			bad("trigger %s starts both %s and %s", t, startedBy[t], e.Name)
		default:
			startedBy[t] = e.Name
		}
		seen[t] = true
	}
}

// checkLenses wants each lens named once, with a known when and a ref to a
// file inside the skill's own dir.
func checkLenses(root string, e entry, bad func(string, ...any)) {
	seen := map[string]bool{}
	for _, l := range e.Lenses {
		if seen[l.Name] {
			bad("%s: lens %s listed twice", e.Name, l.Name)
			continue
		}
		seen[l.Name] = true
		if !lensWhens[l.When] {
			bad("%s: lens %s: when %q is not one of %s", e.Name, l.Name, l.When, words(lensWhens))
		}
		ref := filepath.ToSlash(filepath.Clean(l.Ref))
		if l.Ref == "" || filepath.IsAbs(l.Ref) || ref == ".." || strings.HasPrefix(ref, "../") {
			bad("%s: lens %s: ref %q must stay inside the skill dir", e.Name, l.Name, l.Ref)
			continue
		}
		path := filepath.ToSlash(filepath.Join("plugins", e.Plugin, "skills", e.Name, ref))
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			bad("%s: lens %s: %s does not exist", e.Name, l.Name, path)
		}
	}
}

// checkCalls wants every call registered, listed once and not to the caller
// itself, and a skill that writes prose to call the voice skill.
func checkCalls(e entry, byName map[string]entry, bad func(string, ...any)) {
	if e.WritesProse && !slices.Contains(e.Calls, voiceSkillName) {
		bad("%s: writes prose but calls doesn't list %s", e.Name, voiceSkillName)
	}
	seen := map[string]bool{}
	for _, c := range e.Calls {
		switch {
		case seen[c]:
			bad("%s: calls %s twice", e.Name, c)
		case c == e.Name:
			bad("%s: calls itself", e.Name)
		case !registered(byName, c):
			bad("%s: calls %s, which is not in the registry", e.Name, c)
		}
		seen[c] = true
	}
}

// decodeNext decodes e's moves strictly, reports the bad ones and returns the
// rest with an empty "on" filled in as done. ok is false when it reported any.
func decodeNext(e entry, byName map[string]entry, bad func(string, ...any)) (moves []edge, ok bool) {
	ok = true
	report := func(format string, a ...any) {
		bad(format, a...)
		ok = false
	}
	seen := map[[2]string]bool{}
	defaults := map[string]int{}
	sizes := map[string]int{}
	for i, raw := range e.Next {
		var m edge
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			report("%s: next[%d]: %v", e.Name, i, err)
			continue
		}
		if m.On == "" {
			m.On = "done"
		}
		m.index = i
		valid := true
		if !terminals[m.To] && !registered(byName, m.To) {
			report("%s: next[%d] goes to %q, which is not a registered skill, \"end\" or \"user\"", e.Name, i, m.To)
			valid = false
		} else if !terminals[m.To] && len(byName[m.To].Next) == 0 {
			// A called skill returns to its caller, so a move into one
			// leaves the flow nowhere to go.
			report("%s: next[%d] goes to %s, which has no next of its own", e.Name, i, m.To)
		}
		if !outcomes[m.On] {
			report("%s: next[%d]: on %q is not one of %s", e.Name, i, m.On, words(outcomes))
			valid = false
		}
		if m.Carries != "" && !artifacts[m.Carries] {
			report("%s: next[%d]: carries %q is not one of %s", e.Name, i, m.Carries, words(artifacts))
		}
		switch {
		case m.Limit == nil && m.OnLimit != "":
			report("%s: next[%d]: on_limit needs a limit", e.Name, i)
		case m.Limit == nil:
		case *m.Limit < 1:
			report("%s: next[%d]: limit must be at least 1", e.Name, i)
		case m.OnLimit == "":
			report("%s: next[%d]: limit needs an on_limit", e.Name, i)
		case !limitActions[m.OnLimit]:
			report("%s: next[%d]: on_limit %q is not one of %s", e.Name, i, m.OnLimit, words(limitActions))
		}
		key := [2]string{m.To, m.On}
		if seen[key] {
			report("%s: next lists %s on %s twice", e.Name, m.To, m.On)
		}
		seen[key] = true
		sizes[m.On]++
		if m.Default {
			defaults[m.On]++
		}
		if valid {
			moves = append(moves, m)
		}
	}
	ons := make([]string, 0, len(sizes))
	for on := range sizes {
		ons = append(ons, on)
	}
	sort.Strings(ons)
	for _, on := range ons {
		n := sizes[on]
		switch {
		case defaults[on] > 1:
			report("%s: %d defaults on %s, want one", e.Name, defaults[on], on)
		case defaults[on] == 0 && n > 1:
			report("%s: %d moves on %s and none is the default", e.Name, n, on)
		}
	}
	return moves, ok
}

// checkCallRoles wants each skill a caller calls in every role that carries
// the caller, since a call runs in the caller's session. checkCalls reports
// unregistered and repeated calls.
func checkCallRoles(reg registry, byName map[string]entry, roles map[string]*role, bad func(string, ...any)) {
	names := make([]string, 0, len(roles))
	for name := range roles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		r := roles[name]
		if r == nil {
			continue
		}
		in := map[string]bool{}
		for _, s := range r.Skills {
			in[s] = true
		}
		for _, e := range reg.Skills {
			if !in[e.Name] {
				continue
			}
			seen := map[string]bool{}
			for _, c := range e.Calls {
				if !in[c] && registered(byName, c) && !seen[c] {
					bad("role %s: %s calls %s, which is not in the role", name, e.Name, c)
				}
				seen[c] = true
			}
		}
	}
}

// checkRoundLimits wants a valid round_limit when any move can repeat, and a
// move's own limit only on a move that can. A move repeats when its target can
// lead back to its source through next.
func checkRoundLimits(reg registry, next map[string][]edge, bad func(string, ...any)) {
	var loop string
	for _, e := range reg.Skills {
		for _, m := range next[e.Name] {
			repeats := leadsTo(next, m.To, e.Name)
			if repeats && loop == "" {
				loop = e.Name + " -> " + m.To
			}
			if m.Limit != nil && !repeats {
				bad("%s: next[%d]: limit is set, but %s -> %s never repeats", e.Name, m.index, e.Name, m.To)
			}
		}
	}
	if len(reg.RoundLimit) == 0 {
		if loop != "" {
			bad("registry.json: no round_limit, but %s repeats", loop)
		}
		return
	}
	var rl roundLimit
	dec := json.NewDecoder(bytes.NewReader(reg.RoundLimit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rl); err != nil {
		bad("registry.json: round_limit: %v", err)
		return
	}
	if rl.Rounds < 1 {
		bad("registry.json: round_limit: rounds must be at least 1")
	}
	if !limitActions[rl.OnLimit] {
		bad("registry.json: round_limit: on_limit %q is not one of %s", rl.OnLimit, words(limitActions))
	}
}

// leadsTo reports whether a path through next goes from skill from to skill to.
func leadsTo(next map[string][]edge, from, to string) bool {
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if s == to {
			return true
		}
		for _, m := range next[s] {
			if !seen[m.To] {
				seen[m.To] = true
				queue = append(queue, m.To)
			}
		}
	}
	return false
}

// checkReachesEnd wants a path through next to a terminal from every skill
// that has moves, so a flow never strands the captain at a skill with nowhere
// to go. It skips a skill whose bad moves decodeNext already reported.
func checkReachesEnd(reg registry, next map[string][]edge, broken map[string]bool, bad func(string, ...any)) {
	ends := map[string]bool{}
	for t := range terminals {
		ends[t] = true
	}
	for grew := true; grew; {
		grew = false
		for s, moves := range next {
			for _, m := range moves {
				if !ends[s] && ends[m.To] {
					ends[s], grew = true, true
				}
			}
		}
	}
	for _, e := range reg.Skills {
		if len(e.Next) > 0 && !ends[e.Name] && !broken[e.Name] {
			bad("%s: no path through next reaches end or user", e.Name)
		}
	}
}

// checkReachable wants every shipped skill to be an entry, a utility, or
// reached from an entry through calls and next.
func checkReachable(reg registry, next map[string][]edge, bad func(string, ...any)) {
	calls := map[string][]string{}
	var queue []string
	reached := map[string]bool{}
	for _, e := range reg.Skills {
		calls[e.Name] = e.Calls
		if e.Entry != nil {
			reached[e.Name] = true
			queue = append(queue, e.Name)
		}
	}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		targets := append([]string{}, calls[s]...)
		for _, m := range next[s] {
			targets = append(targets, m.To)
		}
		for _, t := range targets {
			if !reached[t] {
				reached[t] = true
				queue = append(queue, t)
			}
		}
	}
	for _, e := range reg.Skills {
		if !e.Unshipped && !e.Utility && !reached[e.Name] {
			bad("%s: not in the skill graph; mark it entry or utility, or reach it from an entry through calls or next", e.Name)
		}
	}
}

func words(set map[string]bool) string {
	ws := make([]string, 0, len(set))
	for w := range set {
		ws = append(ws, w)
	}
	sort.Strings(ws)
	return fmt.Sprint(ws)
}
