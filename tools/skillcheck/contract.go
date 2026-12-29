package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// contractJSON is agent-kernel's skills pack contract, the output of
// `ak skills contract -json` at the kernel commit contract/README.md names.
//
//go:embed contract/contract.json
var contractJSON []byte

// kernelContract holds the parts of the contract skillcheck reads.
type kernelContract struct {
	Contract int `json:"contract"`
	Roles    []struct {
		Role  string   `json:"role"`
		Lanes []string `json:"lanes"`
	} `json:"roles"`
	Starts []struct {
		Context  string   `json:"context"`
		Lane     string   `json:"lane"`
		Triggers []string `json:"triggers"`
		Skill    string   `json:"skill"`
	} `json:"starts"`
	Graph struct {
		Version    int             `json:"version"`
		Schema     json.RawMessage `json:"schema"`
		OnLimit    []string        `json:"on_limit"`
		LaneStates []string        `json:"lane_states"`
		Guards     []string        `json:"guards"`
		Terminals  []string        `json:"terminals"`
	} `json:"graph"`
	WorkerTools  map[string][]struct{ Name string } `json:"worker_tools"`
	CaptainTools []string                           `json:"captain_tools"`
	Verdict      struct {
		Schema     int             `json:"schema"`
		Fence      string          `json:"fence"`
		JSONSchema json.RawMessage `json:"json_schema"`
	} `json:"verdict"`
}

// kernel is the vendored contract. A bad vendored file is a build mistake,
// so it panics.
var kernel = func() kernelContract {
	var c kernelContract
	if err := json.Unmarshal(contractJSON, &c); err != nil {
		panic(fmt.Sprintf("contract/contract.json: %v", err))
	}
	if c.Contract != 1 || c.Graph.Version != 1 || c.Verdict.Schema != 1 {
		panic(fmt.Sprintf("contract/contract.json: contract %d, graph %d, verdict schema %d; skillcheck reads 1, 1 and 1",
			c.Contract, c.Graph.Version, c.Verdict.Schema))
	}
	return c
}()

// captainRole is the role whose skills the captain loads. The contract gives
// it the captain MCP server's tools, not a lane kind's.
const captainRole = "captain"

// checkContract holds the pack to the kernel's contract: registry.json's
// graph matches the graph v1 schema, every start context starts the skill
// the kernel starts it with, and every kernel tool a skill names is one the
// roles that carry it get. graphOK says checkGraph found no problem. When it found
// one, the schema would only repeat it less clearly.
func checkContract(root string, reg registry, roles map[string]*role, graphOK bool, bad func(string, ...any)) {
	if raw, err := os.ReadFile(filepath.Join(root, "registry.json")); err == nil && graphOK {
		if err := validateJSON(kernel.Graph.Schema, raw); err != nil {
			bad("registry.json: fails the kernel's graph v1 schema: %v", err)
		}
	}
	checkStarts(reg, roles, bad)
	checkToolNames(root, reg, roles, bad)
}

// checkStarts wants the skill the kernel starts each start context with to
// be registered, in a role the context's lane kind loads, and an entry on
// every trigger the contract gives the context. checkEntry already refuses
// a trigger on two entries, so a trigger on the wrong skill fails here.
func checkStarts(reg registry, roles map[string]*role, bad func(string, ...any)) {
	for _, s := range kernel.Starts {
		var e *entry
		for i := range reg.Skills {
			if reg.Skills[i].Name == s.Skill {
				e = &reg.Skills[i]
			}
		}
		if e == nil {
			bad("kernel start %s: the kernel starts %s, which is not registered", s.Context, s.Skill)
			continue
		}
		var laneRoles []string
		inRole := false
		for _, r := range kernel.Roles {
			if slices.Contains(r.Lanes, s.Lane) {
				laneRoles = append(laneRoles, r.Role)
				if pr := roles[r.Role]; pr != nil && slices.Contains(pr.Skills, s.Skill) {
					inRole = true
				}
			}
		}
		if !inRole {
			bad("kernel start %s: %s is in no role a %s lane loads (%s)", s.Context, s.Skill, s.Lane, strings.Join(laneRoles, ", "))
		}
		for _, t := range s.Triggers {
			if e.Entry != nil && slices.Contains(e.Entry.On, t) {
				continue
			}
			var others []string
			for _, o := range reg.Skills {
				if o.Entry != nil && slices.Contains(o.Entry.On, t) {
					others = append(others, o.Name)
				}
			}
			if len(others) == 0 {
				others = []string{"no skill"}
			}
			bad("kernel start %s: trigger %s starts %s, but the kernel starts %s", s.Context, t, strings.Join(others, ", "), s.Skill)
		}
	}
}

// validateJSON checks doc the way the contract says a pack checks a document
// against one of its schemas: doc is one JSON value with unique keys and
// every number an integer literal, and it matches schema.
func validateJSON(schema, doc []byte) error {
	if err := strictJSON(doc); err != nil {
		return err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(schema, &s); err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		return err
	}
	return rs.Validate(v)
}

var integerRe = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

