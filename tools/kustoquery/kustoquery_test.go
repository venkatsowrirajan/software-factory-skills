// Package kustoquery runs the offline Python tests for gather-evidence's kusto_query.py, so
// go test ./... and CI cover the script's argument parsing and its control-command refusal.
package kustoquery

import (
	"os/exec"
	"testing"
)

func TestKustoQueryScript(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 isn't on PATH")
	}
	cmd := exec.Command(py, "-I", "-B", "-m", "unittest", "discover", "-s", ".", "-p", "test_*.py", "-v")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python tests failed: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}
