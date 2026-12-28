package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// The skill graph says which skills may run after which. Each registry entry
// is an entry point the captain may start a flow at, a utility callable from
// anywhere, or a node reached through another skill's calls or next. The graph
// records the order the skills' prose already gives. It doesn't enforce it.

// edge is one move after a skill ends: to a skill or "end", on an outcome.
type edge struct {
	To      string `json:"to"`
	On      string `json:"on"`
	Default bool   `json:"default"`
	Carries string `json:"carries"`
}

// outcomes are the words a move's "on" may use. An empty "on" means done.
var outcomes = map[string]bool{"done": true, "approve": true, "changes": true, "split": true, "fail": true}

// artifacts are the words a move's "carries" may use. It's for display only.
var artifacts = map[string]bool{"requirements": true, "plan": true, "tickets": true, "diff": true, "verdict": true, "report": true}

const endNode = "end"

// checkGraph wants every calls and next name registered, every next outcome
// and artifact known, one default per skill and outcome, every move going to
// end or a skill with next of its own, a path to end from every skill with
// next, every called skill in each role that carries its caller, and every
// shipped skill reachable from an entry or a utility.
func checkGraph(reg registry, roles map[string]*role, bad func(string, ...any)) {
	byName := map[string]entry{}
	for _, e := range reg.Skills {
		byName[e.Name] = e
	}
	next := map[string][]edge{}
	broken := map[string]bool{}
	for _, e := range reg.Skills {
		if e.Utility && (e.Entry || len(e.Calls) > 0 || len(e.Next) > 0) {
			bad("%s: a utility can't set entry, calls or next", e.Name)
		}
		checkCalls(e, byName, bad)
		var ok bool
		next[e.Name], ok = decodeNext(e, byName, bad)
		broken[e.Name] = !ok
	}
	checkCallRoles(reg, byName, roles, bad)
	checkReachesEnd(reg, next, broken, bad)
	checkReachable(reg, next, bad)
}

func checkCalls(e entry, byName map[string]entry, bad func(string, ...any)) {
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
	seen := map[edge]bool{}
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
		valid := true
		if m.To != endNode && !registered(byName, m.To) {
			report("%s: next[%d] goes to %q, which is not in the registry or %q", e.Name, i, m.To, endNode)
			valid = false
		} else if m.To != endNode && len(byName[m.To].Next) == 0 {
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
		key := edge{To: m.To, On: m.On}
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

// checkReachesEnd wants a path through next to end from every skill that has
// moves, so a flow never strands the captain at a skill with nowhere to go.
// It skips a skill whose bad moves decodeNext already reported.
func checkReachesEnd(reg registry, next map[string][]edge, broken map[string]bool, bad func(string, ...any)) {
	ends := map[string]bool{endNode: true}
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
			bad("%s: no path through next reaches %s", e.Name, endNode)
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
		if e.Entry {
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
