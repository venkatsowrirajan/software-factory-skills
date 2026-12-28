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
// and artifact known, one default per skill and outcome, a path to end from
// every skill with next, every called skill in each role that carries its
// caller, and every shipped skill reachable from an entry or a utility.
func checkGraph(reg registry, roles map[string]*role, bad func(string, ...any)) {
	byName := map[string]entry{}
	for _, e := range reg.Skills {
		byName[e.Name] = e
	}
	next := map[string][]edge{}
	for _, e := range reg.Skills {
		if e.Utility && (e.Entry || len(e.Calls) > 0 || len(e.Next) > 0) {
			bad("%s: a utility can't set entry, calls or next", e.Name)
		}
		checkCalls(e, byName, bad)
		next[e.Name] = decodeNext(e, byName, bad)
	}
	checkCallRoles(reg, roles, bad)
	checkReachesEnd(reg, next, bad)
	checkReachable(reg, next, bad)
}

func checkCalls(e entry, byName map[string]entry, bad func(string, ...any)) {
	seen := map[string]bool{}
	for _, c := range e.Calls {
		switch {
		case c == e.Name:
			bad("%s: calls itself", e.Name)
		case !registered(byName, c):
			bad("%s: calls %s, which is not in the registry", e.Name, c)
		case seen[c]:
			bad("%s: calls %s twice", e.Name, c)
		}
		seen[c] = true
	}
}

// decodeNext decodes e's moves strictly, reports the bad ones and returns the
// rest with an empty "on" filled in as done.
func decodeNext(e entry, byName map[string]entry, bad func(string, ...any)) []edge {
	var moves []edge
	seen := map[edge]bool{}
	defaults := map[string]int{}
	sizes := map[string]int{}
	for i, raw := range e.Next {
		var m edge
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			bad("%s: next[%d]: %v", e.Name, i, err)
			continue
		}
		if m.On == "" {
			m.On = "done"
		}
		ok := true
		if m.To != endNode && !registered(byName, m.To) {
			bad("%s: next[%d] goes to %q, which is not in the registry or %q", e.Name, i, m.To, endNode)
			ok = false
		}
		if !outcomes[m.On] {
			bad("%s: next[%d]: on %q is not one of %s", e.Name, i, m.On, words(outcomes))
			ok = false
		}
		if m.Carries != "" && !artifacts[m.Carries] {
			bad("%s: next[%d]: carries %q is not one of %s", e.Name, i, m.Carries, words(artifacts))
		}
		key := edge{To: m.To, On: m.On}
		if seen[key] {
			bad("%s: next lists %s on %s twice", e.Name, m.To, m.On)
		}
		seen[key] = true
		sizes[m.On]++
		if m.Default {
			defaults[m.On]++
		}
		if ok {
			moves = append(moves, m)
		}
	}
	for on, n := range sizes {
		switch {
		case defaults[on] > 1:
			bad("%s: %d defaults on %s, want one", e.Name, defaults[on], on)
		case defaults[on] == 0 && n > 1:
			bad("%s: %d moves on %s and none is the default", e.Name, n, on)
		}
	}
	return moves
}

// checkCallRoles wants each skill a caller calls in every role that carries
// the caller, since a call runs in the caller's session.
func checkCallRoles(reg registry, roles map[string]*role, bad func(string, ...any)) {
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
			for _, c := range e.Calls {
				if !in[c] {
					bad("role %s: %s calls %s, which is not in the role", name, e.Name, c)
				}
			}
		}
	}
}

// checkReachesEnd wants a path through next to end from every skill that has
// moves, so a flow never strands the captain at a skill with nowhere to go.
func checkReachesEnd(reg registry, next map[string][]edge, bad func(string, ...any)) {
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
		if len(e.Next) > 0 && !ends[e.Name] {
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
