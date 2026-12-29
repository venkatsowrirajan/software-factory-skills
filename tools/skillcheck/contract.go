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
		Triggers []string `json:"triggers"`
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
// graph matches the graph v1 schema, every start trigger the kernel names
// starts an entry skill, and every kernel tool a skill names is one the roles
// that carry it get. graphOK says checkGraph found no problem. When it found
// one, the schema would only repeat it less clearly.
func checkContract(root string, reg registry, roles map[string]*role, graphOK bool, bad func(string, ...any)) {
	if raw, err := os.ReadFile(filepath.Join(root, "registry.json")); err == nil && graphOK {
		if err := validateJSON(kernel.Graph.Schema, raw); err != nil {
			bad("registry.json: fails the kernel's graph v1 schema: %v", err)
		}
	}
	for _, s := range kernel.Starts {
		for _, t := range s.Triggers {
			var starts []string
			for _, e := range reg.Skills {
				if e.Entry != nil && slices.Contains(e.Entry.On, t) {
					starts = append(starts, e.Name)
				}
			}
			if len(starts) == 0 { // checkEntry reports a trigger on two entries
				bad("kernel start %s: no entry skill starts on trigger %s", s.Context, t)
			}
		}
	}
	checkToolNames(root, reg, roles, bad)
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

// toolPhraseRe matches backticked names written as tools: "the `ruling`
// tool", "`approve` or `request_changes` tool".
var (
	toolPhraseRe = regexp.MustCompile("((?:`[a-z][a-z_]*`(?:,? (?:or|and) |, ))*`[a-z][a-z_]*`) tools?\\b")
	backtickRe   = regexp.MustCompile("`([a-z][a-z_]*)`")
)

// checkToolNames wants every kernel tool a skill's files name in backticks
// to be one some role carrying the skill gets. A backticked name counts as a
// tool when the text calls it a tool or the contract lists it for any role.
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
		{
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
				for i, line := range strings.Split(string(src), "\n") {
					for _, t := range namedTools(line, known) {
						if !allowed[t] {
							bad("%s: %s:%d names tool %s, which the kernel contract doesn't list for role %s",
								e.Name, filepath.ToSlash(rel), i+1, t, strings.Join(carriers, ", "))
						}
					}
				}
				return nil
			})
		}
	}
}

// namedTools returns the tools line names, sorted: backticked names the line
// calls a tool, and backticked names in known.
func namedTools(line string, known map[string]bool) []string {
	named := map[string]bool{}
	for _, m := range toolPhraseRe.FindAllStringSubmatch(line, -1) {
		for _, n := range backtickRe.FindAllStringSubmatch(m[1], -1) {
			named[n[1]] = true
		}
	}
	for _, n := range backtickRe.FindAllStringSubmatch(line, -1) {
		if known[n[1]] {
			named[n[1]] = true
		}
	}
	return sortedKeys(named)
}