// strictJSON checks the contract's rules a JSON Schema can't state: doc is
// one JSON value, no object repeats a key, and every number is an integer
// literal.
func strictJSON(doc []byte) error {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	if err := strictValue(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("text after the JSON value")
	}
	return nil
}

func strictValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case json.Number:
		if !integerRe.MatchString(t.String()) {
			return fmt.Errorf("number %s isn't an integer literal", t)
		}
	case json.Delim:
		seen := map[string]bool{}
		for dec.More() {
			if t == '{' {
				k, err := dec.Token()
				if err != nil {
					return err
				}
				if key := k.(string); seen[key] {
					return fmt.Errorf("duplicate key %q", key)
				} else {
					seen[key] = true
				}
			}
			if err := strictValue(dec); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	}
	return nil
}

// roleTools returns the kernel tools an agent loading the role gets: the
// captain's for the captain role, else every tool of every lane kind the
// contract says loads it, including a kind's variants such as
// review.severities.
func roleTools(name string) map[string]bool {
	tools := map[string]bool{}
	if name == captainRole {
		for _, t := range kernel.CaptainTools {
			tools[t] = true
		}
		return tools
	}
	for _, r := range kernel.Roles {
		if r.Role != name {
			continue
		}
		for kind, list := range kernel.WorkerTools {
			base, _, _ := strings.Cut(kind, ".")
			if slices.Contains(r.Lanes, base) {
				for _, t := range list {
					tools[t.Name] = true
				}
			}
		}
	}
	return tools
}

// toolPhraseRe matches backticked names written as tools, "the `ruling`
// tool" or "`approve` or `request_changes` tool", and callPhraseRe names
// called, "call `submit_task`" or "calls the `add_todo` or `done_todo`".
// Words may be split by any whitespace, so a phrase wrapped across a line
// break still matches.
var (
	toolPhraseRe = regexp.MustCompile("(" + nameList + `)\s+tools?\b`)
	callPhraseRe = regexp.MustCompile(`(?i)\bcall(?:s|ed|ing)?\s+(?:the\s+)?(` + nameList + ")")
	backtickRe   = regexp.MustCompile("`([a-z][a-z_]*)`")
)

// nameList matches one backticked name or a list of them.
const nameList = "(?:`[a-z][a-z_]*`(?:,?\\s+(?:or|and)\\s+|,\\s+))*`[a-z][a-z_]*`"

// checkToolNames wants every kernel tool a skill's files name in backticks
// to be one some role carrying the skill gets. namedTools says which
// backticked names count as tools.
func checkToolNames(root string, reg registry, roles map[string]*role, bad func(string, ...any)) {
	known := roleTools(captainRole)
	for _, r := range kernel.Roles {
		for t := range roleTools(r.Role) {
			known[t] = true
		}
	}
	for _, e := range reg.Skills {
		var carriers []string
		allowed := map[string]bool{}
		for name, r := range roles {
			if r != nil && slices.Contains(r.Skills, e.Name) {
				carriers = append(carriers, name)
				for t := range roleTools(name) {
					allowed[t] = true
				}
			}
		}
		if len(carriers) == 0 {
			continue
		}
		sort.Strings(carriers)
		dir := filepath.Join(root, "skills", e.Name)
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			for _, t := range namedTools(string(src), known) {
				if !allowed[t.name] {
					bad("%s: %s:%d names tool %s, which the kernel contract doesn't list for role %s",
						e.Name, filepath.ToSlash(rel), t.line, t.name, strings.Join(carriers, ", "))
				}
			}
			return nil
		})
	}
}

// toolName is a tool a skill's text names, and the line its name is on.
type toolName struct {
	name string
	line int
}

// namedTools returns the tools text names, by line and then name: the
// backticked names it calls a tool or says to call. A name there counts when
// the contract lists it for any role, has an underscore like the kernel's
// tool names, or is a typo of a listed one. So a verdict word like `approve`
// elsewhere, or "the `gh` tool", isn't a tool, but "the `aprove` tool" is.
func namedTools(text string, known map[string]bool) []toolName {
	seen := map[toolName]bool{}
	var named []toolName
	for _, re := range []*regexp.Regexp{toolPhraseRe, callPhraseRe} {
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			list := text[m[2]:m[3]]
			for _, n := range backtickRe.FindAllStringSubmatchIndex(list, -1) {
				name := list[n[2]:n[3]]
				if !known[name] && !strings.Contains(name, "_") && !nearTool(name, known) {
					continue
				}
				t := toolName{name, 1 + strings.Count(text[:m[2]+n[2]], "\n")}
				if !seen[t] {
					seen[t] = true
					named = append(named, t)
				}
			}
		}
	}
	sort.Slice(named, func(i, j int) bool {
		if named[i].line != named[j].line {
			return named[i].line < named[j].line
		}
		return named[i].name < named[j].name
	})
	return named
}

// nearTool says whether name, five letters or more, is within two edits of
// a known tool name.
func nearTool(name string, known map[string]bool) bool {
	if len(name) < 5 {
		return false
	}
	for k := range known {
		if editDistance(name, k) <= 2 {
			return true
		}
	}
	return false
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
