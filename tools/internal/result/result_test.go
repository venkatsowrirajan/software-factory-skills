package result

import (
	"path/filepath"
	"strings"
	"testing"
)

func complete(pack string, tasks ...string) *Result {
	s := &Score{Tasks: len(tasks), Lanes: len(tasks)}
	s.Fill()
	return &Result{Version: "v", Pack: pack, Date: "2026-01-01T00:00:00Z", Tasks: tasks, Defs: defs(tasks...),
		Harness: map[string]*Score{"copilot": s}}
}

func defs(ids ...string) map[string]Def {
	out := map[string]Def{}
	for _, id := range ids {
		out[id] = Def{Task: "tree-" + id, Fixture: "blob"}
	}
	return out
}

func TestWriteNeverPutsAPartialRunOverACompleteOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, complete("p", "a", "b")); err != nil {
		t.Fatal(err)
	}
	part := complete("p", "a")
	part.Partial = true
	if err := Write(path, part); err == nil || !strings.Contains(err.Error(), "partial") {
		t.Fatalf("want a refusal, got %v", err)
	}
	got, err := Load(path)
	if err != nil || got.Partial || len(got.Tasks) != 2 {
		t.Fatalf("the complete result changed: %+v %v", got, err)
	}
}

func TestWriteMergesHarnessesOnlyForTheSameTasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, complete("p", "a", "b")); err != nil {
		t.Fatal(err)
	}
	other := complete("p", "a", "b", "c")
	other.Harness = map[string]*Score{"claude": other.Harness["copilot"]}
	if err := Write(path, other); err != nil {
		t.Fatal(err)
	}
	got, _ := Load(path)
	if got.Harness["copilot"] != nil || got.Harness["claude"] == nil {
		t.Fatalf("a run of other tasks kept the old harness: %+v", got.Harness)
	}
}

func TestForPackTakesOnlyCompleteRunsOfTheTasks(t *testing.T) {
	part := complete("p", "a")
	part.Partial = true
	other := complete("p", "a", "c")
	if r := ForPack([]*Result{part, other}, Pack{Skills: "p"}, defs("a", "b")); r != nil {
		t.Fatalf("got %+v", r)
	}
	full := complete("p", "b", "a")
	if r := ForPack([]*Result{part, other, full}, Pack{Skills: "p"}, defs("a", "b")); r == nil {
		t.Fatal("the complete run wasn't found")
	}
}

func TestInfraFailuresMakeAResultIneligible(t *testing.T) {
	clean := &Result{Pack: "p", Tasks: []string{"a"}, Defs: defs("a"), Date: "1", Harness: map[string]*Score{"copilot": {Tasks: 1}}}
	broken := &Result{Pack: "p", Tasks: []string{"a"}, Defs: defs("a"), Date: "2", Harness: map[string]*Score{"copilot": {Tasks: 1, Infra: []string{"a"}}}}
	if clean.Eligible() != nil || broken.Eligible() == nil {
		t.Fatalf("eligible: clean %v, broken %v", clean.Eligible(), broken.Eligible())
	}
	if got := ForPack([]*Result{clean, broken}, Pack{Skills: "p"}, defs("a")); got == nil || got.Date != "1" {
		t.Fatalf("ForPack took the broken run: %+v", got)
	}
	if got := ForPack([]*Result{broken}, Pack{Skills: "p"}, defs("a")); got != nil {
		t.Fatalf("ForPack took a run with an infrastructure failure: %+v", got)
	}
	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, clean); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, broken); err == nil {
		t.Fatal("a run with an infrastructure failure replaced a clean one")
	}
}

func TestAChangedTaskDefinitionDoesNotMatch(t *testing.T) {
	old := complete("p", "a", "b")
	edited := defs("a", "b")
	edited["a"] = Def{Task: "tree-a2", Fixture: "blob"}
	if r := ForPack([]*Result{old}, Pack{Skills: "p"}, edited); r != nil {
		t.Fatalf("a result for the old brief of a matched: %+v", r)
	}
	refixtured := defs("a", "b")
	refixtured["b"] = Def{Task: "tree-b", Fixture: "blob2"}
	if r := ForPack([]*Result{old}, Pack{Skills: "p"}, refixtured); r != nil {
		t.Fatalf("a result for the old fixture of b matched: %+v", r)
	}
	legacy := complete("p", "a", "b")
	legacy.Defs = nil
	if r := ForPack([]*Result{legacy}, Pack{Skills: "p"}, defs("a", "b")); r != nil {
		t.Fatalf("a result with no task hashes matched: %+v", r)
	}

	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, complete("p", "a", "b")); err != nil {
		t.Fatal(err)
	}
	next := complete("p", "a", "b")
	next.Defs = edited
	next.Harness = map[string]*Score{"claude": next.Harness["copilot"]}
	if err := Write(path, next); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(path); got.Harness["copilot"] != nil {
		t.Fatalf("a run of the edited tasks kept the old harness: %+v", got.Harness)
	}
}
